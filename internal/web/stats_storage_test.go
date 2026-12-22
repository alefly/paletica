package web

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"paletica/internal/stats"
)

type fakeStatistics struct {
	batches []stats.Batch
	players []string
	err     error
}

func (s *fakeStatistics) Insert(_ context.Context, b stats.Batch) error {
	s.batches = append(s.batches, b)
	return s.err
}
func (s *fakeStatistics) Delete(_ context.Context, p string) error {
	s.players = append(s.players, p)
	return s.err
}
func statsExample(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("../../examples/stats/batch.json")
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
func statsRequest(handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w
}
func TestStatisticsStorageContract(t *testing.T) {
	storage := &fakeStatistics{}
	handler, err := New(nil, slog.New(slog.NewTextHandler(io.Discard, nil)), "test", WithStatistics(storage))
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		w := statsRequest(handler, "POST", "/v1/events", statsExample(t))
		if w.Code != 204 || w.Body.Len() != 0 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if len(storage.batches) != 2 || len(storage.batches[0].Events) != 5 {
		t.Fatal("contract not passed to storage")
	}
	for range 2 {
		w := statsRequest(handler, "DELETE", "/v1/players/"+strings.Repeat("a", 64), "")
		if w.Code != 204 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if len(storage.players) != 2 || storage.players[0] != strings.Repeat("a", 64) {
		t.Fatal("opaque IDs not deleted")
	}
	future := strings.Replace(statsExample(t), `"app_open"`, `"future_event"`, 1)
	w := statsRequest(handler, "POST", "/v1/events", future)
	if w.Code != 204 || len(storage.batches[len(storage.batches)-1].Events) != 4 {
		t.Fatal("future event rejected", w.Code, w.Body.String())
	}
}
func TestStatisticsValidationLimitsAndDatabaseOutage(t *testing.T) {
	var logs bytes.Buffer
	storage := &fakeStatistics{err: errors.New("sensitive player/password/IP must never be logged")}
	base, _ := setup(t, 1)
	server := base.(*Server)
	server.statistics = storage
	server.statsLimiter = newIPLimiter()
	server.log = slog.New(slog.NewTextHandler(&logs, nil))
	for _, method := range []string{"POST", "DELETE"} {
		path := "/v1/events"
		body := statsExample(t)
		if method == "DELETE" {
			path = "/v1/players/player-1"
			body = ""
		}
		w := statsRequest(server, method, path, body)
		if w.Code != 503 {
			t.Fatal("storage failure was acknowledged", w.Code, w.Body.String())
		}
	}
	if strings.Contains(logs.String(), "sensitive") || strings.Contains(logs.String(), "0b8f6c1e") {
		t.Fatal("private data logged")
	}
	for _, path := range []string{"/", "/support", "/privacy-policy", "/app-ads.txt", "/healthz", "/v1/levels?schema=1"} {
		if w := get(server, "GET", path); w.Code != 200 {
			t.Fatal("database outage broke existing API", path, w.Code)
		}
	}
	for _, tc := range []struct {
		body   string
		status int
	}{
		{"invalid", 400}, {`{"schema":1}`, 422},
		{strings.Replace(statsExample(t), "Network error", strings.Repeat("x", stats.MaxBodyBytes), 1), 413},
	} {
		w := statsRequest(server, "POST", "/v1/events", tc.body)
		if w.Code != tc.status {
			t.Fatal("validation", w.Code, w.Body.String())
		}
	}
	storage.batches = nil
	bad := strings.Replace(statsExample(t), "98.41", "100.41", 1)
	if w := statsRequest(server, "POST", "/v1/events", bad); w.Code != 422 || len(storage.batches) != 0 {
		t.Fatal("invalid batch partially stored")
	}
}
func TestStatisticsRateLimitAndProxyAddress(t *testing.T) {
	storage := &fakeStatistics{}
	handler, _ := New(nil, slog.New(slog.NewTextHandler(io.Discard, nil)), "test", WithStatistics(storage))
	for range 120 {
		if w := statsRequest(handler, "DELETE", "/v1/players/test", ""); w.Code != 204 {
			t.Fatal("early throttle", w.Code)
		}
	}
	w := statsRequest(handler, "DELETE", "/v1/players/test", "")
	if w.Code != 429 || w.Header().Get("Retry-After") != "60" {
		t.Fatal("rate limit missing", w.Code)
	}
	r := httptest.NewRequest("POST", "/v1/events", nil)
	r.RemoteAddr = "198.51.100.3:1234"
	r.Header.Set("X-Forwarded-For", "203.0.113.1")
	if statisticsClientIP(r) != "198.51.100.3" {
		t.Fatal("direct caller spoofed IP")
	}
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("X-Forwarded-For", "203.0.113.1, 198.51.100.3")
	if statisticsClientIP(r) != "198.51.100.3" {
		t.Fatal("proxy address selection")
	}
	limiter := newIPLimiter()
	now := time.Now()
	for range 120 {
		if !limiter.allow("one", now) {
			t.Fatal("early throttle")
		}
	}
	if limiter.allow("one", now) || !limiter.allow("two", now) || !limiter.allow("one", now.Add(time.Second)) {
		t.Fatal("refill/isolation")
	}
}
