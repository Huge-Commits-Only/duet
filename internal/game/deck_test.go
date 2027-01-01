package game

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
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

// The mix has the modes and rounds set in the menu, up to two in a row, the duel last, and it is there the next evening.
func TestMix(t *testing.T) {
	g := New(t.TempDir())
	g.Subscribe("a")
	g.Subscribe("b")
	g.join("a", "Natalia", "#ff00aa")
	g.join("b", "Jan", "#00ffaa")
	if v := viewOf(g, "a"); len(v.Mix) != len(mixModes) || v.Mix["tak"] != 2 || v.Mix["pojedynek"] != 1 || v.MixMins < 30 {
		t.Fatalf("to begin with two rounds of every mode and a duel: %v, %d min", v.Mix, v.MixMins)
	}
	g.Act("a", "config", "length", "krotka")
	if m := g.mixRounds(); m["tak"] != 1 || m["pojedynek"] != 1 {
		t.Fatalf("the length sets every mode that is on: %v", m)
	}
	for _, bad := range []string{"tak:11", "tak:-1", "tak", "rozmowy:1", "mix:1", "pojedynek:2"} {
		if g.Act("a", "config", "mix", bad) == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	want := map[string]int{"wolisz": 3, "blef": 4, "rysowanie": 1, "wyzwania": 2, "pojedynek": 1}
	for _, m := range mixModes {
		if err := g.Act("a", "config", "mix", m+":0"); err != nil {
			t.Fatal(err)
		}
	}
	if err := g.Act("a", "start", "", ""); err != errNoModes || g.phase != "lobby" {
		t.Fatalf("a mix of nothing: %v", err)
	}
	for m, n := range want {
		g.Act("a", "config", "mix", fmt.Sprint(m, ":", n))
	}
	if disk(g).meta.Mix["blef"] != 4 {
		t.Fatal("the mix is not there the next evening")
	}
	if err := begin(g, "a"); err != nil {
		t.Fatal(err)
	}
	modes, spotlight, row := map[string]int{}, [2]int{}, 0
	for i, c := range g.deck {
		if modes[c.mode]++; i > 0 && c.mode == g.deck[i-1].mode {
			row++
		} else {
			row = 1
		}
		if row > 2 && c.mode != "blef" { // once the others ran out, the last mode goes on alone
			t.Fatalf("round %d: %s for the %d. time in a row", i+1, c.mode, row)
		}
	}
	if !maps.Equal(modes, want) || g.deck[len(g.deck)-1].mode != "pojedynek" {
		t.Fatalf("dealt %v, want %v and the duel last", modes, want)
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
			g.Act(ids[g.subject()], "answer", "0", bluffing(g))
			g.Act(ids[1-g.subject()], "answer", "", "0")
		case "pojedynek":
			g.duel.Points[0] = duelGoal
			g.duelNext()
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
	if spotlight[0]-spotlight[1] > 1 || spotlight[1]-spotlight[0] > 1 { // one more for somebody when the rounds are odd
		t.Fatalf("spotlight must be shared equally: %v", spotlight)
	}
}

func TestMixedTone(t *testing.T) {
	g := New(t.TempDir())
	all := loadQuestions(t.TempDir())
	tones := func() map[string]bool {
		seen := map[string]bool{}
		for _, c := range g.cards("wolisz", g.cfg["tone"], all, 1000) {
			seen[c.q.Tone] = true
		}
		return seen
	}
	if got := tones(); len(got) != 1 || !got["lekko"] {
		t.Fatalf("a single tone draws only from it: %v", got)
	}
	g.cfg["tone"] = "mieszany"
	if got := tones(); len(got) != 4 { // one couple: Ostro joins the mix
		t.Fatalf("the mixed tone draws from all four: %v", got)
	}
	twice := map[string][]question{"telepatia": {{Tone: "lekko", Q: "Kot"}, {Tone: "pikantnie", Q: "Kot"}}}
	if n := len(g.cards("telepatia", "mieszany", twice, 10)); n != 1 {
		t.Fatalf("the same text in two tones is one question, dealt %d times", n)
	}
}

// dealt seats couples with the given forms ("" = not chosen), two per couple, and starts a game of mode
// dealt from qs alone.
func dealt(t *testing.T, mode string, qs []question, want int, forms ...string) *Game {
	t.Helper()
	g := New(t.TempDir())
	for i, f := range forms {
		id := fmt.Sprint("p", i)
		g.Subscribe(id)
		if err := g.JoinAs(id, "Gracz "+id, fmt.Sprintf("#0000%02x", i), f, g.key, i/2); err != nil {
			t.Fatal(err)
		}
	}
	g.playing = g.live()
	g.deck = g.cards(mode, "lekko", map[string][]question{mode: qs}, want)
	g.rounds, g.round, g.phase = len(g.deck), 0, "question"
	return g
}

// genderedCards makes cards of mode for every pair of forms in who and to, n of each.
func genderedCards(mode string, n int) []question {
	var out []question
	for _, who := range []string{"", "m", "f"} {
		for _, to := range []string{"", "m", "f"} {
			for i := range n {
				q := question{Tone: "lekko", Who: who, To: to, Q: fmt.Sprintf("Pytanie %s %s %d?", who, to, i), Options: []string{"Tak", "Nie"},
					A: fmt.Sprint("A ", who, to, i), B: "B"}
				if mode == "wyzwania" {
					q.Kind = "wyzwanie"
					out = append(out, q)
					q.Q, q.Kind = q.Q+" Prawda", "prawda"
				}
				out = append(out, q)
			}
		}
	}
	return out
}

// played goes through the game and checks every card against the forms of the one in the spotlight and their
// partner (either way round when nobody is); it returns the cards played.
func played(t *testing.T, g *Game) []question {
	t.Helper()
	suits := func(q question, p *pair, s int) bool {
		return (q.Who == "" || q.Who == p.players[s].Form) && (q.To == "" || q.To == p.players[1-s].Form)
	}
	var out []question
	for g.next(); g.phase != "end"; g.next() {
		qs := []question{g.cur}
		if g.pending != nil {
			qs = append(qs, *g.pending.dare)
		}
		for _, q := range qs {
			for _, p := range g.playing {
				if g.subj >= 0 && !suits(q, p, g.subj) || g.subj < 0 && !suits(q, p, 0) && !suits(q, p, 1) {
					t.Fatalf("round %d: who %q, to %q dealt with seat %d in the spotlight of %q and %q",
						g.round, q.Who, q.To, g.subj, p.players[0].Form, p.players[1].Form)
				}
			}
			out = append(out, q)
		}
	}
	return out
}

func TestGenderedCards(t *testing.T) {
	for _, mode := range []string{"wyzwania", "znasz", "wolisz"} {
		// him and her: the cards for a gender come, each to whom it suits
		g := dealt(t, mode, genderedCards(mode, 3), 8, "m", "f")
		if qs := played(t, g); !slices.ContainsFunc(qs, func(q question) bool { return q.Who != "" || q.To != "" }) {
			t.Errorf("%s: no card for a gender in %d", mode, len(qs))
		}
		// her and her: never one for him, not even in the deck
		g = dealt(t, mode, genderedCards(mode, 3), 8, "f", "f")
		for _, c := range g.deck {
			if c.q.Who == "m" || c.q.To == "m" || c.dare != nil && (c.dare.Who == "m" || c.dare.To == "m") {
				t.Fatalf("%s: a card for him dealt to two women", mode)
			}
		}
		played(t, g)
		// one with no form gets nothing that speaks of him or her; played checks it
		played(t, dealt(t, mode, genderedCards(mode, 3), 8, "f", ""))
	}

	// a card that suits nobody in this turn and has nothing to trade with: the round is skipped
	var his []question
	for i := range 8 {
		his = append(his, question{Tone: "lekko", Who: "m", Q: fmt.Sprint("Pytanie ", i, "?"), Options: []string{"Tak", "Nie"}})
	}
	// the turns stay even, so with nothing for her the deal ends after his first card
	if n := len(played(t, dealt(t, "znasz", his, 8, "m", "f"))); n != 1 {
		t.Errorf("only his turns can play cards for him: %d of 8", n)
	}

	// three couples in one spotlight: no cards for a gender at all
	for _, c := range dealt(t, "znasz", genderedCards("znasz", 3), 8, "m", "f", "f", "m", "f", "f").deck {
		if c.q.Who != "" || c.q.To != "" {
			t.Fatalf("several couples got who %q, to %q", c.q.Who, c.q.To)
		}
	}
}

// With the built-in packs her and him play Ostro in turns: as many rounds each, and none skipped
// for a card that suits neither.
func TestEvenTurns(t *testing.T) {
	for _, mode := range []string{"wyzwania", "znasz", "skala", "szacowanie", "blef", "rysowanie"} {
		for range 10 {
			g := New(t.TempDir())
			for i, f := range []string{"f", "m"} {
				id := fmt.Sprint("p", i)
				g.Subscribe(id)
				if err := g.JoinAs(id, "Gracz "+id, fmt.Sprintf("#0000%02x", i), f, g.key, 0); err != nil {
					t.Fatal(err)
				}
			}
			g.cfg["mode"], g.cfg["tone"], g.cfg["length"] = mode, "ostro", "dluga"
			if err := g.start(); err != nil {
				t.Fatal(err)
			}
			g.next() // past the stakes
			var turns [2]int
			n := 0
			for ; g.phase != "end"; g.next() {
				if n++; g.cur.Kind != "final" { // the finale is for both
					turns[g.subj]++
				}
			}
			if n != g.rounds || turns[0] != turns[1] {
				t.Fatalf("%s: %d of %d rounds played, %v each", mode, n, g.rounds, turns)
			}
		}
	}
	// four couples in turns need the most cards, and may not get all of them
	g, all := dealt(t, "wolisz", nil, 0, "", "", "", "", "", "", "", ""), loadQuestions(t.TempDir())
	for _, mode := range []string{"wyzwania", "blef", "rysowanie"} {
		for _, tone := range []string{"lekko", "romantycznie", "pikantnie", "rozkrecanie", "mieszany"} {
			if n := len(g.cards(mode, tone, all, roundsOf(mode, "dluga"))); n == 0 || n%8 != 0 {
				t.Errorf("%s, %s: %d rounds for 8 people", mode, tone, n)
			}
		}
	}
}

func TestOstroOneCouple(t *testing.T) {
	g := New(t.TempDir())
	offered := func() bool {
		var v struct{ Menu map[string][]opt }
		if err := json.Unmarshal(g.view("a"), &v); err != nil {
			t.Fatal(err)
		}
		return slices.Contains(v.Menu["tone"], opt{"ostro", "Ostro 18+"})
	}
	for i, id := range []string{"a", "b", "c", "d"} {
		g.Subscribe(id)
		if err := g.JoinAs(id, "Gracz "+id, fmt.Sprintf("#0000%02x", i), "", g.key, i/2); err != nil {
			t.Fatal(err)
		}
		if i == 1 {
			if err := g.Act("a", "config", "tone", "ostro"); err != nil || !offered() {
				t.Fatalf("one couple may pick Ostro: %v", err)
			}
		}
	}
	if offered() || g.cfg["tone"] != "pikantnie" || g.Act("a", "config", "tone", "ostro") == nil {
		t.Fatalf("with two couples Ostro is not offered and the evening is back on Pikantnie: %q", g.cfg["tone"])
	}
}

func TestRozkrecanie(t *testing.T) {
	var qs []question
	for _, tone := range []string{"ostro", "pikantnie", "lekko", "romantycznie"} {
		for i := range 20 {
			qs = append(qs, question{Tone: tone, A: fmt.Sprint(tone, i), B: "b", Guests: tone == "pikantnie"})
		}
	}
	order := func(g *Game) (out []string) {
		for _, c := range g.cards("wolisz", "rozkrecanie", map[string][]question{"wolisz": qs}, 8) {
			out = append(out, c.q.Tone)
		}
		return out
	}
	if got := order(dealt(t, "wolisz", nil, 0, "", "")); !slices.Equal(got, []string{"lekko", "lekko", "romantycznie", "romantycznie", "pikantnie", "pikantnie", "ostro", "ostro"}) {
		t.Fatalf("one couple: a quarter from each tone, mildest first: %v", got)
	}
	if got := order(dealt(t, "wolisz", nil, 0, "", "", "", "")); !slices.Equal(got, []string{"lekko", "lekko", "romantycznie", "romantycznie", "romantycznie", "pikantnie", "pikantnie", "pikantnie"}) {
		t.Fatalf("two couples: thirds, no Ostro: %v", got)
	}

	// the mix: the whole evening from mild to hot
	g := New(t.TempDir())
	g.Subscribe("a")
	g.Subscribe("b")
	g.join("a", "Natalia", "#ff00aa")
	g.join("b", "Jan", "#00ffaa")
	for _, kv := range [][2]string{{"mode", "mix"}, {"tone", "rozkrecanie"}, {"length", "dluga"}} {
		if err := g.Act("a", "config", kv[0], kv[1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := begin(g, "a"); err != nil {
		t.Fatal(err)
	}
	rank := map[string]int{"lekko": 0, "romantycznie": 1, "pikantnie": 2, "ostro": 3}
	count := map[string]int{}
	for i, c := range g.deck {
		if c.mode == "pojedynek" { // its cards are of any tone; it only has to come before the finale
			if i != len(g.deck)-2 {
				t.Fatalf("the duel is round %d of %d", i+1, len(g.deck))
			}
			break
		}
		if count[c.q.Tone]++; i > 0 && rank[c.q.Tone] < rank[g.deck[i-1].q.Tone] {
			t.Fatalf("round %d: %s after %s", i+1, c.q.Tone, g.deck[i-1].q.Tone)
		}
	}
	if count["lekko"] < 8 || count["romantycznie"] < 8 || count["pikantnie"] < 8 {
		t.Fatalf("every tone gets its share: %v", count)
	}
	// also when one mode has all the rounds
	count, g.cfg["length"] = map[string]int{}, "srednia"
	for _, m := range mixModes {
		g.store.setMix(map[string]int{m: map[bool]int{true: 10}[m == "wolisz"]})
	}
	for _, c := range g.mixed(loadQuestions(t.TempDir())) {
		count[c.q.Tone]++
	}
	if len(count) != 4 {
		t.Fatalf("ten rounds of one mode: %v", count)
	}
}

func TestFinal(t *testing.T) {
	pack := `{"mode": "wyzwania", "items": [{"tone": "ostro", "kind": "final", "q": "Wielki finał."}`
	for i := range 10 {
		pack += fmt.Sprintf(`, {"tone": "ostro", "kind": "prawda", "q": "Prawda %d?"}, {"tone": "ostro", "kind": "wyzwanie", "q": "Zadanie %d."}`, i, i)
	}
	pack += "]}"
	game := func(tone string, ids ...string) *Game {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, "questions"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "questions", "ostro.json"), []byte(pack), 0o644); err != nil {
			t.Fatal(err)
		}
		g := New(dir)
		for i, id := range ids {
			g.Subscribe(id)
			if err := g.JoinAs(id, "Gracz "+id, fmt.Sprintf("#0000%02x", i), "", g.key, i/2); err != nil {
				t.Fatal(err)
			}
		}
		g.Act("a", "config", "mode", "wyzwania")
		g.Act("a", "config", "tone", tone)
		if err := begin(g, "a"); err != nil {
			t.Fatal(err)
		}
		return g
	}
	finals := func(g *Game) (at []int) {
		for i, c := range g.deck {
			if c.q.Kind == "final" || c.dare != nil && c.dare.Kind == "final" {
				at = append(at, i)
			}
		}
		return at
	}
	for _, c := range []struct {
		tone  string
		ids   []string
		final bool
	}{{"ostro", []string{"a", "b"}, true}, {"rozkrecanie", []string{"a", "b"}, true}, {"pikantnie", []string{"a", "b"}, false},
		{"rozkrecanie", []string{"a", "b", "c", "d"}, false}} {
		g := game(c.tone, c.ids...)
		if at := finals(g); c.final != slices.Equal(at, []int{len(g.deck) - 1}) || !c.final && len(at) > 0 {
			t.Fatalf("%s with %d players: finale at %v of %d", c.tone, len(c.ids), at, len(g.deck))
		}
	}

	// the finale looks like a dare, with nothing to pick, and "Zrobione" of both ends the game
	g := game("ostro", "a", "b")
	for g.cur.Kind != "final" {
		g.next()
	}
	if v := g.viewQ(g.pair, 0); g.pending != nil || v.Kind != "dare" || !slices.Equal(v.Options, []string{"Finał"}) || g.subject() != -1 {
		t.Fatalf("the finale, for both, is shown as %+v to %d", v, g.subject())
	}
	if err := g.Act("a", "next", "", ""); err != nil || g.phase != "question" {
		t.Fatalf("one tap must not end the evening: %v, %s", err, g.phase)
	}
	if err := g.Act("b", "next", "", ""); err != nil || g.phase != "end" {
		t.Fatalf("Zrobione of both ends the game: %v, %s", err, g.phase)
	}
}

// Among friends nothing of Ostro is dealt, and of Pikantnie only cards that can be read aloud, in every tone and mode.
func TestCardsForFriends(t *testing.T) {
	for _, tone := range []string{"pikantnie", "rozkrecanie", "mieszany"} {
		for mode, ok := range multiModes {
			if !ok {
				continue
			}
			g := twoCouples(t, mode)
			all(g, "quit")
			if err := g.Act("a", "config", "tone", tone); err != nil {
				t.Fatal(err)
			}
			if err := g.Act("a", "start", "", ""); err != nil {
				t.Fatal(mode, tone, err)
			}
			for _, c := range g.deck {
				for _, q := range []*question{&c.q, c.dare} {
					if q != nil && (q.Tone == "ostro" || q.Tone == "pikantnie" && !q.Guests) {
						t.Fatalf("%s/%s: %q among friends", mode, tone, q.Q+q.A)
					}
				}
			}
			if g.mode == "pojedynek" { // its cards are drawn on the way
				for range 60 {
					g.duel.Idle = 0
					if g.duelOn(); g.duel.Kind != "refleks" && (g.cur.Tone == "ostro" || g.cur.Tone == "pikantnie" && !g.cur.Guests) {
						t.Fatalf("pojedynek/%s: %q among friends", tone, g.cur.Q+g.cur.A)
					}
				}
			}
			g.punish(g.pair, 0)
			if g.kara == "kara" && (g.cur.Tone == "ostro" || g.cur.Tone == "pikantnie" && !g.cur.Guests) {
				t.Fatalf("%s/%s: the penalty %q among friends", mode, tone, g.cur.Q)
			}
		}
	}
}
