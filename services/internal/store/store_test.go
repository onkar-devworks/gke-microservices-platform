package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func newStore(t *testing.T) (*Store, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	return New(redis.NewClient(&redis.Options{Addr: mr.Addr()})), mr
}

func TestValidateURL(t *testing.T) {
	ok := []string{"https://example.com", "http://example.com/a?b=c"}
	bad := []string{"", "example.com", "ftp://example.com", "javascript:alert(1)", "https://"}
	for _, u := range ok {
		if err := ValidateURL(u); err != nil {
			t.Errorf("%q should be valid: %v", u, err)
		}
	}
	for _, u := range bad {
		if err := ValidateURL(u); !errors.Is(err, ErrInvalidURL) {
			t.Errorf("%q should be invalid", u)
		}
	}
}

func TestCreateGetRecent(t *testing.T) {
	ctx := context.Background()
	s, _ := newStore(t)
	a, err := s.Create(ctx, "https://a.example")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := s.Create(ctx, "https://b.example")

	got, err := s.Get(ctx, a.Code)
	if err != nil || got.URL != "https://a.example" {
		t.Fatalf("get: %+v %v", got, err)
	}
	if _, err := s.Get(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	recent, err := s.Recent(ctx, 10)
	if err != nil || len(recent) != 2 || recent[0].Code != b.Code {
		t.Fatalf("recent should list newest first: %+v %v", recent, err)
	}
}

func TestRecentIsCapped(t *testing.T) {
	ctx := context.Background()
	s, mr := newStore(t)
	for i := 0; i < recentMax+5; i++ {
		if _, err := s.Create(ctx, "https://example.com"); err != nil {
			t.Fatal(err)
		}
	}
	if n, _ := mr.List(recentKey); len(n) != recentMax {
		t.Fatalf("recent list = %d entries, want %d", len(n), recentMax)
	}
}

func TestClickPipelineAndDailyCounts(t *testing.T) {
	ctx := context.Background()
	s, _ := newStore(t)
	fixed := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return fixed }

	l, _ := s.Create(ctx, "https://example.com")
	if err := s.EnsureGroup(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.EnsureGroup(ctx); err != nil {
		t.Fatalf("EnsureGroup must be idempotent: %v", err)
	}
	for i := 0; i < 5; i++ {
		_ = s.RecordClick(ctx, l.Code, "ua")
	}
	msgs, err := s.ReadClicks(ctx, "c1", 100, 10*time.Millisecond)
	if err != nil || len(msgs) != 5 {
		t.Fatalf("read: %d %v", len(msgs), err)
	}
	if err := s.ApplyClicks(ctx, msgs); err != nil {
		t.Fatal(err)
	}
	daily, err := s.DailyClicks(ctx, "2026-12-12")
	if err != nil || daily[l.Code] != 5 {
		t.Fatalf("daily = %v %v", daily, err)
	}
	got, _ := s.Get(ctx, l.Code)
	if got.Clicks != 5 {
		t.Fatalf("total clicks = %d", got.Clicks)
	}
}
