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
	g := New(t.TempDir())
	s := g.store
	s.mark("x")
	g.Flush()
	if s.mark("x"); len(s.waiting) != 0 || s.asked["x"] != 1 {
		t.Fatalf("asked = %v, written again", s.asked)
	}
	if s.mark("y"); disk(g).asked["y"] != 2 {
		t.Fatalf("asked = %v, a new one must be saved", s.asked)
	}
}

// asked.json and backups from before the numbering still load: as asked before anything numbered.
func TestOldAsked(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "asked.json"), []byte(`["x","y"]`), 0o644); err != nil {
		t.Fatal(err)
	}
	old := New(dir)
	old.store.mark("z")
	if s := disk(old); s.asked["x"] != 1 || s.asked["y"] != 1 || s.asked["z"] != 2 {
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
	playThrough(g, same)
	lastScreen(g)
	if err := g.Act("b", "again", "", ""); err != nil || g.phase != "end" {
		t.Fatalf("one tap of Jeszcze raz took the result away from the other one: %v phase=%s", err, g.phase)
	}
	if err := g.Act("a", "again", "", ""); err != nil || g.phase != "question" || g.round != 1 || g.cfg["mode"] != "kto" {
		t.Fatalf("Jeszcze raz starts the same game again: %v phase=%s", err, g.phase)
	}
	if !disk(g).banned[id] {
		t.Fatal("bans must survive a restart")
	}
	data, _ := g.Backup("a")
	if !strings.Contains(string(data), id) {
		t.Fatal("bans belong in the backup")
	}
}

// A damaged file is put aside instead of being overwritten by the next save, and a failed save
// shows in the health check until it works: it is tried again without waiting for another change.
func TestDamagedAndFailedSaves(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "history.json"), []byte(`[{"when":`), 0o644); err != nil {
		t.Fatal(err)
	}
	g := New(dir)
	if kept, _ := filepath.Glob(filepath.Join(dir, "history.json.corrupt-*")); len(kept) != 1 || len(g.store.history) != 0 {
		t.Fatalf("the damaged history must stay on disk: %v", kept)
	}
	blocker := filepath.Join(dir, "yes.json.tmp")
	if err := os.Mkdir(blocker, 0o755); err != nil { // the save cannot create its temporary file
		t.Fatal(err)
	}
	screen := g.Subscribe("")
	g.store.addYes("Seks na stole")
	g.Flush()
	if err := g.Healthy(); err == nil || !strings.Contains(err.Error(), "yes.json") || !strings.Contains(string(<-screen), `"unsaved":true`) {
		t.Fatalf("a failed save must be reported, on the projector too: %v", err)
	}
	os.Remove(blocker)
	if s := disk(g); g.Healthy() != nil || len(s.yes) != 1 || strings.Contains(string(<-screen), `"unsaved":true`) {
		t.Fatalf("saved again: %v, %v", g.Healthy(), s.yes)
	}
	taken := filepath.Join(dir, "taken")
	if err := os.MkdirAll(filepath.Join(taken, "x"), 0o755); err != nil { // no file can take its place
		t.Fatal(err)
	}
	if err := writeFile(taken, []byte("[]")); err == nil {
		t.Fatal("a folder with something in it was replaced")
	}
	if _, err := os.Stat(taken + ".tmp"); err == nil {
		t.Fatal("a failed save must not leave its unfinished file on the card")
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
	g := New(dir)
	if g.store.addYes("Kąpiel we dwoje"); len(disk(g).yes) != 1 {
		t.Fatal("an unreadable list must be put aside")
	}
	if kept, _ := filepath.Glob(filepath.Join(dir, "yes.json.corrupt-*")); len(kept) != 1 {
		t.Fatalf("the unreadable list must stay on disk: %v", kept)
	}
}

// The end comes in screens: the envelope first, opened by a tap, and the prize stays in the menu until it is ticked off.
func TestPrize(t *testing.T) {
	g := started(t, "znasz") // a asks for a massage, b for washing up
	guest := g.Subscribe("c")
	g.JoinAs("c", "Ewa", "#0000ff", "", g.key, 1) // sits down to watch: the prize is still won
	for g.phase == "question" {
		g.Act("a", "answer", "", "0")
		g.Act("b", "answer", "", map[bool]string{true: "0", false: "1"}[g.subj == 0]) // only b guesses right
		all(g, "next")
	}
	if v := viewOf(g, "a"); v.End != "wygrana" || !v.Sealed || v.Stakes != nil || strings.Contains(string(g.view("")), "zmywanie") {
		t.Fatalf("the prize waits in its envelope: %+v", v)
	}
	if g.Act("a", "next", "", "") == nil || g.Act("a", "again", "", "") == nil {
		t.Fatal("nobody gets past a closed envelope")
	}
	if err := g.Act("b", "open", "", ""); err != nil || endView(g, "").Stakes != [2]string{"", "zmywanie"} || endView(g, "").Winner != 1 {
		t.Fatalf("b won, so only b's stake comes out: %v %+v", err, endView(g, ""))
	}
	g.Act("a", "next", "", "")
	if g.endStep != 0 {
		t.Fatal("the next screen waits for both")
	}
	if g.Act("b", "next", "", ""); viewOf(g, "a").End != "zgodnosc" || g.Act("a", "again", "", "") == nil {
		t.Fatalf("then how well the answers matched: %+v", viewOf(g, "a").End)
	}
	if lastScreen(g); viewOf(g, "a").End != "koniec" {
		t.Fatalf("the last screen: %s", viewOf(g, "a").End)
	}
	all(g, "quit")
	g.Unsubscribe(guest)

	want := []prize{{For: "Jan", From: "Natalia", Text: "zmywanie"}}
	same := func(ps []prize) bool {
		return slices.EqualFunc(ps, want, func(a, b prize) bool { return a.For == b.For && a.From == b.From && a.Text == b.Text && a.ID != "" })
	}
	if !same(viewOf(g, "a").Prizes) || !same(disk(g).prizes) {
		t.Fatalf("to be claimed, also tomorrow: %+v", viewOf(g, "a").Prizes)
	}
	copied, _ := g.Backup("a")
	id := viewOf(g, "a").Prizes[0].ID
	if g.Act("a", "claimed", "", "nic") == nil || g.Act("a", "claimed", "", id) != nil || len(disk(g).prizes) != 0 {
		t.Fatal("ticking it off takes it away for good")
	}
	if err := g.Restore("a", copied); err != nil || !same(viewOf(g, "a").Prizes) {
		t.Fatalf("a backup holds the prizes: %v %+v", err, viewOf(g, "a").Prizes)
	}
	// guests at the table do not see what the couple at home owe each other
	g.Subscribe("c")
	if g.JoinAs("c", "Ewa", "#0000ff", "", g.key, 1); viewOf(g, "a").Prizes != nil || g.Act("a", "claimed", "", id) == nil {
		t.Fatal("guests see the prizes")
	}
}
