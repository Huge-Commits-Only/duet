package game

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Tests write game.json with Flush: a timer firing after a test would write into its removed folder.
// Nor may a vote timer fire: tests move the clock and call dropped themselves.
func init() { saveDelay, voteHold, duelPace, closeDelay = time.Hour, time.Hour, time.Hour, 0 }

// disk is what the server would find in the files after a restart.
func disk(g *Game) *store { g.Flush(); return openStore(g.store.dir) }

// game.json is written within saveDelay of a change, and Flush writes it at once.
func TestSaveWaits(t *testing.T) {
	g := started(t, "wolisz")
	g.Flush()
	path := filepath.Join(g.store.dir, "game.json")
	os.Remove(path)
	g.Act("a", "answer", "", "0")
	if _, err := os.Stat(path); err == nil {
		t.Fatal("a tap must not wait for the card")
	}
	g.Flush()
	if r := New(g.store.dir); r.answers != g.answers {
		t.Fatalf("flushed: answers=%v, want %v", r.answers, g.answers)
	}

	defer func(was time.Duration) { saveDelay = was }(saveDelay)
	saveDelay = time.Millisecond
	os.Remove(path)
	g.Act("b", "answer", "", "0")
	for i := 0; i < 200; i++ {
		if _, err := os.Stat(path); err == nil {
			g.Flush() // waits for a write still going on, before the folder is removed
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("game.json was never written")
}

func TestRestartKeepsTheGame(t *testing.T) {
	g := started(t, "skala")
	dir := g.store.dir
	g.Act("a", "answer", "", "50")
	g.Act("b", "answer", "", "52")
	all(g, "next")
	g.Act("b", "answer", "", "30") // b already answered round 2 when the server goes down
	g.Flush()

	r := New(dir)
	if r.phase != "question" || r.round != 2 || r.cur.Q != g.cur.Q || r.points != [2]int{0, 3} || r.answers != [2]int{-1, 30} ||
		r.subj != 1 || r.key != g.key || r.stakes != g.stakes || r.seat("a") != 0 || r.seat("b") != 1 {
		t.Fatalf("restored: phase=%s round=%d points=%v answers=%v subj=%d", r.phase, r.round, r.points, r.answers, r.subj)
	}
	r.Subscribe("a")
	if err := r.Act("a", "answer", "", "31"); err != nil || r.phase != "reveal" || r.points != [2]int{3, 3} {
		t.Fatalf("the restored game must simply continue: %v phase=%s points=%v", err, r.phase, r.points)
	}
	if err := r.Act("a", "next", "", ""); err != nil || r.round != 2 { // "Dalej" in the first reveal after a restart…
		t.Fatalf("Dalej waits voteHold for the phone not back yet: %v round=%d", err, r.round)
	}
	at(t, time.Now().Add(voteHold))
	if r.dropped(); r.round != 3 { // …and moves on without it
		t.Fatalf("the reveal after a restart must move on: round=%d", r.round)
	}

	// the join code: needed for a new phone, not for one that already has a seat
	if r.JoinAs("c", "Obcy", "#123456", "", "zły kod", 0) != ErrKey || r.JoinAs("a", "Natalia", "#ff00aa", "f", "", 0) != nil || r.players[0].Form != "f" {
		t.Fatal("join code must guard free seats only")
	}
	if r.JoinAs("a", "Natalia", "#ff00aa", "x", r.key, 0) != ErrBad {
		t.Fatal("unknown form must be rejected")
	}
	if strings.Contains(string(r.view("a")), r.key) || !strings.Contains(string(r.view("")), r.key) {
		t.Fatal("only the projector shows the join code")
	}

	// a drawing round interrupted by a restart counts as out of time; a broken file gives a fresh lobby
	d := started(t, "rysowanie")
	d.Flush()
	if r := New(d.store.dir); r.phase != "reveal" || r.hit {
		t.Fatalf("interrupted drawing: phase=%s", r.phase)
	}
	os.WriteFile(filepath.Join(dir, "game.json"), []byte(`{"Phase":"question","Round":7,"Deck":[]`), 0o644)
	if r := New(dir); r.phase != "lobby" || r.key == "" {
		t.Fatalf("broken state file: phase=%s", r.phase)
	}
}

// Statistics shown on the projector are still there after a restart.
func TestRestartKeepsTheStats(t *testing.T) {
	g := New(t.TempDir())
	g.Subscribe("a")
	g.join("a", "Natalia", "#ff0000")
	g.Act("a", "stats", "", "")
	g.Flush()
	if !New(g.store.dir).showStats {
		t.Fatal("the statistics must survive a restart")
	}
}

// Couples that are not playing keep answers out of tonight's range (0 from New, or the last game's):
// they must not throw away a "blef" round, which takes none before the statements, on a restart.
func TestOtherCouplesAnswersResume(t *testing.T) {
	g := started(t, "blef")
	g.Flush()
	if r := New(g.store.dir); r.phase != "question" || r.mode != "blef" {
		t.Fatalf("phase %s, mode %s after a restart", r.phase, r.mode)
	}
}

// Hand-edited files with a seat, an answer or a record the game has no place for start empty instead of
// crashing it; the file is kept aside.
func TestOutOfRangeFilesStartEmpty(t *testing.T) {
	for _, bad := range []func(g *Game){
		func(g *Game) { g.subj = 5 },
		func(g *Game) { g.answers[0] = 101 }, // skala goes up to 100
		func(g *Game) { g.phase = "pauza" },
		func(g *Game) { g.deck[1].before = &roundRec{Subj: 4} }, // a seat the question comes back about
	} {
		g := started(t, "skala")
		g.mu.Lock()
		bad(g)
		g.save()
		g.mu.Unlock()
		g.Flush()
		if r := New(g.store.dir); r.phase != "lobby" || len(r.pairs[0].players) != 2 {
			t.Fatalf("phase %s, %d players", r.phase, len(r.pairs[0].players))
		}
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "history.json"), []byte(`[{"mode":"wolisz","rounds":8,"pairs":[{"names":["Ala"],"matches":3}]}]`), 0o644)
	os.WriteFile(filepath.Join(dir, "rounds.json"), []byte(`[{"text":"x","subj":4}]`), 0o644)
	g := New(dir)
	if len(g.store.history) != 0 || len(g.store.rounds) != 0 || g.store.stats() == nil {
		t.Fatalf("history %v, rounds %v", g.store.history, g.store.rounds)
	}
	if kept, _ := filepath.Glob(filepath.Join(dir, "*.corrupt-*")); len(kept) != 2 {
		t.Fatalf("kept aside: %v", kept)
	}
}

// A bot saved with a guessable id from before they were secret gets a new one.
func TestOldBotIDReplaced(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "game.json"), []byte(`{"Phase":"lobby","Pairs":[{"Players":[{"ID":"a","Name":"Ala","Color":"#ff00aa"},{"ID":"bot:0:1","Name":"Bot","Color":"#8a8fa3","Bot":true}]}]}`), 0o644)
	g := New(dir)
	if id := g.pairs[0].players[1].ID; id == "bot:0:1" || !strings.HasPrefix(id, "bot:0:1:") {
		t.Fatalf("bot id %q", id)
	}
	if _, err := g.Backup("bot:0:1"); err == nil {
		t.Fatal("the old id must not act as the bot")
	}
}
