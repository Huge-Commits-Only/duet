package game

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// BenchmarkStart deals a mix from about 9000 questions for a couple with years of history:
// the deck and the question that comes back must not keep a Raspberry Pi busy for seconds.
func BenchmarkStart(b *testing.B) {
	dir := b.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "questions"), 0o755); err != nil {
		b.Fatal(err)
	}
	var rounds []roundRec
	for _, m := range modes {
		if m.id == "mix" || m.id == "rocznica" {
			continue
		}
		items := make([]question, 600) // with the built-in packs, about 9000 questions
		for i := range items {
			items[i] = question{Tone: "lekko", Topic: "codziennosc", Q: fmt.Sprintf("Pytanie %s %d?", m.id, i), A: "Tak", B: "Nie",
				Options: []string{"Tak", "Nie"}, Level: 1 + i%3, Kind: []string{"prawda", "wyzwanie"}[i%2], Max: 10}
			if i < 400 { // about 5000 answered rounds, all old enough to come back
				rounds = append(rounds, roundRec{When: time.Now().AddDate(0, -3, 0), Mode: m.id, ID: items[i].id(m.id), Names: [2]string{"Natalia", "Jan"}, Subj: -1})
			}
		}
		pack, _ := json.Marshal(map[string]any{"mode": m.id, "items": items})
		if err := os.WriteFile(filepath.Join(dir, "questions", m.id+".json"), pack, 0o644); err != nil {
			b.Fatal(err)
		}
	}
	history, _ := json.Marshal(rounds)
	if err := os.WriteFile(filepath.Join(dir, "rounds.json"), history, 0o644); err != nil {
		b.Fatal(err)
	}
	g := New(dir)
	g.Subscribe("a")
	g.Subscribe("b")
	g.join("a", "Natalia", "#ff00aa")
	g.join("b", "Jan", "#00ffaa")
	g.cfg["mode"] = "mix"
	for b.Loop() {
		if err := g.start(); err != nil {
			b.Fatal(err)
		}
	}
}

// A question comes back only after most of the others: with 300 eight long evenings have no repeat,
// and from a smaller pool the next game repeats as little of the last one as the pool allows.
func TestNoRepeats(t *testing.T) {
	for _, c := range []struct{ pool, games int }{{300, 8}, {80, 20}, {50, 20}} {
		g := New(t.TempDir())
		pool := make([]question, c.pool)
		for i := range pool {
			pool[i] = question{Tone: "lekko", A: fmt.Sprint(i), B: "b"}
		}
		ever, last := map[string]bool{}, map[string]bool{}
		for game := range c.games {
			now, again, back := map[string]bool{}, 0, 0
			for _, q := range g.pick("wolisz", pool, 36) {
				id := q.id("wolisz")
				if last[id] {
					again++
				}
				if ever[id] {
					back++
				}
				now[id], ever[id] = true, true
				g.store.mark(id)
			}
			if len(now) != 36 || game > 0 && again != max(0, 2*36-c.pool) || c.pool == 300 && back > 0 {
				t.Fatalf("pool %d, game %d: %d questions, %d from the game before, %d seen before", c.pool, game+1, len(now), again, back)
			}
			last = now
		}
	}
}

func TestBotGameUsesNothingUp(t *testing.T) {
	g := started(t, "wolisz")
	g.players[1].Bot = true
	g.used()
	if len(g.store.asked) != 0 {
		t.Fatal("a game with a bot is a test and must not use questions up")
	}
	g.players[1].Bot = false
	g.used()
	if len(g.store.asked) != 1 {
		t.Fatal("a real game uses the question up")
	}
}

func TestMix(t *testing.T) {
	g := started(t, "mix")
	if g.rounds != 8 {
		t.Fatalf("a short mix is 8 rounds, got %d", g.rounds)
	}
	modes, spotlight := map[string]int{}, [2]int{}
	for i, c := range g.deck {
		modes[c.mode]++
		if i%2 == 1 && c.mode != g.deck[i-1].mode {
			t.Fatalf("rounds come in pairs of the same mode: %d", i)
		}
	}
	if len(modes) != 4 {
		t.Fatalf("8 rounds are 4 modes, 2 rounds each: %v", modes)
	}
	// play it through with whatever each mode needs
	for g.phase != "end" {
		if s := g.subject(); s >= 0 {
			spotlight[s]++
		}
		ids := [2]string{"a", "b"}
		switch g.mode {
		case "wyzwania":
			g.Act(ids[g.subject()], "answer", "", "1")
			g.Act(ids[1-g.subject()], "answer", "", "0")
			continue
		case "blef":
			g.Act(ids[g.subject()], "answer", "0", "raz\ndwa\ntrzy")
			g.Act(ids[1-g.subject()], "answer", "", "0")
		case "telepatia":
			g.Act("a", "answer", "", "x")
			g.Act("b", "answer", "", "x")
		case "rysowanie":
			g.Act(ids[1-g.subject()], "answer", "", g.cur.Q)
		default:
			g.Act("a", "answer", "", "0")
			g.Act("b", "answer", "", "0")
		}
		if g.phase == "reveal" {
			all(g, "next")
		}
	}
	if spotlight[0] != spotlight[1] {
		t.Fatalf("spotlight must be shared equally: %v", spotlight)
	}
}

func TestMixedTone(t *testing.T) {
	g := New(t.TempDir())
	all := loadQuestions(t.TempDir())
	tones := func() map[string]bool {
		seen := map[string]bool{}
		for _, c := range g.cards("wolisz", all, 1000) {
			seen[c.q.Tone] = true
		}
		return seen
	}
	if got := tones(); len(got) != 1 || !got["lekko"] {
		t.Fatalf("a single tone draws only from it: %v", got)
	}
	g.cfg["tone"] = "mieszany"
	if got := tones(); len(got) != 3 {
		t.Fatalf("the mixed tone draws from all three: %v", got)
	}
	twice := map[string][]question{"telepatia": {{Tone: "lekko", Q: "Kot"}, {Tone: "pikantnie", Q: "Kot"}}}
	if n := len(g.cards("telepatia", twice, 10)); n != 1 {
		t.Fatalf("the same text in two tones is one question, dealt %d times", n)
	}
}
