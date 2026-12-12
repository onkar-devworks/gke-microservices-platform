// Command web is the server-rendered UI for Snip. It talks to the api service
// over cluster DNS; it never touches Redis directly (NetworkPolicy enforces it).
package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/onkar-devworks/gke-microservices-platform/services/internal/obs"
)

const service = "web"

//go:embed templates/*.html
var templatesFS embed.FS

type link struct {
	Code      string    `json:"code"`
	URL       string    `json:"url"`
	CreatedAt time.Time `json:"created_at"`
	Clicks    int64     `json:"clicks"`
}

type page struct {
	BaseURL string
	Links   []link
	Created *link
	Error   string
	Version string
	Pod     string
}

type server struct {
	apiURL  string
	baseURL string
	client  *http.Client
	tmpl    *template.Template
	log     *slog.Logger
}

func main() {
	log := obs.NewLogger(service)
	s, err := newServer(obs.Env("API_URL", "http://localhost:8080"), os.Getenv("PUBLIC_BASE_URL"), log)
	if err != nil {
		log.Error("init failed", "err", err)
		os.Exit(1)
	}
	srv := &http.Server{Addr: ":" + obs.Env("PORT", "8081"), Handler: s.routes(), ReadHeaderTimeout: 5 * time.Second}
	if err := obs.Run(srv, log, nil); err != nil {
		log.Error("server failed", "err", err)
		os.Exit(1)
	}
}

func newServer(apiURL, baseURL string, log *slog.Logger) (*server, error) {
	tmpl, err := template.ParseFS(templatesFS, "templates/*.html")
	if err != nil {
		return nil, err
	}
	return &server{
		apiURL:  strings.TrimRight(apiURL, "/"),
		baseURL: strings.TrimRight(baseURL, "/"),
		client:  &http.Client{Timeout: 3 * time.Second},
		tmpl:    tmpl,
		log:     log,
	}, nil
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", obs.Instrument(service, "/", s.log, http.HandlerFunc(s.index)))
	mux.Handle("POST /shorten", obs.Instrument(service, "/shorten", s.log, http.HandlerFunc(s.shorten)))
	mux.Handle("GET /healthz", obs.Instrument(service, "/healthz", s.log, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })))
	mux.Handle("GET /readyz", obs.Instrument(service, "/readyz", s.log, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })))
	mux.Handle("GET /metrics", obs.MetricsHandler())
	return mux
}

func (s *server) base(r *http.Request) string {
	if s.baseURL != "" {
		return s.baseURL
	}
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func (s *server) recent(ctx context.Context) ([]link, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, s.apiURL+"/api/links", nil)
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("api returned %d", resp.StatusCode)
	}
	var links []link
	return links, json.NewDecoder(resp.Body).Decode(&links)
}

func (s *server) render(w http.ResponseWriter, r *http.Request, p page, code int) {
	p.BaseURL = s.base(r)
	p.Version = obs.Env("APP_VERSION", "dev")
	p.Pod = obs.Env("POD_NAME", "local")
	if p.Links == nil {
		links, err := s.recent(r.Context())
		if err != nil {
			s.log.Warn("could not load recent links", "err", err)
			if p.Error == "" {
				p.Error = "The API is unreachable right now. Recent links are unavailable."
			}
		}
		p.Links = links
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	if err := s.tmpl.ExecuteTemplate(w, "index.html", p); err != nil {
		s.log.Error("render failed", "err", err)
	}
}

func (s *server) index(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, page{}, http.StatusOK)
}

func (s *server) shorten(w http.ResponseWriter, r *http.Request) {
	target := strings.TrimSpace(r.FormValue("url"))
	body, _ := json.Marshal(map[string]string{"url": target})
	req, _ := http.NewRequestWithContext(r.Context(), http.MethodPost, s.apiURL+"/api/links", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		s.log.Error("api call failed", "err", err)
		s.render(w, r, page{Error: "The API is unreachable right now."}, http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&e)
		if e.Error == "" {
			e.Error = "Could not create the link."
		}
		s.render(w, r, page{Error: e.Error}, http.StatusBadRequest)
		return
	}
	var created link
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		s.render(w, r, page{Error: "Unexpected API response."}, http.StatusBadGateway)
		return
	}
	s.render(w, r, page{Created: &created}, http.StatusOK)
}
