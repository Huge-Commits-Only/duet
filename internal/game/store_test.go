package game

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A question marked again while it is still the latest (settled, then moved on) does not rewrite asked.json.
func TestMarkAgainWritesNothing(t *testing.T) {
	s := openStore(t.TempDir())
	s.mark("x")
	path := filepath.Join(s.dir, "asked.json")
	os.Remove(path)
	if s.mark("x"); fileExists(path) || s.asked["x"] != 1 {
		t.Fatalf("asked = %v, written again", s.asked)
	}
	if s.mark("y"); !fileExists(path) || s.asked["y"] != 2 {
		t.Fatalf("asked = %v, a new one must be saved", s.asked)
	}
}

func fileExists(path string) bool { _, err := os.Stat(path); return err == nil }

// asked.json and backups from before the numbering still load: as asked before anything numbered.
func TestOldAsked(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "asked.json"), []byte(`["x","y"]`), 0o644); err != nil {
		t.Fatal(err)
	}
	s := openStore(dir)
	s.mark("z")
	if s.asked["x"] != 1 || s.asked["y"] != 1 || openStore(dir).asked["z"] != 2 {
		t.Fatalf("asked = %v, want the old ones first and the new one saved after them", s.asked)
	}
	g := started(t, "wolisz")
	all(g, "quit")
	if err := g.Restore("a", []byte(`{"asked":["q"],"yes":[],"history":[]}`)); err != nil || g.store.asked["q"] != 1 {
		t.Fatalf("an older backup: %v, asked = %v", err, g.store.asked)
	}
	g.store.mark("r")
	data, _ := g.Backup("a")
	g.store.asked = map[string]int{}
	if err := g.Restore("a", data); err != nil || g.store.asked["q"] != 1 || g.store.asked["r"] != 2 {
		t.Fatalf("a backup keeps the order: %v, asked = %v", err, g.store.asked)
	}
}

// "Nie pokazuj więcej": the question is gone from every later game, and the ban goes into the backup.
func TestBan(t *testing.T) {
	g := started(t, "wolisz")
	id := g.cur.id("wolisz")
	if err := g.Act("b", "ban", "", ""); err != nil || !strings.Contains(string(g.view("a")), `"banned":true`) {
		t.Fatalf("ban: %v", err)
	}
	all(g, "quit")
	for range 30 { // whatever is drawn, the banned one never comes back
		all(g, "start")
		if slices.ContainsFunc(g.deck, func(c card) bool { return c.q.id("wolisz") == id }) {
			t.Fatal("a banned question was dealt again")
		}
		all(g, "quit")
	}
	g.Act("a", "config", "mode", "kto")
	g.Act("a", "start", "", "")
	for g.phase != "end" {
		all(g, "skip")
	}
	if err := g.Act("b", "again", "", ""); err != nil || g.phase != "question" || g.round != 1 || g.cfg["mode"] != "kto" {
		t.Fatalf("Jeszcze raz starts the same game again: %v phase=%s", err, g.phase)
	}
	if !New(g.store.dir).store.banned[id] {
		t.Fatal("bans must survive a restart")
	}
	data, _ := g.Backup("a")
	if !strings.Contains(string(data), id) {
		t.Fatal("bans belong in the backup")
	}
}

// A damaged file is put aside instead of being overwritten by the next save, and a failed save
// shows in the health check until the file is saved again.
func TestDamagedAndFailedSaves(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "history.json"), []byte(`[{"when":`), 0o644); err != nil {
		t.Fatal(err)
	}
	s := openStore(dir)
	if kept, _ := filepath.Glob(filepath.Join(dir, "history.json.corrupt-*")); len(kept) != 1 || len(s.history) != 0 {
		t.Fatalf("the damaged history must stay on disk: %v", kept)
	}
	blocker := filepath.Join(dir, "yes.json.tmp")
	if err := os.Mkdir(blocker, 0o755); err != nil { // the save cannot create its temporary file
		t.Fatal(err)
	}
	s.addYes("Seks na stole")
	if err := s.failed(); err == nil || !strings.Contains(err.Error(), "yes.json") {
		t.Fatalf("a failed save must be reported: %v", err)
	}
	os.Remove(blocker)
	s.addYes("Kąpiel we dwoje")
	if err := s.failed(); err != nil || len(openStore(dir).yes) != 2 {
		t.Fatalf("saved again: %v", err)
	}
}

// A file with a wrong type inside is put aside whole: nothing half read stays in the game.
func TestDamagedTypeStartsEmpty(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "history.json"), []byte(`[{"when":"2026-01-01T00:00:00Z","mode":"wolisz"},{"mode":5}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	s := openStore(dir)
	if kept, _ := filepath.Glob(filepath.Join(dir, "history.json.corrupt-*")); len(kept) != 1 || len(s.history) != 0 {
		t.Fatalf("history half read: %d records, kept %v", len(s.history), kept)
	}
	// a file that is there but cannot be read is not overwritten either
	if err := os.Mkdir(filepath.Join(dir, "yes.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	if openStore(dir).addYes("Kąpiel we dwoje"); len(openStore(dir).yes) != 1 {
		t.Fatal("an unreadable list must be put aside")
	}
	if kept, _ := filepath.Glob(filepath.Join(dir, "yes.json.corrupt-*")); len(kept) != 1 {
		t.Fatalf("the unreadable list must stay on disk: %v", kept)
	}
}
