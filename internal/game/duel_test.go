package game

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// until moves a race on to the task kind in the stage wanted, skipping the ones in between (the clocks stand still in tests).
func (g *Game) until(kind, stage string) *duel {
	for i := 0; i < 200 && (g.duel.Kind != kind || g.duel.Stage != stage); i++ {
		if g.duel.Idle = 0; g.duel.Stage == "pause" {
			g.duelNext()
		} else {
			g.duelOn()
		}
	}
	return g.duel
}

func TestDuelForTwo(t *testing.T) {
	g := started(t, "pojedynek")
	d := g.duel
	if g.phase != "question" || len(d.Points) != 2 || d.Kind != "quiz" || d.Stage != "start" || viewOf(g, "a").Q.Text != "" {
		t.Fatalf("a race of the two begins with the board of a quiz, its question still to come: %+v %+v", d, viewOf(g, "a").Q)
	}
	if g.Act("a", "answer", "", "0:100") == nil || g.Act("a", "next", "", "") == nil || g.Act("a", "skip", "", "") == nil {
		t.Fatal("nothing to answer, move on or skip yet")
	}

	// a quiz: 2 points for the fastest right answer, 1 for the other right one; the partner sees nothing before the result
	g.until("quiz", "play")
	if q := viewOf(g, "a").Q; q.Text == "" || len(q.Options) != 4 || g.cur.Options[d.seed] == "" {
		t.Fatalf("the question: %+v", q)
	}
	g.Act("a", "answer", "", fmt.Sprint(d.seed, ":2500"))
	if v := viewOf(g, "b").Duel; !v.Sides[0].Done || v.Sides[0].Taps != nil || v.Right != 0 || v.Tap != nil || d.Stage != "play" {
		t.Fatalf("the partner learns too much: %+v", v)
	}
	g.Act("b", "answer", "", fmt.Sprint(d.seed, ":1500"))
	if v := viewOf(g, "").Duel; d.Stage != "result" || !slices.Equal(d.Points, []int{1, 2}) || v.Right != d.seed+1 || v.Sides[1].Gain != 2 || !slices.Equal(v.Sides[1].Taps[0], []int{d.seed, 1500}) {
		t.Fatalf("both answered, so the result is there: %+v", v)
	}

	// two words: a point for every guess that hits the partner's pick
	g.until("szybko", "play")
	if g.Act("a", "answer", "", "0:2") == nil {
		t.Fatal("there are two words")
	}
	g.Act("a", "answer", "", "0:1")
	g.Act("a", "answer", "", "0:0") // changed their mind about the partner
	g.Act("b", "answer", "", "0:1")
	if !slices.Equal(d.gain, []int{1, 0}) {
		t.Fatalf("a took 0 and expected 0 of b, b took 0 and expected 1 of a: %v", d.gain)
	}

	// a small game: the faster one gets a point, a false start none
	g.until("refleks", "play")
	g.Act("a", "answer", "", "-1:0")
	g.Act("a", "answer", "", "0:10") // the first tap counts
	g.Act("b", "answer", "", "0:900")
	if !slices.Equal(d.gain, []int{0, 1}) {
		t.Fatalf("a was too early: %v", d.gain)
	}

	// three things aloud: each in turn, judged by the other one
	g.until("wymien", "play")
	if d.Side != 0 || g.Act("a", "answer", "", "1:0") == nil || viewOf(g, "a").Duel.Judge != 1 {
		t.Fatalf("a names them, b judges: %+v", d)
	}
	g.Act("b", "answer", "", "1:0")
	if d.Stage != "result" || !slices.Equal(d.gain, []int{1, 0}) {
		t.Fatalf("b is happy: %+v", d)
	}
	g.duelOn()
	if d.Kind != "wymien" || d.Side != 1 {
		t.Fatalf("then it is b's turn: %+v", d)
	}
}

// The race ends for the one who is over the line and ahead, once everyone had their three things.
func TestDuelFinish(t *testing.T) {
	g := started(t, "pojedynek")
	d := g.until("quiz", "result")
	d.Points = []int{duelGoal, duelGoal}
	if g.duelNext(); g.phase != "question" {
		t.Fatal("a draw over the line goes on")
	}
	g.until("wymien", "result")
	d.Points = []int{duelGoal, 3}
	if g.duelNext(); g.phase != "question" || d.Side != 1 {
		t.Fatal("b still has three things to name")
	}
	g.until("wymien", "result")
	d.Points = []int{duelGoal, 4}
	g.duelNext()
	if v := viewOf(g, "b"); g.phase != "reveal" || v.Duel.Stage != "over" || v.Duel.Side != 0 || g.points != [2]int{duelGoal, 4} {
		t.Fatalf("a won: %+v points %v", v.Duel, g.points)
	}
	all(g, "next")
	if v := viewOf(g, "a"); v.End != "wygrana" || !v.Sealed || len(g.endSteps()) != 2 {
		t.Fatalf("on to the envelope, and there is no agreement to talk about: %+v %v", v, g.endSteps())
	}
	if len(g.store.history) != 1 {
		t.Fatal("a race is a game like any other")
	}

	// in a mix the race is one of the categories: three points for winning it
	g = started(t, "mix")
	for g.mode != "pojedynek" {
		g.next()
	}
	g.until("quiz", "result")
	g.points, g.duel.Points = [2]int{5, 5}, []int{2, duelGoal}
	if g.duelNext(); g.points != [2]int{5, 8} {
		t.Fatalf("points in a mix: %v", g.points)
	}
	if g.deck = g.deck[len(g.deck)-1:]; slices.Contains(g.endSteps(), "zgodnosc") {
		t.Fatal("a mix of nothing but the race has no agreement to show")
	}
}

// Several couples race against each other, and the two of a couple play together.
func TestDuelOfCouples(t *testing.T) {
	g := twoCouples(t, "pojedynek") // a and b against c and d
	d := g.until("quiz", "play")
	if len(d.Points) != 2 || viewOf(g, "d").Duel.Mine != 1 || len(viewOf(g, "").Duel.Sides[0].Names) != 2 {
		t.Fatalf("sides: %+v", viewOf(g, "d").Duel)
	}
	g.Act("a", "answer", "", fmt.Sprint((d.seed+1)%4, ":900"))
	g.Act("b", "answer", "", fmt.Sprint(d.seed, ":1000")) // too late: a answered for the couple
	g.Act("d", "answer", "", fmt.Sprint(d.seed, ":3000"))
	if d.Stage != "result" || !slices.Equal(d.Points, []int{0, 2}) {
		t.Fatalf("one tap per couple: %+v", d)
	}
	g.until("szybko", "play")
	for _, id := range []string{"a", "b", "c", "d"} {
		g.Act(id, "answer", "", map[string]string{"d": "1:1"}[id]+map[bool]string{true: "0:0"}[id != "d"])
	}
	if !slices.Equal(d.gain, []int{2, 0}) {
		t.Fatalf("both of a couple guess: %v", d.gain)
	}
	d.Points = []int{3, duelGoal}
	if g.duelNext(); g.pairs[1].score != duelGoal || g.pairs[0].score != 3 {
		t.Fatalf("the ranking: %d and %d", g.pairs[0].score, g.pairs[1].score)
	}
}

// A race stops while somebody is away, or when nobody plays, and goes on by itself or after a tap.
func TestDuelPause(t *testing.T) {
	g := New(t.TempDir())
	g.Subscribe("a")
	b := g.Subscribe("b")
	g.join("a", "Natalia", "#ff00aa")
	g.join("b", "Jan", "#00ffaa")
	g.Act("a", "config", "mode", "pojedynek")
	begin(g, "a")
	d := g.until("quiz", "play")
	d.Points[0] = 7
	g.Unsubscribe(b)
	if g.until("quiz", "result"); viewOf(g, "a").Duel.Sides[1].Away != true {
		t.Fatal("the projector tells that b is away")
	}
	if g.duelOn(); d.Stage != "pause" {
		t.Fatalf("the next task waits for b: %s", d.Stage)
	}
	if g.Subscribe("b"); d.Stage != "start" {
		t.Fatalf("b is back: %s", d.Stage)
	}
	for range 3 * duelIdle {
		if d.Stage != "pause" {
			g.duelOn()
		}
		if d.Stage == "start" {
			g.duelOn()
		}
	}
	if d.Stage != "pause" || !viewOf(g, "").Duel.Idle {
		t.Fatalf("nobody is playing: %+v", d)
	}
	if err := g.Act("a", "next", "", ""); err != nil || d.Stage != "start" {
		t.Fatalf("a tap goes on: %v %s", err, d.Stage)
	}

	// a restart keeps the points; the task cut short gives way to a new one
	g.Flush()
	g2 := New(g.store.dir)
	if g2.phase != "question" || g2.duel.Stage != "pause" || !slices.Equal(g2.duel.Points, d.Points) {
		t.Fatalf("after a restart: %+v", g2.duel)
	}
	g2.Subscribe("a")
	if g2.Subscribe("b"); g2.duel.Stage != "start" {
		t.Fatalf("both are back: %+v", g2.duel)
	}
	g2.until("wymien", "play") // a is naming three things, and will start over
	g2.save()
	g2.Flush()
	g3 := New(g.store.dir)
	g3.Subscribe("a")
	if g3.Subscribe("b"); g3.duel.Kind != "wymien" || g3.duel.Side != 0 {
		t.Fatalf("a lost their turn to a restart: %+v", g3.duel)
	}
	g3.phase, g3.duel.Stage = "reveal", "result" // never saved like this, but a file can be edited
	g3.save()
	g3.Flush()
	if v := viewOf(New(g.store.dir), ""); v.Duel.Stage != "over" {
		t.Fatalf("a damaged race: %+v", v.Duel)
	}
}

// With every card banned the race goes on with the games that need none.
func TestDuelWithoutCards(t *testing.T) {
	g := started(t, "pojedynek")
	for mode, qs := range loadQuestions(g.store.dir) {
		for _, q := range qs {
			g.store.banned[q.id(mode)] = true
		}
	}
	for range 30 {
		g.duel.Idle = 0
		if g.duelOn(); g.duel.Stage == "play" && g.duel.Kind != "refleks" && !strings.Contains("quiz", g.duel.Kind) {
			t.Fatalf("a task with no card: %+v", g.duel)
		}
	}
	if g.duel.Kind != "refleks" {
		t.Fatalf("kind %s", g.duel.Kind)
	}
}
