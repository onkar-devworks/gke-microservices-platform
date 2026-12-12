// Command worker consumes click events from a Redis stream, aggregates them
// into counters, and (on GKE) exports a daily snapshot to Cloud Storage using
// Workload Identity, so no service account key ever exists.
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/redis/go-redis/v9"

	"github.com/onkar-devworks/gke-microservices-platform/services/internal/obs"
	"github.com/onkar-devworks/gke-microservices-platform/services/internal/store"
)

const service = "worker"

var (
	eventsProcessed = promauto.NewCounter(prometheus.CounterOpts{
		Name: "snip_worker_events_processed_total",
		Help: "Click events aggregated.",
	})
	batchErrors = promauto.NewCounter(prometheus.CounterOpts{
		Name: "snip_worker_batch_errors_total",
		Help: "Batches that failed to apply and will be retried.",
	})
	streamLag = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "snip_worker_stream_lag",
		Help: "Click events not yet delivered to the consumer group.",
	})
	exportsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "snip_worker_exports_total",
		Help: "Daily snapshot exports by result.",
	}, []string{"result"})
)

func main() {
	log := obs.NewLogger(service)
	rdb := redis.NewClient(&redis.Options{
		Addr:     obs.Env("REDIS_ADDR", "localhost:6379"),
		Password: os.Getenv("REDIS_PASSWORD"),
	})
	st := store.New(rdb)
	consumer := obs.Env("POD_NAME", obs.Env("HOSTNAME", "worker-local"))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	var ready = make(chan struct{})
	go serveOps(ctx, log, st, ready)

	for {
		if err := st.EnsureGroup(ctx); err == nil {
			break
		} else {
			log.Warn("waiting for redis", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
	close(ready)
	log.Info("consuming", "consumer", consumer)

	if bucket := os.Getenv("EXPORT_BUCKET"); bucket != "" {
		exp, err := newGCSExporter(ctx, bucket)
		if err != nil {
			log.Error("export disabled: cannot create storage client", "err", err)
		} else {
			go runExports(ctx, log, st, exp, parseDuration(obs.Env("EXPORT_INTERVAL", "15m")))
		}
	}

	go func() {
		t := time.NewTicker(10 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if lag, err := st.Lag(ctx); err == nil {
					streamLag.Set(float64(lag))
				}
			}
		}
	}()

	consume(ctx, log, st, consumer)
	log.Info("stopped")
	_ = rdb.Close()
}

func consume(ctx context.Context, log *slog.Logger, st *store.Store, consumer string) {
	lastClaim := time.Time{}
	for ctx.Err() == nil {
		if time.Since(lastClaim) > 30*time.Second {
			lastClaim = time.Now()
			if msgs, err := st.ClaimStale(ctx, consumer, time.Minute); err == nil && len(msgs) > 0 {
				log.Info("claimed stale events", "count", len(msgs))
				apply(ctx, log, st, msgs)
			}
		}
		msgs, err := st.ReadClicks(ctx, consumer, 100, 2*time.Second)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Warn("read failed", "err", err)
			time.Sleep(time.Second)
			continue
		}
		apply(ctx, log, st, msgs)
	}
}

func apply(ctx context.Context, log *slog.Logger, st *store.Store, msgs []redis.XMessage) {
	if len(msgs) == 0 {
		return
	}
	// Use a fresh context so a batch that was read is still applied during shutdown.
	applyCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := st.ApplyClicks(applyCtx, msgs); err != nil {
		batchErrors.Inc()
		log.Error("apply failed; events stay pending and will be reclaimed", "err", err, "count", len(msgs))
		return
	}
	eventsProcessed.Add(float64(len(msgs)))
}

func serveOps(ctx context.Context, log *slog.Logger, st *store.Store, ready <-chan struct{}) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-ready:
		default:
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		pctx, cancel := context.WithTimeout(r.Context(), time.Second)
		defer cancel()
		if st.Ping(pctx) != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	mux.Handle("GET /metrics", obs.MetricsHandler())
	srv := &http.Server{Addr: ":" + obs.Env("PORT", "9090"), Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Error("ops server failed", "err", err)
	}
}

func parseDuration(s string) time.Duration {
	d, err := time.ParseDuration(s)
	if err != nil || d < time.Minute {
		return 15 * time.Minute
	}
	return d
}
