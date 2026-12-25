package web

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"paletica/internal/catalog"
)

func TestReorderedNumbersKeepLegacyAPIAndCursors(t *testing.T) {
	source, content := bundle(t, 3), t.TempDir()
	if _, err := catalog.Publish(source, content); err != nil {
		t.Fatal(err)
	}
	store, _ := catalog.NewStore(content)
	server, err := New(store, slog.New(slog.NewTextHandler(io.Discard, nil)), "test")
	if err != nil {
		t.Fatal(err)
	}
	get := func(url string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		server.ServeHTTP(response, httptest.NewRequest("GET", url, nil))
		return response
	}
	before := get("/v1/levels?schema=1&limit=1")
	var old page
	json.Unmarshal(before.Body.Bytes(), &old)
	raw, _ := os.ReadFile(filepath.Join(source, "levels.json"))
	var manifest catalog.Bundle
	json.Unmarshal(raw, &manifest)
	manifest.Levels[0].Number, manifest.Levels[2].Number = 3, 1
	raw, _ = json.Marshal(manifest)
	os.WriteFile(filepath.Join(source, "levels.json"), raw, 0644)
	if _, err := catalog.Publish(source, content); err != nil {
		t.Fatal(err)
	}
	response := get("/v1/levels?schema=1")
	var reordered page
	if err := json.Unmarshal(response.Body.Bytes(), &reordered); err != nil {
		t.Fatal(err)
	}
	if response.Code != 200 || reordered.Levels[0].ID != "test_3" || reordered.Levels[0].Number != 1 || reordered.Levels[2].ID != "test_1" {
		t.Fatal("legacy request did not return new numbers")
	}
	continuation := get("/v1/levels?schema=1&limit=1&cursor=" + *old.NextCursor)
	var next page
	json.Unmarshal(continuation.Body.Bytes(), &next)
	if continuation.Code != 200 || len(next.Levels) != 1 || next.Levels[0].Number != 2 {
		t.Fatal("old cursor stopped working")
	}
	if get(old.Levels[0].Image.URL).Code != 200 {
		t.Fatal("old image URL stopped working")
	}
	if get("/v1/levels?schema=1&activeOnly=1").Code != 200 {
		t.Fatal("active view stopped working")
	}
}
