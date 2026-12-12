// Command api is the public REST API and redirector for Snip.
//
//	POST /api/links            {"url": "..."} -> 201 Link
//	GET  /api/links            recent links
//	GET  /api/links/{code}     one link with click count
//	GET  /r/{code}             302 redirect, emits a click event
package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/onkar-devworks/gke-microservices-platform/services/internal/obs"
	"github.com/onkar-devworks/gke-microservices-platform/services/internal/store"
)

const service = "api"

type server struct {
	st  *store.Store
	log *slog.Logger
}

func main() {
	log := obs.NewLogger(service)
	rdb := redis.NewClient(&redis.Options{
		Addr:     obs.Env("REDIS_ADDR", "localhost:6379"),
		Password: os.Getenv("REDIS_PASSWORD"),
	})
	s := &server{st: store.New(rdb), log: log}

	srv := &http.Server{
		Addr:              ":" + obs.Env("PORT", "8080"),
		Handler:           s.routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	if err := obs.Run(srv, log, func() { _ = rdb.Close() }); err != nil {
		log.Error("server failed", "err", err)
		os.Exit(1)
	}
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	handle := func(pattern, route string, h http.HandlerFunc) {
		mux.Handle(pattern, obs.Instrument(service, route, s.log, h))
	}
	handle("POST /api/links", "/api/links", s.createLink)
	handle("GET /api/links", "/api/links", s.listLinks)
	handle("GET /api/links/{code}", "/api/links/{code}", s.getLink)
	handle("GET /r/{code}", "/r/{code}", s.redirect)
	handle("GET /healthz", "/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	handle("GET /readyz", "/readyz", s.ready)
	mux.Handle("GET /metrics", obs.MetricsHandler())
	return mux
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

// ready fails when Redis is unreachable so Kubernetes stops routing traffic
// to this pod instead of serving 500s.
func (s *server) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), time.Second)
	defer cancel()
	if err := s.st.Ping(ctx); err != nil {
		writeErr(w, http.StatusServiceUnavailable, "redis unavailable")
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (s *server) createLink(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	link, err := s.st.Create(r.Context(), body.URL)
	if errors.Is(err, store.ErrInvalidURL) {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		s.log.Error("create failed", "err", err)
		writeErr(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusCreated, link)
}

func (s *server) listLinks(w http.ResponseWriter, r *http.Request) {
	links, err := s.st.Recent(r.Context(), 20)
	if err != nil {
		s.log.Error("list failed", "err", err)
		writeErr(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, links)
}

func (s *server) getLink(w http.ResponseWriter, r *http.Request) {
	link, err := s.st.Get(r.Context(), r.PathValue("code"))
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	if err != nil {
		s.log.Error("get failed", "err", err)
		writeErr(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, link)
}

func (s *server) redirect(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	link, err := s.st.Get(r.Context(), code)
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.log.Error("redirect lookup failed", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	// Losing one click event is better than failing the redirect.
	if err := s.st.RecordClick(r.Context(), code, r.UserAgent()); err != nil {
		s.log.Warn("click event dropped", "code", code, "err", err)
	}
	http.Redirect(w, r, link.URL, http.StatusFound)
}
