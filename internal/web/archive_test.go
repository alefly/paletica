package web

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"paletica/internal/catalog"
	"path/filepath"
	"testing"
)

func TestArchivedLevelsKeepLegacyPagesAndImages(t *testing.T) {
	source := bundle(t, 3)
	content := t.TempDir()
	if _, err := catalog.Publish(source, content); err != nil {
		t.Fatal(err)
	}
	store, err := catalog.NewStore(content)
	if err != nil {
		t.Fatal(err)
	}
	server, err := New(store, slog.New(slog.NewTextHandler(io.Discard, nil)), "test")
	if err != nil {
		t.Fatal(err)
	}
	get := func(url string) *httptest.ResponseRecorder {
		r := httptest.NewRecorder()
		server.ServeHTTP(r, httptest.NewRequest("GET", url, nil))
		return r
	}
	before := get("/v1/levels?schema=1&limit=1")
	var old page
	if err := json.Unmarshal(before.Body.Bytes(), &old); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(source, "levels.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest catalog.Bundle
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest.ArchivedLevelIDs = []string{"test_1", "test_2"}
	raw, _ = json.Marshal(manifest)
	if err := os.WriteFile(filepath.Join(source, "levels.json"), raw, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.Publish(source, content); err != nil {
		t.Fatal(err)
	}
	legacy := get("/v1/levels?schema=1&limit=1")
	if legacy.Code != 200 || legacy.Body.String() != before.Body.String() {
		t.Fatal("legacy page changed after archiving")
	}
	if get("/v1/levels?schema=1&limit=1&cursor="+*old.NextCursor).Code != 200 {
		t.Fatal("old cursor rejected")
	}
	if get(old.Levels[0].Image.URL).Code != 200 {
		t.Fatal("archived image disappeared")
	}
	active := get("/v1/levels?schema=1&activeOnly=1")
	var filtered page
	if err := json.Unmarshal(active.Body.Bytes(), &filtered); err != nil {
		t.Fatal(err)
	}
	if active.Code != 200 || len(filtered.Levels) != 1 || filtered.Levels[0].ID != "test_3" {
		t.Fatal("active filter failed")
	}
	if get("/v1/levels?schema=1&activeOnly=1&cursor="+*old.NextCursor).Code != 200 {
		t.Fatal("archived cursor rejected in active view")
	}
	for _, q := range []string{"activeOnly=yes", "activeOnly=1&activeOnly=0"} {
		if get("/v1/levels?schema=1&"+q).Code != 400 {
			t.Fatal("invalid archive query accepted")
		}
	}
}
