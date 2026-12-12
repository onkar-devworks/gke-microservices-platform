// Package obs holds the logging, metrics and HTTP plumbing shared by every service.
package obs

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// NewLogger returns a JSON logger whose field names match what Cloud Logging
// understands ("severity" and "message"), so log levels show up correctly in
// Logs Explorer without any agent-side parsing.
func NewLogger(service string) *slog.Logger {
	h := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			switch a.Key {
			case slog.LevelKey:
				a.Key = "severity"
			case slog.MessageKey:
				a.Key = "message"
			}
			return a
		},
	})
	return slog.New(h).With("service", service)
}

var (
	httpRequests = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "snip_http_requests_total",
		Help: "HTTP requests by service, route and status code.",
	}, []string{"service", "route", "code"})

	httpDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "snip_http_request_duration_seconds",
		Help:    "HTTP request latency by service and route.",
		Buckets: []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5},
	}, []string{"service", "route"})
)

type statusRecorder struct {
	http.ResponseWriter
	code int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.code = code
	r.ResponseWriter.WriteHeader(code)
}

// Instrument wraps a handler with request metrics and an access log line.
// route is a low-cardinality label (the mux pattern, never the raw path).
func Instrument(service, route string, log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, code: http.StatusOK}
		next.ServeHTTP(rec, r)
		elapsed := time.Since(start)
		httpRequests.WithLabelValues(service, route, strconv.Itoa(rec.code)).Inc()
		httpDuration.WithLabelValues(service, route).Observe(elapsed.Seconds())
		if route != "/healthz" && route != "/readyz" {
			log.Info("request", "method", r.Method, "route", route, "status", rec.code,
				"duration_ms", elapsed.Milliseconds())
		}
	})
}

// MetricsHandler exposes the default Prometheus registry.
func MetricsHandler() http.Handler { return promhttp.Handler() }

// Env returns the environment variable or a fallback.
func Env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// Run serves srv until SIGTERM/SIGINT, then drains in-flight requests.
// Kubernetes sends SIGTERM and waits terminationGracePeriodSeconds, so a
// graceful shutdown here is what makes rolling updates zero-downtime.
func Run(srv *http.Server, log *slog.Logger, onShutdown func()) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}
	log.Info("shutting down")
	if onShutdown != nil {
		onShutdown()
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
