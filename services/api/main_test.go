package main

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/onkar-devworks/gke-microservices-platform/services/internal/store"
)

func newTestServer(t *testing.T) (*httptest.Server, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	s := &server{st: store.New(rdb), log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	ts := httptest.NewServer(s.routes())
	t.Cleanup(ts.Close)
	return ts, mr
}

func TestCreateAndRedirect(t *testing.T) {
	ts, mr := newTestServer(t)

	resp, err := http.Post(ts.URL+"/api/links", "application/json", strings.NewReader(`{"url":"https://cloud.google.com/kubernetes-engine"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create: got %d", resp.StatusCode)
	}
	var link store.Link
	if err := json.NewDecoder(resp.Body).Decode(&link); err != nil {
		t.Fatal(err)
	}
	if len(link.Code) != 7 {
		t.Fatalf("unexpected code %q", link.Code)
	}

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r2, err := client.Get(ts.URL + "/r/" + link.Code)
	if err != nil {
		t.Fatal(err)
	}
	r2.Body.Close()
	if r2.StatusCode != http.StatusFound || r2.Header.Get("Location") != link.URL {
		t.Fatalf("redirect: got %d %q", r2.StatusCode, r2.Header.Get("Location"))
	}

	entries, err := mr.Stream(store.ClickStream)
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected 1 click event, got %d (%v)", len(entries), err)
	}
}

func TestRejectsBadURL(t *testing.T) {
	ts, _ := newTestServer(t)
	for _, body := range []string{`{"url":"javascript:alert(1)"}`, `{"url":"not a url"}`, `{`} {
		resp, err := http.Post(ts.URL+"/api/links", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("body %s: got %d, want 400", body, resp.StatusCode)
		}
	}
}

func TestUnknownCode(t *testing.T) {
	ts, _ := newTestServer(t)
	resp, err := http.Get(ts.URL + "/r/nope123")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("got %d", resp.StatusCode)
	}
}

func TestReadinessFollowsRedis(t *testing.T) {
	ts, mr := newTestServer(t)
	if resp, _ := http.Get(ts.URL + "/readyz"); resp.StatusCode != http.StatusOK {
		t.Fatalf("ready with redis up: %d", resp.StatusCode)
	}
	mr.Close()
	if resp, _ := http.Get(ts.URL + "/readyz"); resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("ready with redis down: %d", resp.StatusCode)
	}
}
