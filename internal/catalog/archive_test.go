package catalog

import "testing"

func TestArchivePreservesPublishedLevels(t *testing.T) {
	dir := fixture(t, 3)
	previous, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	mutate(t, dir, func(b *Bundle) { b.ArchivedLevelIDs = []string{"test_2"} })
	next, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !next.Archived["test_2"] || len(next.Levels) != 3 {
		t.Fatal("archive lost legacy levels")
	}
	if err := Compatible(previous, next); err != nil {
		t.Fatal(err)
	}
	if previous.Levels[1].Image != next.Levels[1].Image {
		t.Fatal("archived image changed")
	}
	store := t.TempDir()
	if _, err := Publish(dir, store); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadPublished(store)
	if err != nil || !loaded.Archived["test_2"] {
		t.Fatalf("archive publication: %v", err)
	}
	mutate(t, dir, func(b *Bundle) { b.ArchivedLevelIDs = nil })
	restored, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := Compatible(next, restored); err != nil {
		t.Fatal(err)
	}
	for _, ids := range [][]string{{"missing"}, {"test_2", "test_2"}} {
		mutate(t, dir, func(b *Bundle) { b.ArchivedLevelIDs = ids })
		if _, err := Load(dir); err == nil {
			t.Fatalf("accepted invalid archive %v", ids)
		}
	}
}
