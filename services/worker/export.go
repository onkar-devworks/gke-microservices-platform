package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"cloud.google.com/go/storage"

	"github.com/onkar-devworks/gke-microservices-platform/services/internal/store"
)

// exporter writes one object. It is an interface so the snapshot logic can be
// tested without Cloud Storage.
type exporter interface {
	Write(ctx context.Context, name string, data []byte) error
}

type gcsExporter struct {
	bucket *storage.BucketHandle
}

// newGCSExporter uses Application Default Credentials. On GKE with Workload
// Identity those come from the metadata server and map the Kubernetes service
// account to IAM; there is no key file anywhere.
func newGCSExporter(ctx context.Context, bucket string) (*gcsExporter, error) {
	c, err := storage.NewClient(ctx)
	if err != nil {
		return nil, err
	}
	return &gcsExporter{bucket: c.Bucket(bucket)}, nil
}

func (g *gcsExporter) Write(ctx context.Context, name string, data []byte) error {
	w := g.bucket.Object(name).NewWriter(ctx)
	w.ContentType = "application/json"
	if _, err := w.Write(data); err != nil {
		_ = w.Close()
		return err
	}
	return w.Close()
}

type snapshot struct {
	Day         string           `json:"day"`
	GeneratedAt time.Time        `json:"generated_at"`
	TotalClicks int64            `json:"total_clicks"`
	Clicks      map[string]int64 `json:"clicks"`
}

func buildSnapshot(day string, clicks map[string]int64, now time.Time) ([]byte, error) {
	var total int64
	for _, v := range clicks {
		total += v
	}
	return json.MarshalIndent(snapshot{Day: day, GeneratedAt: now.UTC(), TotalClicks: total, Clicks: clicks}, "", "  ")
}

func exportOnce(ctx context.Context, st *store.Store, exp exporter, now time.Time) (string, error) {
	day := now.UTC().Format("2006-01-02")
	clicks, err := st.DailyClicks(ctx, day)
	if err != nil {
		return "", err
	}
	data, err := buildSnapshot(day, clicks, now)
	if err != nil {
		return "", err
	}
	name := fmt.Sprintf("daily/%s.json", day)
	return name, exp.Write(ctx, name, data)
}

func runExports(ctx context.Context, log *slog.Logger, st *store.Store, exp exporter, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			name, err := exportOnce(ctx, st, exp, time.Now())
			if err != nil {
				exportsTotal.WithLabelValues("error").Inc()
				log.Error("export failed", "err", err)
				continue
			}
			exportsTotal.WithLabelValues("ok").Inc()
			log.Info("exported snapshot", "object", name)
		}
	}
}
