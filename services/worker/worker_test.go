package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/onkar-devworks/gke-microservices-platform/services/internal/store"
)

type memExporter struct{ objects map[string][]byte }

func (m *memExporter) Write(_ context.Context, name string, data []byte) error {
	m.objects[name] = data
	return nil
}

func TestAggregateAndExport(t *testing.T) {
	ctx := context.Background()
	mr := miniredis.RunT(t)
	st := store.New(redis.NewClient(&redis.Options{Addr: mr.Addr()}))
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	link, err := st.Create(ctx, "https://example.com")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.EnsureGroup(ctx); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err := st.RecordClick(ctx, link.Code, "test"); err != nil {
			t.Fatal(err)
		}
	}

	msgs, err := st.ReadClicks(ctx, "w1", 100, 10*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	apply(ctx, log, st, msgs)

	got, err := st.Get(ctx, link.Code)
	if err != nil {
		t.Fatal(err)
	}
	if got.Clicks != 3 {
		t.Fatalf("clicks = %d, want 3", got.Clicks)
	}

	// A second read must return nothing: the batch was acknowledged.
	again, err := st.ReadClicks(ctx, "w1", 100, 10*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != 0 {
		t.Fatalf("expected no redelivery, got %d", len(again))
	}

	exp := &memExporter{objects: map[string][]byte{}}
	name, err := exportOnce(ctx, st, exp, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var snap snapshot
	if err := json.Unmarshal(exp.objects[name], &snap); err != nil {
		t.Fatal(err)
	}
	if snap.TotalClicks != 3 || snap.Clicks[link.Code] != 3 {
		t.Fatalf("snapshot = %+v", snap)
	}
}

func TestParseDuration(t *testing.T) {
	if parseDuration("5s") != 15*time.Minute {
		t.Error("intervals under a minute should fall back to the default")
	}
	if parseDuration("30m") != 30*time.Minute {
		t.Error("valid interval not honoured")
	}
}
