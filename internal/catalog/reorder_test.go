package catalog

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestPublishedLevelsCanExchangeNumbers(t *testing.T) {
	source := fixture(t, 3)
	content := filepath.Join(t.TempDir(), "content")
	first, err := Publish(source, content)
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(content)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := store.Current()
	mutate(t, source, func(b *Bundle) {
		b.Levels[0].Number, b.Levels[2].Number = b.Levels[2].Number, b.Levels[0].Number
	})
	next, err := Load(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := Compatible(before, next); err != nil {
		t.Fatal(err)
	}
	second, err := Publish(source, content)
	if err != nil || second == first {
		t.Fatalf("reorder publication: %v", err)
	}
	after, err := store.Current()
	if err != nil || after.Levels[0].ID != "test_3" || after.Levels[2].ID != "test_1" {
		t.Fatalf("live reorder: %v", err)
	}
	oldByID := map[string]Level{}
	for _, level := range before.Levels {
		oldByID[level.ID] = level
	}
	for _, level := range after.Levels {
		previous := oldByID[level.ID]
		previous.Number = level.Number
		a, _ := json.Marshal(previous)
		b, _ := json.Marshal(level)
		if string(a) != string(b) {
			t.Fatal("reorder modified content", level.ID)
		}
		if string(before.Images[filepath.Base(level.Image.URL)]) != string(after.Images[filepath.Base(level.Image.URL)]) {
			t.Fatal("image bytes changed")
		}
	}
	mutate(t, source, func(b *Bundle) { b.Levels[0].Colors[0].Recipe = []int{3, 1} })
	if _, err := Publish(source, content); err == nil {
		t.Fatal("content change disguised as reorder accepted")
	}
	active, _ := currentName(content)
	if active != second {
		t.Fatal("failed change replaced current")
	}
}

func TestReorderPreservesPublishedNumberSet(t *testing.T) {
	previous, _ := Load(fixture(t, 3))
	for _, numbers := range [][]int{{1, 2, 4}, {10, 20, 30}} {
		source := fixture(t, 3)
		mutate(t, source, func(b *Bundle) {
			for i := range b.Levels {
				b.Levels[i].Number = numbers[i]
			}
		})
		next, err := Load(source)
		if err != nil {
			t.Fatal(err)
		}
		if Compatible(previous, next) == nil {
			t.Fatal("published number removed", numbers)
		}
	}
	// A simultaneous append is allowed while the existing numbers are permuted.
	source := fixture(t, 4)
	mutate(t, source, func(b *Bundle) { b.Levels[0].Number, b.Levels[2].Number = 3, 1 })
	next, _ := Load(source)
	if err := Compatible(previous, next); err != nil {
		t.Fatal(err)
	}
}
