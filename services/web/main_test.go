package main

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func fakeAPI(t *testing.T) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/links":
			_ = json.NewEncoder(w).Encode([]link{{Code: "abc1234", URL: "https://example.com", Clicks: 5}})
		case r.Method == http.MethodPost && r.URL.Path == "/api/links":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(link{Code: "new5678", URL: "https://example.org"})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(ts.Close)
	return ts
}

func TestIndexAndShorten(t *testing.T) {
	api := fakeAPI(t)
	s, err := newServer(api.URL, "https://snip.example.dev", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer(s.routes())
	defer web.Close()

	resp, err := http.Get(web.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), "/r/abc1234") {
		t.Fatal("index does not list recent links")
	}

	resp, err = http.PostForm(web.URL+"/shorten", url.Values{"url": {"https://example.org"}})
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), "https://snip.example.dev/r/new5678") {
		t.Fatalf("shorten result missing: %s", body)
	}
}

func TestAPIDown(t *testing.T) {
	s, _ := newServer("http://127.0.0.1:1", "", slog.New(slog.NewTextHandler(io.Discard, nil)))
	web := httptest.NewServer(s.routes())
	defer web.Close()
	resp, err := http.Get(web.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("index should still render when the api is down, got %d", resp.StatusCode)
	}
}
