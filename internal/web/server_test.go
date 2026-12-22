package web

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"paletica/internal/catalog"
)

func bundle(t *testing.T, count int) string {
	t.Helper()
	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, "images"), 0755)
	b, err := os.ReadFile("../../examples/demo/levels.json")
	if err != nil {
		t.Fatal(err)
	}
	var source catalog.Bundle
	if err := json.Unmarshal(b, &source); err != nil {
		t.Fatal(err)
	}
	base := source.Levels[0]
	source.Levels = []catalog.Level{}
	for i := 1; i <= count; i++ {
		level := base
		level.ID = fmt.Sprintf("test_%d", i)
		level.Number = i
		source.Levels = append(source.Levels, level)
	}
	b, _ = json.Marshal(source)
	if err := os.WriteFile(filepath.Join(dir, "levels.json"), b, 0644); err != nil {
		t.Fatal(err)
	}
	image, err := os.ReadFile("../../examples/demo/images/demo_sun_01.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "images", "demo_sun_01.json"), image, 0644); err != nil {
		t.Fatal(err)
	}
	return dir
}
func setup(t *testing.T, count int) (http.Handler, string) {
	t.Helper()
	content := t.TempDir()
	if _, err := catalog.Publish(bundle(t, count), content); err != nil {
		t.Fatal(err)
	}
	store, err := catalog.NewStore(content)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := New(store, slog.New(slog.NewTextHandler(io.Discard, nil)), "test-build")
	if err != nil {
		t.Fatal(err)
	}
	return handler, content
}
func get(handler http.Handler, method, path string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w
}
func TestLevelsPaginationAndImageIntegrity(t *testing.T) {
	handler, _ := setup(t, 11)
	response := get(handler, "GET", "/v1/levels?schema=1")
	if response.Code != 200 || response.Header().Get("Content-Type") != "application/json; charset=utf-8" {
		t.Fatal(response.Code, response.Header())
	}
	var first page
	if err := json.Unmarshal(response.Body.Bytes(), &first); err != nil {
		t.Fatal(err)
	}
	if first.Schema != 1 || len(first.Levels) != 10 || first.NextCursor == nil {
		t.Fatal("wrong first page", response.Body.String())
	}
	for i, level := range first.Levels {
		if level.Number != i+1 {
			t.Fatal("levels are not sorted")
		}
	}
	secondResponse := get(handler, "GET", "/v1/levels?schema=1&cursor="+url.QueryEscape(*first.NextCursor))
	var second page
	json.Unmarshal(secondResponse.Body.Bytes(), &second)
	if secondResponse.Code != 200 || len(second.Levels) != 1 || second.Levels[0].Number != 11 || second.NextCursor != nil {
		t.Fatal("wrong second page", secondResponse.Body.String())
	}
	image := first.Levels[0].Image
	imageResponse := get(handler, "GET", image.URL)
	if imageResponse.Code != 200 || imageResponse.Header().Get("Content-Type") != "application/json; charset=utf-8" {
		t.Fatal("image unavailable")
	}
	digest := sha256.Sum256(imageResponse.Body.Bytes())
	if hex.EncodeToString(digest[:]) != image.SHA256 || len(imageResponse.Body.Bytes()) != image.Bytes {
		t.Fatal("image.sha256 or bytes does not describe exact image bytes")
	}
	head := get(handler, "HEAD", image.URL)
	if head.Code != 200 || head.Body.Len() != 0 || head.Header().Get("Content-Length") != strconv.Itoa(image.Bytes) {
		t.Fatal("HEAD image contract broken")
	}
	request := httptest.NewRequest("GET", image.URL, nil)
	request.Header.Set("If-None-Match", imageResponse.Header().Get("ETag"))
	cached := httptest.NewRecorder()
	handler.ServeHTTP(cached, request)
	if cached.Code != 304 || cached.Body.Len() != 0 {
		t.Fatal("image ETag revalidation failed")
	}
	request = httptest.NewRequest("GET", image.URL, nil)
	request.Header.Set("Range", "bytes=0-9")
	partial := httptest.NewRecorder()
	handler.ServeHTTP(partial, request)
	if partial.Code != 206 || partial.Body.Len() != 10 {
		t.Fatal("partial image transfer failed")
	}
}
func TestEmptyCatalogContract(t *testing.T) {
	handler, _ := setup(t, 0)
	response := get(handler, "GET", "/v1/levels?schema=1")
	if response.Code != 200 || strings.TrimSpace(response.Body.String()) != `{"schema":1,"nextCursor":null,"levels":[]}` {
		t.Fatal(response.Code, response.Body.String())
	}
}
func TestBadQueries(t *testing.T) {
	handler, _ := setup(t, 1)
	cases := map[string]string{
		"": "bad_schema", "?schema=2": "bad_schema", "?schema=1&schema=1": "bad_schema",
		"?schema=1&limit=0": "bad_limit", "?schema=1&limit=101": "bad_limit", "?schema=1&limit=no": "bad_limit", "?schema=1&limit=1&limit=2": "bad_limit",
		"?schema=1&cursor=": "bad_cursor", "?schema=1&cursor=broken": "bad_cursor", "?schema=1&cursor=eyJ2IjoxLCJhZnRlciI6OTl9": "bad_cursor",
		"?schema=1&cursor=eyJ2IjoyLCJhZnRlciI6MX0": "bad_cursor", "?schema=1&cursor=x&cursor=y": "bad_cursor",
	}
	for query, code := range cases {
		t.Run(query, func(t *testing.T) {
			response := get(handler, "GET", "/v1/levels"+query)
			var e apiError
			if err := json.Unmarshal(response.Body.Bytes(), &e); err != nil {
				t.Fatal("error must be JSON", err)
			}
			if response.Code != 400 || e.Error.Code != code || e.Error.Message == "" {
				t.Fatal(response.Code, response.Body.String())
			}
		})
	}
	for _, limit := range []string{"1", "100"} {
		if r := get(handler, "GET", "/v1/levels?schema=1&limit="+limit); r.Code != 200 {
			t.Fatal("valid limit rejected", limit)
		}
	}
}
func TestCursorParserRejectsTrailingAndUnknownData(t *testing.T) {
	for _, encoded := range []string{"", "e30", "eyJ2IjoxLCJhZnRlciI6MH0", "eyJ2IjoxLCJhZnRlciI6MSwieCI6MX0", "eyJ2IjoxLCJhZnRlciI6MX17fQ"} {
		if _, err := decodeCursor(encoded); err == nil {
			t.Fatal("invalid cursor accepted", encoded)
		}
	}
}
func TestPagesAssetsAndMethods(t *testing.T) {
	handler, _ := setup(t, 0)
	routes := map[string]string{"/": "text/html", "/support": "text/html", "/privacy-policy": "text/html", "/legal/paletica.css": "text/css", "/legal/paletica.js": "text/javascript", "/app-ads.txt": "text/plain"}
	for path, contentType := range routes {
		t.Run(path, func(t *testing.T) {
			response := get(handler, "GET", path)
			if response.Code != 200 || !strings.HasPrefix(response.Header().Get("Content-Type"), contentType) || response.Body.Len() == 0 {
				t.Fatal("asset not served", response.Code)
			}
			if contentType == "text/html" {
				for _, required := range []string{"Paletica", `href="/"`, `href="/support"`, `href="/privacy-policy"`, `data-content-language="ru"`, `data-content-language="en"`} {
					if !strings.Contains(response.Body.String(), required) {
						t.Errorf("missing %s", required)
					}
				}
				if !strings.Contains(response.Header().Get("Content-Security-Policy"), "connect-src 'none'") {
					t.Error("site should work without API calls")
				}
			}
			if path == "/app-ads.txt" {
				original, _ := assets.ReadFile("assets/app-ads.txt")
				if response.Body.String() != string(original) {
					t.Fatal("app-ads content changed")
				}
			}
			head := get(handler, "HEAD", path)
			if head.Code != 200 || head.Body.Len() != 0 || head.Header().Get("Content-Length") != strconv.Itoa(response.Body.Len()) {
				t.Fatal("bad HEAD response")
			}
			for _, method := range []string{"POST", "PUT", "DELETE"} {
				rejected := get(handler, method, path)
				if rejected.Code != 405 || rejected.Header().Get("Allow") != "GET, HEAD" {
					t.Fatal("write method accepted", method)
				}
			}
		})
	}
	for _, path := range []string{"/v1/images/missing.json", "/v1/images/../levels.json", "/resources/levels.json", "/legal/../app-ads.txt", "/missing"} {
		response := get(handler, "GET", path)
		var e apiError
		json.Unmarshal(response.Body.Bytes(), &e)
		if response.Code != 404 || e.Error.Code != "not_found" {
			t.Fatal("missing resource must return JSON 404", path, response.Code)
		}
	}
}
func TestLivePublicationAndLastGoodFallback(t *testing.T) {
	handler, content := setup(t, 11)
	firstResponse := get(handler, "GET", "/v1/levels?schema=1&limit=10")
	var first page
	json.Unmarshal(firstResponse.Body.Bytes(), &first)
	oldImage := first.Levels[0].Image.URL
	if _, err := catalog.Publish(bundle(t, 12), content); err != nil {
		t.Fatal(err)
	}
	response := get(handler, "GET", "/v1/levels?schema=1&cursor="+url.QueryEscape(*first.NextCursor))
	var next page
	json.Unmarshal(response.Body.Bytes(), &next)
	if len(next.Levels) != 2 || next.Levels[0].Number != 11 || next.Levels[1].Number != 12 {
		t.Fatal("cursor issued before publication stopped working")
	}
	if get(handler, "GET", oldImage).Code != 200 {
		t.Fatal("previous image URL stopped working")
	}
	os.WriteFile(filepath.Join(content, "current"), []byte("broken"), 0644)
	if get(handler, "GET", "/v1/levels?schema=1").Code != 200 {
		t.Fatal("last good catalog unavailable")
	}
	if get(handler, "GET", "/healthz").Code != 503 {
		t.Fatal("invalid active release must be unhealthy")
	}
	if get(handler, "GET", "/").Code != 200 {
		t.Fatal("catalog failure affected public pages")
	}
}
func TestAPIMethodsAndCORS(t *testing.T) {
	handler, _ := setup(t, 1)
	for _, path := range []string{"/v1/levels?schema=1", "/v1/images/missing.json"} {
		response := get(handler, "OPTIONS", path)
		if response.Code != 204 || response.Header().Get("Access-Control-Allow-Origin") != "*" {
			t.Fatal("CORS preflight failed")
		}
		if response := get(handler, "POST", path); response.Code != 405 {
			t.Fatal("API write accepted")
		}
	}
	head := get(handler, "HEAD", "/v1/levels?schema=1")
	if head.Code != 200 || head.Body.Len() != 0 {
		t.Fatal("HEAD levels failed")
	}
}
