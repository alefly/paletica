package web

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

type unreadStatsBody struct{ reads int }

func (body *unreadStatsBody) Read(p []byte) (int, error) { body.reads++; return 0, io.EOF }
func (body *unreadStatsBody) Close() error               { return nil }

func TestStatsMocksAcknowledgeWithoutReadingOrLogging(t *testing.T) {
	var logs bytes.Buffer
	handler, err := New(nil, slog.New(slog.NewTextHandler(&logs, nil)), "test")
	if err != nil {
		t.Fatal(err)
	}
	routes := []struct{ method, path string }{
		{http.MethodPost, "/v1/events"},
		{http.MethodDelete, "/v1/players/0b8f6c1e-5d0a-4f0e-9a53-3c1d5a7e2f10"},
		{http.MethodDelete, "/v1/players/" + strings.Repeat("a", 64)},
	}
	for _, route := range routes {
		t.Run(route.method+route.path, func(t *testing.T) {
			for attempt := 0; attempt < 2; attempt++ {
				request := httptest.NewRequest(route.method, route.path, nil)
				body := &unreadStatsBody{}
				request.Body = body
				response := httptest.NewRecorder()
				handler.ServeHTTP(response, request)
				if response.Code != http.StatusNoContent || response.Body.Len() != 0 {
					t.Fatalf("status=%d body=%q", response.Code, response.Body.String())
				}
				if body.reads != 0 {
					t.Fatal("mock must not read or parse the body")
				}
				if response.Header().Get("Cache-Control") != "no-store" {
					t.Fatal("mock acknowledgement should not be cached")
				}
			}
		})
	}
	if logs.Len() != 0 {
		t.Fatal("stats mock logged request data")
	}
}

func TestStatsEventExampleAndFuturePayloads(t *testing.T) {
	handler, err := New(nil, slog.New(slog.NewTextHandler(io.Discard, nil)), "test")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := os.ReadFile("../../docs/api_stats.md")
	if err != nil {
		t.Fatal(err)
	}
	doc = bytes.ReplaceAll(doc, []byte("\r\n"), []byte("\n"))
	marker := []byte("```json\n")
	start := bytes.Index(doc, marker)
	if start < 0 {
		t.Fatal("stats contract JSON example not found")
	}
	start += len(marker)
	end := bytes.Index(doc[start:], []byte("```"))
	if end < 0 {
		t.Fatal("stats contract example is incomplete")
	}
	for _, body := range []string{string(doc[start : start+end]), "", `{"schema":2,"events":[{"type":"future_event","unknown":true}]}`, "invalid JSON"} {
		req := httptest.NewRequest(http.MethodPost, "/v1/events", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		if response.Code != 204 || response.Body.Len() != 0 {
			t.Fatalf("mock must acknowledge payload: status=%d body=%s", response.Code, response.Body.String())
		}
	}
}

func TestStatsMethodsCORSAndRouteBoundaries(t *testing.T) {
	handler, err := New(nil, slog.New(slog.NewTextHandler(io.Discard, nil)), "test")
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range []struct{ path, method string }{{"/v1/events", "POST"}, {"/v1/players/player-id", "DELETE"}} {
		request := httptest.NewRequest("OPTIONS", route.path, nil)
		request.Header.Set("Origin", "https://example.com")
		request.Header.Set("Access-Control-Request-Method", route.method)
		request.Header.Set("Access-Control-Request-Headers", "content-type")
		preflight := httptest.NewRecorder()
		handler.ServeHTTP(preflight, request)
		if preflight.Code != 204 || preflight.Header().Get("Access-Control-Allow-Methods") != route.method+", OPTIONS" || !strings.Contains(preflight.Header().Get("Access-Control-Allow-Headers"), "Content-Type") {
			t.Fatal("stats CORS preflight failed", route.path, preflight.Header())
		}
		for _, method := range []string{"GET", "HEAD", "PUT"} {
			response := get(handler, method, route.path)
			if response.Code != 405 || response.Header().Get("Allow") != route.method+", OPTIONS" {
				t.Fatal("unsupported stats method accepted", route.path, method, response.Code)
			}
		}
	}
	for _, path := range []string{"/v1/players/", "/v1/players/id/extra", "/v1/events/"} {
		response := get(handler, "DELETE", path)
		if response.Code == 204 {
			t.Fatal("unmatched stats route acknowledged", path)
		}
	}
}
