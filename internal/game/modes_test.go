package game

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSkalaScoring(t *testing.T) {
	g := started(t, "skala")
	// round 1 is about seat 0, so seat 1 guesses; then they alternate
	for i, r := range []struct{ a, b, gain, pts0, pts1 int }{
		{50, 55, 3, 0, 3}, // off by 5
		{10, 25, 2, 2, 3}, // off by 15, seat 0 guessed
		{0, 30, 1, 2, 4},
		{100, 69, 0, 2, 4},
	} {
		if g.subject() != i%2 {
			t.Fatalf("round %d: subject %d", i+1, g.subject())
		}
		g.Act("a", "answer", "", strconv.Itoa(r.a))
		g.Act("b", "answer", "", strconv.Itoa(r.b))
		if g.gain != r.gain || g.points != [2]int{r.pts0, r.pts1} {
			t.Fatalf("round %d: gain=%d points=%v", i+1, g.gain, g.points)
		}
		all(g, "next")
	}
	if g.Act("a", "answer", "", "101") == nil || g.Act("a", "answer", "", "-1") == nil || g.Act("a", "answer", "", "x") == nil {
		t.Fatal("answers outside 0-100 must be rejected")
	}
	if g.matches != 2 {
		t.Fatalf("matches=%d, want 2 (rounds within 15)", g.matches)
	}

	// the stake stays secret from the partner until the end, then only the winner's is revealed
	if v := string(g.view("a")) + string(g.view("b")); strings.Contains(v, "masaż") || strings.Contains(v, "zmywanie") {
		t.Fatalf("mid-game view: %s", v)
	}
	g.phase, g.opened = "end", true
	if v := endView(g, ""); v.Winner != 1 || v.Stakes != [2]string{"", "zmywanie"} {
		t.Fatalf("end view: %+v", v)
	}
	g.points = [2]int{4, 4}
	if v := endView(g, ""); v.Winner != -1 || v.Stakes != [2]string{"masaż", "zmywanie"} {
		t.Fatalf("draw must reveal both: %+v", v)
	}
}

func TestZnaszAndKto(t *testing.T) {
	g := started(t, "znasz")
	if g.rounds%2 != 0 {
		t.Fatalf("subject modes need an even number of rounds, got %d", g.rounds)
	}
	last := strconv.Itoa(len(g.cur.Options) - 1)
	if g.Act("a", "answer", "", strconv.Itoa(len(g.cur.Options))) == nil {
		t.Fatal("option index out of range must be rejected")
	}
	g.Act("a", "answer", "", last)
	g.Act("b", "answer", "", last)
	if g.points != [2]int{0, 1} || g.matches != 1 {
		t.Fatalf("guesser (seat 1) must score: points=%v matches=%d", g.points, g.matches)
	}
	all(g, "next")
	g.Act("a", "answer", "", "0")
	g.Act("b", "answer", "", "1")
	if g.points != [2]int{0, 1} {
		t.Fatalf("a miss gives nothing: %v", g.points)
	}

	g = started(t, "kto")
	var v struct{ Q viewQ }
	json.Unmarshal(g.view(""), &v)
	if v.Q.Options[0] != "Natalia" || v.Q.Options[1] != "Jan" || g.subject() != -1 {
		t.Fatalf("kto: the choices are the players: %+v", v.Q)
	}
	g.Act("a", "answer", "", "1")
	g.Act("b", "answer", "", "1")
	if g.matches != 1 || g.points != [2]int{} {
		t.Fatalf("kto: matches=%d points=%v", g.matches, g.points)
	}
}

// Telepatia and the guesses in Rysowanie take another form of the same word, not a different word.
func TestSameWord(t *testing.T) {
	for _, c := range []struct {
		a, b string
		same bool
	}{
		{"Plaża", "plaza", true}, {"plaża", "plaży", true}, {"plaża", "plażę", true}, {" Morze! ", "morza", true},
		{"kot", "kota", true}, {"kawa", "kawy", true}, {"dom", "domu", true}, {"serce", "sercem", true},
		{"kwiat", "kwiatek", true}, {"miłość", "miłości", true}, {"rower", "rowery", true}, {"seks", "seksu", true},
		{"ab", "ab", true},
		{"kot", "kotlet", false}, {"kot", "kos", false}, {"las", "laska", false}, {"kino", "kinga", false},
		{"morze", "mors", false}, {"mama", "mamut", false}, {"lody", "lodówka", false}, {"auto", "autobus", false},
		{"kara", "karta", false}, {"sen", "seks", false}, {"lato", "latarnia", false}, {"ab", "abc", false},
		{"?", "!", false}, {"święta", "świece", false}, {"czekolada", "czekoladki", true},
		{"kura", "kurs", false}, {"lis", "list", false}, {"lis", "lisa", true},
		{"dom", "domek", false}, {"pies", "psa", false}, {"kwiatek", "kwiatki", false}, // missed, but better than a wrong match
	} {
		if got := sameWord(c.a, c.b); got != c.same {
			t.Errorf("sameWord(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

func TestTelepatia(t *testing.T) {
	g := started(t, "telepatia")
	if g.Act("a", "answer", "", "  ") == nil || g.Act("a", "answer", "", strings.Repeat("x", 31)) == nil {
		t.Fatal("empty and overlong words must be rejected")
	}
	g.Act("a", "answer", "", " Plaża")
	var v struct {
		MyText string
		Texts  *[2]string
	}
	json.Unmarshal(g.view("b"), &v)
	if v.MyText != "" || v.Texts != nil {
		t.Fatalf("partner's word leaked before the reveal: %+v", v)
	}
	g.Act("b", "answer", "", "plaza")
	if g.phase != "reveal" || !g.hit || g.matches != 1 {
		t.Fatalf("same word ignoring case and diacritics must match: phase=%s hit=%v", g.phase, g.hit)
	}
	all(g, "next")
	g.Act("a", "answer", "", "morze")
	g.Act("b", "answer", "", "góry")
	if g.hit || g.matches != 1 {
		t.Fatal("different words must not match")
	}
}

func TestWspolneTak(t *testing.T) {
	g := started(t, "tak")
	dir := g.store.dir
	first := g.cur.Q
	g.Act("a", "answer", "", "0") // yes
	// a said yes, b says no: the card just passes, and nobody's answer is ever in a view
	g.Act("b", "answer", "", "1")
	if g.phase != "question" || g.round != 2 || g.matches != 0 || len(g.store.yes) != 0 {
		t.Fatalf("a non-match must move on silently: phase=%s round=%d", g.phase, g.round)
	}
	if strings.Contains(string(g.view("b")), `"answers"`) || strings.Contains(string(g.view("")), `"answers"`) {
		t.Fatal("answers must never be sent in this mode")
	}
	second := g.cur.Q
	g.Act("a", "answer", "", "0")
	g.Act("b", "answer", "", "0")
	if g.matches != 1 || len(g.found) != 1 || g.found[0] != second || second == first {
		t.Fatalf("mutual yes must be collected: %v", g.found)
	}
	if got := disk(g).yes; len(got) != 1 || got[0].Text != second || got[0].Done {
		t.Fatalf("mutual yes must be saved for later evenings: %v", got)
	}

	// the saved list is only sent while a phone asked to show it
	all(g, "quit")
	if strings.Contains(string(g.view("")), second) {
		t.Fatal("list must stay hidden until asked for")
	}
	g.Act("b", "list", "", "")
	if !strings.Contains(string(g.view("")), second) {
		t.Fatal("list must be shown on request")
	}

	// ticking off and removing, and both survive a restart
	if g.Act("a", "yesdone", "", "nie ma takiego") == nil || g.Act("a", "yesdone", "", second) != nil {
		t.Fatal("only ideas on the list can be ticked off")
	}
	if got := disk(g).yes; len(got) != 1 || !got[0].Done {
		t.Fatalf("done must be saved: %+v", got)
	}
	if g.Act("b", "yesdel", "", second) != nil || len(disk(g).yes) != 0 {
		t.Fatal("removing must be saved")
	}
	// the list written by older versions was a plain array of texts
	os.WriteFile(filepath.Join(dir, "yes.json"), []byte(`["Stary wpis",{"text":"Nowy wpis","done":true}]`), 0o644)
	if got := openStore(dir).yes; len(got) != 2 || got[0] != (yesItem{"Stary wpis", false}) || got[1] != (yesItem{"Nowy wpis", true}) {
		t.Fatalf("old and new formats must both load: %+v", got)
	}
}

func TestRozmowy(t *testing.T) {
	g := started(t, "rozmowy")
	if g.rounds != 3 || g.Act("a", "answer", "", "0") == nil {
		t.Fatalf("a short talk is 3 cards with nothing to answer, got %d", g.rounds)
	}
	for want := 1; want <= 3; want++ {
		if g.phase != "question" || g.cur.Level != want {
			t.Fatalf("card %d: phase=%s level=%d", want, g.phase, g.cur.Level)
		}
		all(g, "next")
	}
	if g.phase != "end" || len(g.store.asked) != 3 {
		t.Fatalf("phase=%s asked=%d", g.phase, len(g.store.asked))
	}
	if strings.Contains(string(g.view("")), "masaż") {
		t.Fatal("a conversation reveals no rewards")
	}
	g = started(t, "wolisz")
	g.phase = "end"
	if strings.Contains(string(g.view("")), "masaż") {
		t.Fatal("a game without points has no winner to reward")
	}
}

func TestWyzwania(t *testing.T) {
	g := started(t, "wyzwania")
	if g.rounds != 6 || g.subject() != 0 {
		t.Fatalf("rounds=%d subject=%d", g.rounds, g.subject())
	}
	var q struct{ Q viewQ }
	json.Unmarshal(g.view(""), &q)
	if q.Q.Kind != "pick" || g.Act("b", "answer", "", "0") == nil {
		t.Fatalf("first the one in the spotlight picks truth or dare: %+v", q.Q)
	}
	g.Act("a", "answer", "", "1")
	if g.cur.Kind != "wyzwanie" || g.pending != nil {
		t.Fatalf("picked a dare, got %q", g.cur.Kind)
	}
	if g.Act("a", "answer", "", "0") == nil {
		t.Fatal("the one in the spotlight must not judge themselves")
	}
	g.Act("b", "answer", "", "0") // done
	if g.points != [2]int{1, 0} || g.round != 2 || g.subject() != 1 || g.phase != "question" {
		t.Fatalf("points=%v round=%d subject=%d", g.points, g.round, g.subject())
	}
	g.Act("b", "answer", "", "0") // b picks a truth
	if g.cur.Kind != "prawda" {
		t.Fatalf("picked a truth, got %q", g.cur.Kind)
	}
	g.Act("a", "answer", "", "1") // passed: a penalty before the next round
	if g.points != [2]int{1, 0} || g.round != 2 || g.kara == "" {
		t.Fatalf("passing scores nothing and brings a penalty: %v %q", g.points, g.kara)
	}
	want := 2
	if g.kara == "kara" { // a penalty card is used up too
		want = 3
	}
	g.next()
	if len(g.store.asked) != want {
		t.Fatalf("only the picked cards are used up, got %d", len(g.store.asked))
	}
	g.Act("b", "skip", "", "") // skipped before picking: nothing was shown
	if g.kara == "kara" {
		want++
	}
	if len(g.store.asked) != want || g.round != 3 || g.kara == "" {
		t.Fatalf("skip while picking: asked=%d round=%d", len(g.store.asked), g.round)
	}
}

// dares starts "wyzwania" on Ostro for a woman (a) and a man (b) with only the cards in items.
func dares(t *testing.T, items string) *Game {
	t.Helper()
	// only the cards of the test are dealt, whatever the built-in packs hold
	saved := builtin
	builtin = func() map[string][]question { return nil }
	t.Cleanup(func() { builtin = saved })
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "questions"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "questions", "ostro.json"), []byte(`{"mode": "wyzwania", "items": [`+items+`]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	g := New(dir)
	for i, id := range []string{"a", "b"} {
		g.Subscribe(id)
		if err := g.JoinAs(id, "Gracz "+id, fmt.Sprintf("#0000%02x", i), []string{"f", "m"}[i], g.key, 0); err != nil {
			t.Fatal(err)
		}
	}
	g.Act("a", "config", "mode", "wyzwania")
	g.Act("a", "config", "tone", "ostro")
	if err := begin(g, "a"); err != nil {
		t.Fatal(err)
	}
	return g
}

// cardsOf writes n truths and n dares (with extra fields) of Ostro, and more.
func cardsOf(n int, dare string, more ...string) string {
	var items []string
	for i := range n {
		items = append(items, fmt.Sprintf(`{"tone": "ostro", "kind": "prawda", "q": "Prawda %d?"}`, i),
			fmt.Sprintf(`{"tone": "ostro", "kind": "wyzwanie", "q": "Zadanie %d."%s}`, i, dare))
	}
	return strings.Join(append(items, more...), ", ")
}

type dareView struct {
	Q       viewQ
	Timer   string
	Left    int64
	Secret  bool
	NoPass  bool
	Told    string
	Coupons [2]int
	Gear    []string

	Closing          int64
	MyAnswer, Picked *int
	Answers          *[2]int

	Scored, Sealed, MaySkip bool
	Subject, Rounds         int
	MyStake, End            string
	Ideas                   []string
	Stakes                  *[2]string
	Mix                     map[string]int
	MixMins                 int
	Prizes                  []prize
	Duel                    *viewDuel
}

func viewOf(g *Game, id string) (v dareView) {
	json.Unmarshal(g.view(id), &v)
	return v
}

func TestTimedDare(t *testing.T) {
	g := dares(t, cardsOf(1, `, "secs": 10`))
	g.Act("a", "answer", "", "1")
	if v := viewOf(g, "b"); v.Timer != "ready" || v.Left != 0 {
		t.Fatalf("the clock waits for Start: %+v", v)
	}
	if err := g.Act("b", "timer", "", ""); err != nil {
		t.Fatal(err)
	}
	if v := viewOf(g, ""); v.Timer != "on" || v.Left <= 9000 || v.Left > 10000 || g.Act("a", "timer", "", "") == nil {
		t.Fatalf("Start runs the clock once: %+v", v)
	}
	g.deadline = time.Now().Add(-time.Second) // the time is up
	if v := viewOf(g, "a"); v.Timer != "done" {
		t.Fatalf("then the partner judges: %+v", v)
	}
	if err := g.Act("b", "answer", "", "0"); err != nil || g.phase != "end" {
		t.Fatalf("judged as usual: %v %s", err, g.phase)
	}
	if g := dares(t, cardsOf(1, "")); g.Act("b", "timer", "", "") == nil || viewOf(g, "a").Timer != "" {
		t.Fatal("a truth or dare without secs has no clock")
	}
}

func TestSecretDare(t *testing.T) {
	g := dares(t, cardsOf(1, `, "secret": true`))
	g.Act("a", "answer", "", "1")
	for _, id := range []string{"b", ""} {
		if v := viewOf(g, id); v.Q.Text != "Sekretne wyzwanie" || strings.Contains(string(g.view(id)), "Zadanie 0") {
			t.Fatalf("%q sees %+v", id, v.Q)
		}
	}
	if v := viewOf(g, "a"); v.Q.Text != "Zadanie 0." || !v.Secret {
		t.Fatalf("the one doing it reads it: %+v", v)
	}
	g.Act("b", "answer", "", "0")
	if v := viewOf(g, ""); v.Told != "Zadanie 0." {
		t.Fatalf("once judged the projector reveals it: %+v", v)
	}
}

func TestGear(t *testing.T) {
	g := dares(t, cardsOf(2, "", `{"tone": "ostro", "kind": "wyzwanie", "q": "Skuj.", "need": ["wiazanie"]}`))
	dealt := func() bool {
		return slices.ContainsFunc(g.deck, func(c card) bool { return c.dare != nil && len(c.dare.Need) > 0 })
	}
	if dealt() {
		t.Fatal("a card that needs gear the couple has not ticked is left out")
	}
	all(g, "quit")
	if g.Act("a", "config", "gear", "lina") == nil || g.Act("b", "config", "gear", "wiazanie") != nil {
		t.Fatal("only the gear of the menu can be ticked")
	}
	if v := viewOf(g, "a"); !slices.Equal(v.Gear, []string{"wiazanie"}) || !slices.Contains(disk(g).meta.Gear, "wiazanie") {
		t.Fatalf("the gear is kept for the next evening: %+v", v)
	}
	for range 20 { // with three dares for two rounds the card with gear comes up soon
		if g.Act("a", "start", "", ""); dealt() {
			return
		}
		all(g, "quit")
	}
	t.Fatal("with the gear ticked the card is dealt")
}

// The gear is the household's: with guests nobody sees or ticks it, and no card that needs any is dealt.
func TestGearWithGuests(t *testing.T) {
	g := New(t.TempDir())
	g.store.meta.Gear = []string{"opaska"}
	for i, id := range []string{"a", "b", "c", "d"} {
		g.Subscribe(id)
		if err := g.JoinAs(id, "Gracz "+id, fmt.Sprintf("#0000%02x", i), "", g.key, i/2); err != nil {
			t.Fatal(err)
		}
	}
	if g.Act("c", "config", "gear", "wiazanie") == nil || g.Act("a", "config", "gear", "wiazanie") == nil {
		t.Fatal("with guests the gear cannot be ticked")
	}
	if len(viewOf(g, "a").Gear) > 0 || len(viewOf(g, "c").Gear) > 0 || g.hasGear(question{Need: []string{"opaska"}}) {
		t.Fatalf("the gear is shown or used with guests: %v", g.store.meta.Gear)
	}
}

func TestPenalties(t *testing.T) {
	seen := map[string]bool{}
	for try := 0; len(seen) < 4; try++ {
		if try > 300 {
			t.Fatalf("every penalty must come up, seen %v", seen)
		}
		g := dares(t, cardsOf(3, "", `{"tone": "ostro", "kind": "kara", "q": "Dziesięć klapsów od partnera."}`))
		g.Act("a", "answer", "", "0") // a truth
		g.Act("b", "answer", "", "1") // passed
		seen[g.kara] = true
		if g.round != 1 || g.points != [2]int{} {
			t.Fatalf("a penalty is part of the round and scores nothing: round %d, points %v", g.round, g.points)
		}
		switch g.kara {
		case "kara":
			if v := viewOf(g, ""); v.Q.Kind != "dare" || v.Q.Text != "Dziesięć klapsów od partnera." || !slices.Equal(v.Q.Options, []string{"Kara"}) {
				t.Fatalf("a penalty card is shown like a dare: %+v", v.Q)
			}
		case "wybor":
			if v, own := viewOf(g, "b"), viewOf(g, "a"); v.Q.Kind != "choose" || len(v.Q.Options) != 2 || len(own.Q.Options) != 0 || g.Act("a", "answer", "", "0") == nil {
				t.Fatalf("only the partner reads and picks the two dares: %+v / %+v", v.Q, own.Q)
			}
			picked := g.choices[1]
			if g.Act("b", "answer", "", "1"); g.cur.Q != picked.Q || g.kara != "" || g.round != 1 {
				t.Fatalf("the picked dare goes to the one who passed: %+v", g.cur)
			}
			if g.Act("b", "answer", "", "1"); g.kara != "" || g.round != 2 {
				t.Fatalf("passing on the picked dare brings no other penalty: %q, round %d", g.kara, g.round)
			}
			continue
		case "kupon":
			if g.coupons != [2]int{0, 1} {
				t.Fatalf("the partner gets the coupon: %v", g.coupons)
			}
		case "pas":
			if g.nopass != [2]bool{true, false} {
				t.Fatalf("the next one of the one who passed: %v", g.nopass)
			}
		}
		if g.Act("b", "answer", "", "0") == nil || g.Act("a", "answer", "", "0") == nil {
			t.Fatal("a penalty is not judged")
		}
		if g.Act("b", "next", "", ""); g.round != 1 {
			t.Fatal("one tap of Dalej let the other one off the penalty")
		}
		if g.Act("a", "next", "", ""); g.round != 2 || g.kara != "" {
			t.Fatalf("Dalej of both ends the penalty: round %d, %q", g.round, g.kara)
		}
		if seen["kupon"] && g.coupons[1] > 0 {
			for g.phase != "end" {
				g.next()
			}
			if viewOf(g, "a").Coupons != [2]int{0, 1} {
				t.Fatal("the end screen counts the coupons")
			}
		}
	}
	// with no penalty cards and no two dares to pick from, only a coupon or no pass
	for range 20 {
		g := dares(t, cardsOf(1, ""))
		g.Act("a", "answer", "", "1")
		if g.Act("b", "answer", "", "1"); g.kara != "kupon" && g.kara != "pas" {
			t.Fatalf("drew %q", g.kara)
		}
	}
	// a dare passed on after Start: the one the partner picks waits for its own Start
	for try := 0; ; try++ {
		g := dares(t, cardsOf(3, `, "secs": 10`))
		g.Act("a", "answer", "", "1")
		g.Act("b", "timer", "", "")
		if g.Act("b", "answer", "", "1"); g.kara != "wybor" {
			if try > 300 {
				t.Fatal("the partner never got to pick")
			}
			continue
		}
		if g.Act("b", "answer", "", "0"); viewOf(g, "a").Timer != "ready" {
			t.Fatalf("the picked dare took the old clock: %+v", viewOf(g, "a"))
		}
		break
	}
}

func TestNoPassOnce(t *testing.T) {
	g := dares(t, cardsOf(4, ""))
	g.nopass[1] = true // b passed earlier and drew "pas"
	g.Act("a", "answer", "", "0")
	g.Act("b", "answer", "", "0")
	if g.round != 2 || g.subj != 1 || !g.noPass || !viewOf(g, "a").NoPass {
		t.Fatalf("round %d for %d: no pass %v", g.round, g.subj, g.noPass)
	}
	g.Act("b", "answer", "", "0")
	if g.Act("a", "answer", "", "1") == nil || all(g, "skip") == nil || viewOf(g, "a").MaySkip {
		t.Fatal("no Nie zaliczone and no skip")
	}
	g.Act("a", "answer", "", "0")
	g.Act("a", "answer", "", "0")
	g.Act("b", "answer", "", "0")
	if g.round != 4 || g.subj != 1 || g.noPass {
		t.Fatalf("only once: round %d for %d, no pass %v", g.round, g.subj, g.noPass)
	}
}

func TestBlef(t *testing.T) {
	g := started(t, "blef")
	g.cur = question{Tone: "lekko", Q: "Twoja ulubiona zupa?"}
	three := "Pomidorowa\n Rosół \nŻurek"
	if g.Act("b", "answer", "", three) == nil || g.Act("a", "answer", "", "tylko\ndwie") == nil ||
		g.Act("a", "answer", "", "zupa\nZupa!\nrosół") != errSame || g.Act("b", "answer", "", "0") == nil {
		t.Fatal("only the bluffer writes: exactly three different answers; no guessing before that")
	}
	if err := g.Act("a", "answer", "", three); err != nil {
		t.Fatal(err)
	}
	if g.Act("a", "answer", "", "2") == nil {
		t.Fatal("the bluffer must not move the truth once the partner reads the answers")
	}
	truth := slices.Index(g.stmts, "Pomidorowa") // the one written first, now in any place
	v := viewOf(g, "b")
	if v.Q.Kind != "choice" || !slices.Equal(v.Q.Options, g.stmts) || truth < 0 || v.MyAnswer != nil || v.Answers != nil {
		t.Fatalf("guesser must see the answers but not which is true: %+v", v)
	}
	g.Act("b", "answer", "", strconv.Itoa(truth))
	if g.phase != "reveal" || !g.hit || g.points != [2]int{0, 1} {
		t.Fatalf("finding the truth scores for the guesser: %v", g.points)
	}
	all(g, "next")
	g.cur = question{Tone: "lekko", Kind: "zdanie", Q: "Jako dziecko bałem/am się…"} // now b bluffs, with a sentence to finish
	if g.Act("b", "answer", "2", "klaunów") == nil || g.Act("b", "answer", "0", "a\nb") == nil || g.Act("b", "answer", "1", "klaunów") != nil {
		t.Fatal("one ending, and whether it is true")
	}
	if v = viewOf(g, "a"); !strings.HasSuffix(v.Q.Text, " klaunów") || !slices.Equal(v.Q.Options, []string{"Prawda", "Ściema"}) || g.Act("a", "answer", "", "2") == nil {
		t.Fatalf("the partner reads the whole sentence: %+v", v.Q)
	}
	g.Act("a", "answer", "", "0")
	if g.hit || g.points != [2]int{0, 2} {
		t.Fatalf("a successful bluff scores for the bluffer: %v", g.points)
	}
}

func TestRysowanie(t *testing.T) {
	drawTime = 60 * time.Second
	g := started(t, "rysowanie")
	word := g.cur.Q
	if strings.Contains(string(g.view("b")), word) || strings.Contains(string(g.view("")), word) || !strings.Contains(string(g.view("a")), word) {
		t.Fatal("only the one drawing sees the word")
	}
	if g.Act("b", "draw", "new", "1,2") == nil || g.Act("a", "draw", "new", "1,2,3") == nil || g.Act("a", "draw", "new", "1,1001") == nil || g.Act("a", "answer", "", word) == nil {
		t.Fatal("only the drawer draws, in pairs within 0-1000; the drawer cannot guess")
	}
	g.Act("a", "draw", "new", "10,20,30,40")
	g.Act("a", "draw", "", "50,60")
	g.Act("a", "draw", "new", "0,0")
	if len(g.strokes) != 2 || len(g.strokes[0]) != 6 {
		t.Fatalf("strokes: %v", g.strokes)
	}
	if !strings.Contains(string(g.view("")), `"strokes":[[10,20,30,40,50,60],[0,0]]`) || strings.Contains(string(g.view("b")), "strokes") {
		t.Fatal("the drawing goes to the projector only")
	}
	g.Act("a", "clear", "", "")
	if len(g.strokes) != 0 {
		t.Fatal("clear must wipe the drawing")
	}
	for _, k := range []string{"b1|new", "b1|new", "b2|new", "b2|new"} { // the phone lost the answers and sends each batch again
		g.Act("a", "draw", k, "1,1")
	}
	g.Act("a", "undo", "b3|", "")
	g.Act("a", "undo", "b3|", "")
	if fmt.Sprint(g.strokes) != "[[1 1]]" {
		t.Fatalf("a batch sent again is taken once: %v", g.strokes)
	}
	g.Act("a", "clear", "", "")
	g.Act("b", "answer", "", "na pewno nie to")
	if g.phase != "question" || len(g.guesses) != 1 {
		t.Fatal("a wrong guess keeps the round going")
	}
	g.Act("a", "draw", "new:3", "1,1")
	g.Act("a", "draw", "new:5", "2,2,3,3")
	g.Act("a", "undo", "", "")
	if len(g.strokes) != 1 || g.ink != 2 || g.Act("b", "undo", "", "") == nil {
		t.Fatalf("undo removes the drawer's last stroke: %v ink=%d", g.strokes, g.ink)
	}
	if !slices.Equal(g.colors, []int{3}) || !strings.Contains(string(g.view("")), `"colors":[3]`) || g.Act("a", "draw", "new:17", "1,1") == nil {
		t.Fatalf("each stroke keeps its color, and only the palette's: %v", g.colors)
	}
	if g.ink = maxInk; g.Act("a", "draw", "", "1,1") != errInk {
		t.Fatal("a drawing over the limit must say it is too big")
	}
	g.ink = 2
	g.cur.Alt = []string{"Synonim"}
	g.Act("b", "answer", "", "synonim")
	if g.phase != "reveal" || !g.hit || g.points != [2]int{1, 2} {
		t.Fatalf("an alternative word counts as a right guess: phase=%s points=%v", g.phase, g.points)
	}
	all(g, "next") // round 2: b draws, a gives up
	if g.Act("b", "giveup", "", "") == nil || g.Act("a", "giveup", "", "") != nil || g.phase != "reveal" || g.hit {
		t.Fatalf("only the guesser can give up, which reveals the word: phase=%s", g.phase)
	}
	all(g, "next") // round 3: a draws again
	word = g.cur.Q
	g.Act("b", "answer", "", " "+strings.ToUpper(word))
	if g.phase != "reveal" || !g.hit || g.points != [2]int{2, 4} {
		t.Fatalf("a right guess ends the round: phase=%s points=%v", g.phase, g.points)
	}

	// the clock: an unguessed drawing ends by itself, and an old timer never touches a later round
	drawTime = 30 * time.Millisecond
	all(g, "next")
	time.Sleep(120 * time.Millisecond)
	g.mu.Lock()
	phase, hit, points := g.phase, g.hit, g.points
	g.mu.Unlock()
	if phase != "reveal" || hit || points != [2]int{2, 4} {
		t.Fatalf("time out must reveal without points: phase=%s hit=%v points=%v", phase, hit, points)
	}
	g = started(t, "rysowanie")
	g.Act("a", "skip", "", "")
	time.Sleep(120 * time.Millisecond)
	g.mu.Lock()
	phase, kara := g.phase, g.kara
	g.mu.Unlock()
	if phase != "question" || kara == "" {
		t.Fatalf("the clock of a skipped drawing ended the penalty: phase=%s penalty=%q", phase, kara)
	}
	drawTime = 60 * time.Second
}

// The projector gets only what the drawing gained since its last update; a new stream, an update it
// missed and an undo bring the whole drawing again.
func TestDrawingGoesOutInParts(t *testing.T) {
	drawTime = 60 * time.Second
	g := started(t, "rysowanie")
	screen := g.Subscribe("")
	got := func() string {
		var v struct {
			Strokes  [][]int
			Colors   []int
			From, At int
		}
		json.Unmarshal(<-screen, &v)
		return fmt.Sprint(v.Strokes, v.Colors, v.From, v.At)
	}
	got()
	for _, c := range []struct{ key, value, want string }{
		{"new", "1,2,3,4", "[[1 2 3 4]] [0] 0 0"},
		{"", "5,6", "[[5 6]] [0] 0 4"},
		{"new:2", "7,8", "[[] [7 8]] [0 2] 0 6"},
		{"", "9,10", "[[9 10]] [2] 1 2"},
	} {
		if g.Act("a", "draw", c.key, c.value); got() != c.want {
			t.Fatalf("after %s: want %s", c.value, c.want)
		}
	}
	g.Act("a", "draw", "", "11,12") // the projector does not read this one…
	g.Act("a", "draw", "", "13,14") // …so it gets everything again
	if v := got(); v != "[[1 2 3 4 5 6] [7 8 9 10 11 12 13 14]] [0 2] 0 0" {
		t.Fatalf("after a missed update: %s", v)
	}
	if g.Act("a", "undo", "", ""); got() != "[[1 2 3 4 5 6]] [0] 0 0" {
		t.Fatal("after an undo the projector repaints it all")
	}
	if g.Act("a", "draw", "", "15,16"); got() != "[[15 16]] [0] 0 6" {
		t.Fatal("and goes on in parts")
	}
	if second := g.Subscribe(""); !strings.Contains(string(<-second), `"strokes":[[1,2,3,4,5,6,15,16]],"colors":[0]`) {
		t.Fatal("a projector opened now gets the whole drawing")
	}
	if v := got(); v != "[[]] [0] 0 8" {
		t.Fatalf("the one open all along gets nothing new: %s", v)
	}
	// the one drawing gets it back once, when the page opens again; the one guessing never
	if again := g.Subscribe("a"); !strings.Contains(string(<-again), `"strokes":[[1,2,3,4,5,6,15,16]]`) || strings.Contains(string(g.view("b")), `"strokes"`) {
		t.Fatal("a reloaded drawing phone gets its drawing back, and only that phone")
	} else if g.Act("a", "draw", "", "17,18"); strings.Contains(string(<-again), `"strokes"`) {
		t.Fatal("only once: its own lines are already on its pad")
	}
}

func TestSkipAndRules(t *testing.T) {
	g := started(t, "znasz")
	rule := func(id string) string {
		var v struct{ Rule string }
		json.Unmarshal(g.view(id), &v)
		return v.Rule
	}
	if rule("") != "" {
		t.Fatal("the rules are read in the menu, not again in the first round")
	}
	first := g.cur
	g.Act("a", "answer", "", "0")
	if err := g.Act("b", "skip", "", ""); err != nil {
		t.Fatal(err)
	}
	// the penalty is for b, who skipped, in the tone of the evening, and it is not skipped
	if v := viewOf(g, ""); v.Q.Kind != "dare" || v.Q.Options[0] != "Kara" || v.Subject != 1 || g.cur.Tone != "lekko" || g.Act("b", "skip", "", "") == nil {
		t.Fatalf("a penalty for whoever skipped: %+v for %d", v.Q, v.Subject)
	}
	all(g, "next")
	if g.round != 2 || g.mode != "znasz" || g.subj != 1 || g.phase != "question" || g.points != [2]int{} || g.matches != 0 || g.store.asked[first.id("znasz")] == 0 {
		t.Fatalf("then it moves on without points, and the question is used up: round=%d phase=%s points=%v", g.round, g.phase, g.points)
	}
	for g.phase == "question" {
		g.Act("a", "skip", "", "")
		all(g, "next")
	}
	if g.phase != "end" || g.Act("a", "skip", "", "") == nil {
		t.Fatalf("skipping the last round ends the game: %s", g.phase)
	}

	for _, m := range menu["mode"] {
		if rules[m.ID] == "" {
			t.Errorf("no rules text for %s", m.ID)
		}
	}

	g = started(t, "mix")
	for g.phase == "question" {
		if rule("") != "" {
			t.Fatal("the rules are read in the menu, never again in a round (a mix included)")
		}
		g.next()
	}
	all(g, "quit")
	if rule("") != rules["mix"] {
		t.Fatal("the menu explains the selected game")
	}
}

// "Nigdy przenigdy" is "Co wolisz" with fixed answers; "Szacowanie" is "Skala" on each question's own range.
func TestNigdyAndSzacowanie(t *testing.T) {
	g := started(t, "nigdy")
	if q := g.viewQ(g.pair, 0); q.Kind != "choice" || !slices.Equal(q.Options, nigdyOptions) {
		t.Fatalf("nigdy: %+v", q)
	}
	g.Act("a", "answer", "", "1")
	g.Act("b", "answer", "", "1")
	if g.phase != "reveal" || !g.hit || g.points != [2]int{} {
		t.Fatalf("nigdy: the same answer is a match, without points: hit=%v points=%v", g.hit, g.points)
	}

	g = started(t, "szacowanie")
	g.cur.Max = 20
	if q := g.viewQ(g.pair, 0); q.Kind != "scale" || q.Max != 20 || g.Act("a", "answer", "", "21") == nil {
		t.Fatalf("szacowanie: the scale ends at the question's max: %+v", q)
	}
	g.Act("a", "answer", "", "10")
	g.Act("b", "answer", "", "13") // 3 off out of 20 is 15%: two points, still a match
	if g.gain != 2 || !g.hit || g.points != [2]int{0, 2} {
		t.Fatalf("szacowanie: gain=%d hit=%v points=%v", g.gain, g.hit, g.points)
	}
}
