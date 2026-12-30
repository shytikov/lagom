package sessions

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCreateOnOpenPersistsSpeedChangeForExistingSession(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	saved := State{Version: Version, ID: "12121212", BookPath: "/books/one.epub",
		Section: 2, Anchor: 42, Speed: 50, BookLabel: "One"}
	if err := Save(path, saved); err != nil {
		t.Fatal(err)
	}
	existing, ok := Load(path)
	if !ok {
		t.Fatal("saved session should load")
	}
	existing.CachePath = path

	updated, err := existing.CreateOnOpen(75, "One")
	if err != nil {
		t.Fatalf("CreateOnOpen: %v", err)
	}
	if updated.Speed != 75 || updated.Section != 2 || updated.Anchor != 42 {
		t.Fatalf("CreateOnOpen changed the wrong fields: %+v", updated)
	}
	reloaded, ok := Load(path)
	if !ok || reloaded.Speed != 75 {
		t.Fatalf("speed change was not persisted: %+v, %v", reloaded, ok)
	}
	// Reopening with the same speed must not rewrite the file.
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reloaded.CreateOnOpen(75, "One"); err != nil {
		t.Fatalf("CreateOnOpen: %v", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("CreateOnOpen rewrote the session when nothing changed")
	}
}

func TestCreateOnOpenCreatesFreshSession(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	fresh := State{BookPath: "/books/one.epub", CachePath: path}
	created, err := fresh.CreateOnOpen(0, "One")
	if err != nil {
		t.Fatalf("CreateOnOpen: %v", err)
	}
	if created.Version != Version || created.Section != -1 || created.Speed != 0 || created.ID != ID(path) {
		t.Fatalf("fresh session = %+v, want version %d, section -1, instant speed, derived ID", created, Version)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("fresh session was not written: %v", err)
	}
}
