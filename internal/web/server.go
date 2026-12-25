// Package web implements the independent Paletica public site and v1 API.
package web

import (
	"bytes"
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"paletica/internal/catalog"
)

//go:embed assets/app-ads.txt assets/legal/*
var assets embed.FS

type Server struct {
	store        *catalog.Store
	log          *slog.Logger
	version      string
	pages        map[string]asset
	statistics   StatisticsStore
	statsLimiter *ipLimiter
}
type asset struct {
	body        []byte
	contentType string
}
type page struct {
	Schema     int             `json:"schema"`
	NextCursor *string         `json:"nextCursor"`
	Levels     []catalog.Level `json:"levels"`
}
type cursor struct {
	Version int `json:"v"`
	After   int `json:"after"`
}

type apiError struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func New(store *catalog.Store, logger *slog.Logger, version string, options ...Option) (http.Handler, error) {
	s := &Server{store: store, log: logger, version: version, pages: map[string]asset{}}
	routes := map[string]string{"/": "legal/paletica-overview.html", "/support": "legal/paletica-support.html", "/privacy-policy": "legal/paletica-privacy-policy.html", "/legal/paletica.css": "legal/paletica.css", "/legal/paletica.js": "legal/paletica.js", "/app-ads.txt": "app-ads.txt"}
	for route, name := range routes {
		b, err := assets.ReadFile("assets/" + name)
		if err != nil {
			return nil, err
		}
		ct := "text/html; charset=utf-8"
		if strings.HasSuffix(name, ".css") {
			ct = "text/css; charset=utf-8"
		}
		if strings.HasSuffix(name, ".js") {
			ct = "text/javascript; charset=utf-8"
		}
		if strings.HasSuffix(name, ".txt") {
			ct = "text/plain; charset=utf-8"
		}
		s.pages[route] = asset{b, ct}
	}
	for _, option := range options {
		option(s)
	}
	return s, nil
}
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if recovered := recover(); recovered != nil {
			s.log.Error("request panic", "error", fmt.Sprint(recovered))
			failure(w, r, 500, "internal_error", "Internal server error")
		}
	}()
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
	statsMethod := statisticsMethod(r.URL.Path)
	if strings.HasPrefix(r.URL.Path, "/v1/") {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		methods := "GET, HEAD, OPTIONS"
		if statsMethod != "" {
			methods = statsMethod + ", OPTIONS"
		}
		w.Header().Set("Access-Control-Allow-Methods", methods)
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, If-None-Match, Range")
		w.Header().Set("Access-Control-Expose-Headers", "ETag, Content-Length, Content-Range")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	if statsMethod != "" {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != statsMethod {
			w.Header().Set("Allow", statsMethod+", OPTIONS")
			failure(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "Unsupported method for this statistics endpoint")
			return
		}
		s.handleStatistics(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		failure(w, r, 405, "method_not_allowed", "Only GET and HEAD are supported")
		return
	}
	if a, ok := s.pages[r.URL.Path]; ok {
		w.Header().Set("Content-Type", a.contentType)
		w.Header().Set("Cache-Control", "public, max-age=300")
		if r.URL.Path == "/app-ads.txt" {
			w.Header().Set("Cache-Control", "no-cache")
		}
		if strings.HasPrefix(a.contentType, "text/html") {
			w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'none'; object-src 'none'; base-uri 'self'; frame-ancestors 'none'; form-action 'self'")
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(a.body)))
		if r.Method == http.MethodGet {
			_, _ = w.Write(a.body)
		}
		return
	}
	switch {
	case r.URL.Path == "/v1/levels":
		s.levels(w, r)
	case strings.HasPrefix(r.URL.Path, "/v1/images/"):
		s.image(w, r)
	case r.URL.Path == "/healthz":
		snapshot, err := s.store.Current()
		if err != nil {
			s.log.Error("catalog health check failed", "error", err)
			failure(w, r, 503, "catalog_unavailable", "Catalog refresh failed")
			return
		}
		sendJSON(w, r, 200, map[string]any{"status": "ok", "levels": len(snapshot.Levels), "release": snapshot.Release})
	case r.URL.Path == "/version":
		sendJSON(w, r, 200, map[string]string{"version": s.version})
	default:
		failure(w, r, 404, "not_found", "Not found")
	}
}
func (s *Server) snapshot(w http.ResponseWriter, r *http.Request) *catalog.Snapshot {
	snapshot, err := s.store.Current()
	if err != nil {
		s.log.Error("catalog refresh rejected; keeping last good release", "error", err)
	}
	if snapshot == nil {
		failure(w, r, 503, "catalog_unavailable", "Catalog unavailable")
	}
	return snapshot
}
func (s *Server) levels(w http.ResponseWriter, r *http.Request) {
	q, err := parseQuery(r)
	if err != nil {
		failure(w, r, 400, "bad_query", err.Error())
		return
	}
	if len(q["schema"]) != 1 || q.Get("schema") != "1" {
		failure(w, r, 400, "bad_schema", "schema=1 is required")
		return
	}
	activeOnly := false
	if values, ok := q["activeOnly"]; ok {
		if len(values) != 1 || (values[0] != "1" && values[0] != "0") {
			failure(w, r, 400, "bad_query", "activeOnly must appear once and be 0 or 1")
			return
		}
		activeOnly = values[0] == "1"
	}
	limit := 10
	if values, ok := q["limit"]; ok {
		if len(values) != 1 {
			failure(w, r, 400, "bad_limit", "limit must appear once")
			return
		}
		n, err := strconv.Atoi(values[0])
		if err != nil || n < 1 || n > 100 {
			failure(w, r, 400, "bad_limit", "limit must be an integer from 1 to 100")
			return
		}
		limit = n
	}
	after := 0
	if values, ok := q["cursor"]; ok {
		if len(values) != 1 {
			failure(w, r, 400, "bad_cursor", "cursor must appear once")
			return
		}
		after, err = decodeCursor(values[0])
		if err != nil {
			failure(w, r, 400, "bad_cursor", "Invalid cursor")
			return
		}
	}
	snapshot := s.snapshot(w, r)
	if snapshot == nil {
		return
	}
	if after > 0 {
		i := sort.Search(len(snapshot.Levels), func(i int) bool { return snapshot.Levels[i].Number >= after })
		if i == len(snapshot.Levels) || snapshot.Levels[i].Number != after {
			failure(w, r, 400, "bad_cursor", "Cursor does not refer to a published level")
			return
		}
	}
	levels := snapshot.Levels
	if activeOnly {
		levels = make([]catalog.Level, 0, len(snapshot.Levels))
		for _, level := range snapshot.Levels {
			if !snapshot.Archived[level.ID] {
				levels = append(levels, level)
			}
		}
	}
	start := sort.Search(len(levels), func(i int) bool { return levels[i].Number > after })
	end := min(start+limit, len(levels))
	result := page{Schema: 1, Levels: make([]catalog.Level, 0, end-start)}
	result.Levels = append(result.Levels, levels[start:end]...)
	if end < len(levels) {
		b, _ := json.Marshal(cursor{1, levels[end-1].Number})
		next := base64.RawURLEncoding.EncodeToString(b)
		result.NextCursor = &next
	}
	sendJSON(w, r, 200, result)
}
func (s *Server) image(w http.ResponseWriter, r *http.Request) {
	snapshot := s.snapshot(w, r)
	if snapshot == nil {
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/v1/images/")
	b, ok := snapshot.Images[name]
	if !ok {
		failure(w, r, 404, "not_found", "Image not found")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("ETag", `"`+strings.TrimSuffix(name, ".json")+`"`)
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(b))
}
func decodeCursor(encoded string) (int, error) {
	if len(encoded) == 0 || len(encoded) > 200 {
		return 0, fmt.Errorf("invalid cursor length")
	}
	b, err := base64.RawURLEncoding.Strict().DecodeString(encoded)
	if err != nil {
		return 0, err
	}
	var c cursor
	decoder := json.NewDecoder(bytes.NewReader(b))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&c); err != nil {
		return 0, err
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return 0, fmt.Errorf("trailing cursor data")
	}
	if c.Version != 1 || c.After < 1 {
		return 0, fmt.Errorf("invalid cursor values")
	}
	return c.After, nil
}
func sendJSON(w http.ResponseWriter, r *http.Request, status int, value any) {
	b, err := json.Marshal(value)
	if err != nil {
		status = 500
		b = []byte(`{"error":{"code":"internal_error","message":"JSON encoding failed"}}`)
	}
	b = append(b, '\n')
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(b)
	}
}
func failure(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	var e apiError
	e.Error.Code = code
	e.Error.Message = message
	sendJSON(w, r, status, e)
}
