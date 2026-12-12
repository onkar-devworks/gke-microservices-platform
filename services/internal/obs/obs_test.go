package obs

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInstrumentRecordsStatus(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := Instrument("test", "/teapot", log, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/teapot", nil))
	if rec.Code != http.StatusTeapot {
		t.Fatalf("status not passed through: %d", rec.Code)
	}

	m := httptest.NewRecorder()
	MetricsHandler().ServeHTTP(m, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if !strings.Contains(m.Body.String(), `snip_http_requests_total{code="418",route="/teapot",service="test"} 1`) {
		t.Fatal("request counter not exported")
	}
}

func TestEnv(t *testing.T) {
	t.Setenv("SNIP_TEST_ENV", "x")
	if Env("SNIP_TEST_ENV", "y") != "x" || Env("SNIP_TEST_UNSET", "y") != "y" {
		t.Fatal("Env fallback broken")
	}
}
