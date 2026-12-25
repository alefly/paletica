package web

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"paletica/internal/catalog"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestArchivedLevelsHiddenByDefaultKeepLegacyAccessAndImages(t *testing.T) {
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
	legacy := get("/v1/levels?schema=1&limit=1&activeOnly=0")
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

	defaultPage := get("/v1/levels?schema=1")
	if defaultPage.Code != 200 || defaultPage.Body.String() != active.Body.String() {
		t.Fatal("default catalogue includes archived levels", defaultPage.Body.String())
	}
	continuation := get("/v1/levels?schema=1&cursor=" + *old.NextCursor)
	var continued page
	if err := json.Unmarshal(continuation.Body.Bytes(), &continued); err != nil {
		t.Fatal(err)
	}
	if continuation.Code != 200 || len(continued.Levels) != 1 || continued.Levels[0].ID != "test_3" {
		t.Fatal("old cursor does not skip archived levels by default")
	}
	manifest.ArchivedLevelIDs = []string{"test_1", "test_2", "test_3"}
	raw, _ = json.Marshal(manifest)
	if err := os.WriteFile(filepath.Join(source, "levels.json"), raw, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.Publish(source, content); err != nil {
		t.Fatal(err)
	}
	empty := get("/v1/levels?schema=1")
	if empty.Code != 200 || strings.TrimSpace(empty.Body.String()) != "{\"schema\":1,\"nextCursor\":null,\"levels\":[]}" {
		t.Fatal("fully archived catalogue is not an empty schema=1 page", empty.Body.String())
	}
	if get("/v1/levels?schema=1&cursor="+*old.NextCursor).Code != 200 || get(old.Levels[0].Image.URL).Code != 200 {
		t.Fatal("archiving all levels broke an old cursor or image")
	}
	full := get("/v1/levels?schema=1&activeOnly=0")
	var all page
	if err := json.Unmarshal(full.Body.Bytes(), &all); err != nil {
		t.Fatal(err)
	}
	if full.Code != 200 || len(all.Levels) != 3 {
		t.Fatal("explicit full catalogue lost archived levels")
	}
	manifest.ArchivedLevelIDs = []string{"test_2", "test_3"}
	raw, _ = json.Marshal(manifest)
	if err := os.WriteFile(filepath.Join(source, "levels.json"), raw, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.Publish(source, content); err != nil {
		t.Fatal(err)
	}
	restored := get("/v1/levels?schema=1&limit=1")
	var restoredPage page
	if err := json.Unmarshal(restored.Body.Bytes(), &restoredPage); err != nil {
		t.Fatal(err)
	}
	if restored.Code != 200 || len(restoredPage.Levels) != 1 || restoredPage.NextCursor != nil || !reflect.DeepEqual(restoredPage.Levels[0], old.Levels[0]) {
		t.Fatal("restoring a level changed its original data")
	}
	for _, q := range []string{"activeOnly=yes", "activeOnly=1&activeOnly=0", "activeOnly="} {
		if get("/v1/levels?schema=1&"+q).Code != 400 {
			t.Fatal("invalid archive query accepted")
		}
	}
}
