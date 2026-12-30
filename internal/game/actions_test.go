package game

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// A second tap carrying the step of a screen that is already gone does nothing.
func TestLateTapIsDropped(t *testing.T) {
	twice := func(g *Game, id, act, value string) {
		t.Helper()
		step := g.step()
		for range 2 {
			if err := g.ActAt(step, id, act, "", value); err != nil {
				t.Fatal(err)
			}
		}
	}
	g := started(t, "tak")
	g.Act("a", "answer", "", "1")
	twice(g, "b", "answer", "0")
	if g.round != 2 || g.answers[1] != -1 {
		t.Fatalf("tak: the second yes landed on the next card: round=%d answers=%v", g.round, g.answers)
	}
	g = started(t, "wyzwania")
	g.Act("a", "answer", "", "0")
	twice(g, "b", "answer", "0")
	if g.round != 2 || g.pending == nil {
		t.Fatalf("wyzwania: the judge's second tap picked truth for them: round=%d", g.round)
	}
	g = started(t, "rozmowy")
	twice(g, "a", "next", "")
	if g.round != 1 {
		t.Fatal("rozmowy: one tap of Dalej took the card away from the other one, who may still be reading it")
	}
	twice(g, "b", "next", "")
	if g.round != 2 {
		t.Fatalf("rozmowy: a card was skipped: round=%d", g.round)
	}
	g = started(t, "wolisz")
	g.Act("a", "answer", "", "0")
	g.Act("b", "answer", "", "0")
	step := g.step()
	g.ActAt(step, "a", "next", "", "")
	if err := g.ActAt(step, "b", "next", "", ""); err != nil || g.round != 2 || g.phase != "question" {
		t.Fatalf("both tapping next: err=%v round=%d phase=%s", err, g.round, g.phase)
	}
	twice(g, "a", "skip", "") // proposed twice: still waiting for b
	if g.round != 2 || g.vote == nil {
		t.Fatalf("a skip needs everyone's yes: round=%d", g.round)
	}
	twice(g, "b", "skip", "")
	if g.round != 3 {
		t.Fatalf("skip twice skipped two rounds: round=%d", g.round)
	}
	g.Act("a", "skip", "", "") // proposed, but b answers instead: the reveal ends the proposal
	g.Act("a", "answer", "", "0")
	g.Act("b", "answer", "", "0")
	if g.phase != "reveal" || g.vote != nil {
		t.Fatalf("a skip proposal must not outlive its question: phase=%s vote=%v", g.phase, g.vote)
	}
	g = started(t, "blef")
	step = g.step()
	for range 2 { // the second "Gotowe" must not become a guess at the statements
		if err := g.ActAt(step, "a", "answer", "1", "Raz\nDwa\nTrzy"); err != nil {
			t.Fatalf("blef: a double tap on Gotowe shows an error: %v", err)
		}
	}
}

// Everyone answered: the round ends after the 3-2-1, and until then a slip of the finger can be put right.
func TestAnswersMayChange(t *testing.T) {
	defer func() { closeDelay = 0 }()
	closeDelay = 3 * time.Second
	synctest.Test(t, func(t *testing.T) {
		g := started(t, "wolisz")
		// Healthy takes the mutex, as the timer does: it puts what the test reads without it in order with the timer
		wait := func(d time.Duration) { _ = g.Healthy(); time.Sleep(d); synctest.Wait(); _ = g.Healthy() }
		step := g.step()
		g.Act("a", "answer", "", "0")
		g.Act("b", "answer", "", "1")
		if v := viewOf(g, "b"); g.phase != "question" || v.Closing != 3000 || v.Answers != nil {
			t.Fatalf("both answered: phase=%s closing=%d answers=%v", g.phase, v.Closing, v.Answers)
		}
		wait(2 * time.Second)
		g.ActAt(step, "b", "answer", "", "1") // the same answer once more changes nothing
		if v := viewOf(g, "b"); v.Closing != 1000 {
			t.Fatalf("a double tap must not hold the result up: %d ms left", v.Closing)
		}
		g.ActAt(step, "b", "answer", "", "0")
		if wait(2 * time.Second); g.phase != "question" {
			t.Fatal("whoever changed their mind gets the whole 3-2-1 again")
		}
		if wait(time.Second); g.phase != "reveal" || g.answers != [2]int{0, 0} || !g.hit {
			t.Fatalf("the changed answer counts: phase=%s answers=%v", g.phase, g.answers)
		}

		// a card without a reveal
		g = started(t, "tak")
		g.Act("a", "answer", "", "0")
		g.Act("b", "answer", "", "0")
		wait(2 * time.Second)
		g.Act("b", "answer", "", "1")
		if v := viewOf(g, "a"); v.Closing != 1000 {
			t.Fatalf("the partner can tell that a Tak was taken back: %d ms left", v.Closing)
		}
		if wait(time.Second); g.round != 2 || len(g.found) != 0 {
			t.Fatalf("a Tak tapped by mistake must not go on the list: round=%d found=%v", g.round, g.found)
		}

		// a new word takes longer to type than the 3-2-1
		g = started(t, "telepatia")
		g.Act("a", "answer", "", "morze")
		g.Act("b", "answer", "", "mrze")
		g.Act("b", "change", "", "")
		if wait(time.Minute); g.phase != "question" || viewOf(g, "b").MyAnswer != nil {
			t.Fatal("the round waits for the word being typed again")
		}
		g.Act("b", "answer", "", "morze")
		if wait(3 * time.Second); g.phase != "reveal" || !g.hit {
			t.Fatalf("the new word counts: phase=%s", g.phase)
		}

		// a dare: the pick and the verdict
		g = started(t, "wyzwania")
		g.Act("a", "answer", "", "0")
		g.Act("a", "answer", "", "1")
		if v := viewOf(g, ""); g.pending == nil || v.Picked == nil || *v.Picked != 1 {
			t.Fatalf("the projector shows the pick: %v", v.Picked)
		}
		if wait(3 * time.Second); g.pending != nil || g.cur.Kind != "wyzwanie" {
			t.Fatalf("the last pick counts: %q", g.cur.Kind)
		}
		g.Act("b", "answer", "", "1")
		g.Act("b", "answer", "", "0")
		if wait(3 * time.Second); g.round != 2 || g.points != [2]int{1, 0} || g.kara != "" {
			t.Fatalf("the last verdict counts: round=%d points=%v penalty=%q", g.round, g.points, g.kara)
		}

		// the round was skipped or the game ended meanwhile: nothing is left to close
		g.Act("b", "answer", "", "0")
		g.Act("a", "skip", "", "")
		g.Act("b", "skip", "", "")
		if wait(3 * time.Second); g.round != 3 || g.pending == nil {
			t.Fatalf("a skipped round closed the next one: round=%d", g.round)
		}
		g.Act("a", "answer", "", "0")
		g.Act("a", "quit", "", "")
		g.Act("b", "quit", "", "")
		if wait(3 * time.Second); g.phase != "lobby" {
			t.Fatalf("a game that ended went on: phase=%s", g.phase)
		}

		// the server stops during the 3-2-1: after the restart it runs again
		g = started(t, "skala")
		g.Act("a", "answer", "", "50")
		g.Act("b", "answer", "", "50")
		g.Flush()
		if g = New(g.store.dir); viewOf(g, "").Closing != 3000 {
			t.Fatal("a round everyone answered hangs after a restart")
		}
		if wait(3 * time.Second); g.phase != "reveal" || g.points != [2]int{0, 3} {
			t.Fatalf("after the restart: phase=%s points=%v", g.phase, g.points)
		}
	})
}

// After a reveal everyone taps "Dalej"; skipping and quitting are votes. Dropped phones hold no one up.
func TestEveryoneMovesOn(t *testing.T) {
	g := New(t.TempDir())
	g.Subscribe("a")
	sb := g.Subscribe("b")
	g.join("a", "Natalia", "#ff0000")
	g.join("b", "Kuba", "#00ff00")
	g.Act("a", "config", "mode", "wolisz")
	g.Act("a", "start", "", "")
	g.Act("a", "answer", "", "0")
	g.Act("b", "answer", "", "0")
	g.Act("a", "next", "", "")
	if g.phase != "reveal" || !strings.Contains(string(g.view("")), `"ready":true`) {
		t.Fatal("one tap of Dalej waits for the other, and the projector shows who is ready")
	}
	g.Act("b", "next", "", "")
	if g.phase != "question" || g.round != 2 {
		t.Fatalf("both tapped Dalej: phase=%s round=%d", g.phase, g.round)
	}

	g.Act("a", "skip", "", "")
	var v struct{ Vote viewVote }
	json.Unmarshal(g.view("b"), &v)
	if g.round != 2 || v.Vote.Kind != "skip" || v.Vote.By != "Natalia" || v.Vote.Agreed || !slices.Equal(v.Vote.Waiting, []string{"Kuba"}) {
		t.Fatalf("a skip is a proposal the partner sees: round=%d vote=%+v", g.round, v.Vote)
	}
	g.Act("b", "no", "", "")
	if g.vote != nil || g.round != 2 {
		t.Fatal("no cancels the proposal")
	}
	g.Act("a", "quit", "", "")
	g.Act("b", "quit", "", "")
	if g.phase != "lobby" {
		t.Fatal("both agreed to end the game")
	}

	g.Act("a", "start", "", "")
	g.Act("a", "skip", "", "")
	g.Unsubscribe(sb) // the partner's phone dies before saying yes
	if g.round != 1 {
		t.Fatalf("a phone gone for a moment (a reload) keeps its say: round=%d", g.round)
	}
	at(t, time.Now().Add(voteHold))
	g.dropped()
	if g.round != 2 {
		t.Fatalf("a phone gone for voteHold no longer blocks a vote: round=%d", g.round)
	}
}

// With everyone gone, a proposal waits: nothing is skipped or used up while nobody watches.
func TestNobodyHereAgreesToNothing(t *testing.T) {
	g := started(t, "wolisz")
	g.Act("a", "skip", "", "")
	byID := map[string]chan []byte{}
	g.mu.Lock()
	for ch, id := range g.subs {
		byID[id] = ch
	}
	g.mu.Unlock()
	g.Unsubscribe(byID["a"]) // the one who proposed goes first: the other one still has a say
	g.Unsubscribe(byID["b"])
	if g.round != 1 || g.vote == nil {
		t.Fatalf("the skip went through with nobody here: round=%d", g.round)
	}
	at(t, time.Now().Add(voteHold))
	if v := string(g.view("")); g.round != 1 || !strings.Contains(v, `"waiting":[]`) {
		t.Fatalf("the pages need a list of who is missing, also an empty one: round=%d %s", g.round, v)
	}
	if g.Subscribe("a"); g.round != 2 {
		t.Fatalf("back first and with nobody left to wait for, the one who proposed is stuck: round=%d", g.round)
	}
}

// "Jeszcze raz" that cannot start takes back everyone's yes, and the phones learn of it: the button is there again.
func TestRematchThatCannotStart(t *testing.T) {
	g := New(t.TempDir())
	a := g.Subscribe("a")
	g.Subscribe("b")
	g.Subscribe("c")
	g.join("a", "Natalia", "#ff00aa")
	g.join("b", "Jan", "#00ffaa")
	g.Act("a", "config", "mode", "wolisz")
	g.Act("a", "start", "", "")
	playThrough(g, same)
	if err := g.JoinAs("c", "Ewa", "#0000ff", "", g.key, 1); err != nil {
		t.Fatal(err)
	}
	g.Act("a", "again", "", "")
	if err := g.Act("b", "again", "", ""); err != errAlone || g.phase != "end" {
		t.Fatalf("a couple of one cannot play: err=%v phase=%s", err, g.phase)
	}
	if v := string(<-a); strings.Contains(v, `"ready":true`) {
		t.Fatal("the first one to tap waits for good for a rematch that will not start")
	}
	if g.Act("stranger", "again", "", "") == nil || len(a) > 0 {
		t.Fatal("a stranger makes the game send itself to everyone")
	}
}

// twoCouples starts a game of mode with a and b, and with c and d.
func twoCouples(t *testing.T, mode string) *Game {
	g := New(t.TempDir())
	for i, id := range []string{"a", "b", "c", "d"} {
		g.Subscribe(id)
		if err := g.JoinAs(id, strings.ToUpper(id), fmt.Sprintf("#00000%d", i), "", g.key, i/2); err != nil {
			t.Fatal(err)
		}
	}
	g.Act("a", "config", "mode", mode)
	if err := g.Act("a", "start", "", ""); err != nil {
		t.Fatal(err)
	}
	return g
}

// leave turns off the phones of these players for longer than the game waits for them.
func leave(t *testing.T, g *Game, ids ...string) {
	for ch, id := range maps.Clone(g.subs) {
		if slices.Contains(ids, id) {
			g.Unsubscribe(ch)
		}
	}
	at(t, clock().Add(voteHold))
}

// Phones come back one by one: whoever is first neither takes the card nor the rematch away from the others.
func TestPhonesComeBackOneByOne(t *testing.T) {
	defer func() { closeDelay = 0 }()
	g := twoCouples(t, "tak")
	closeDelay = time.Hour
	leave(t, g, "c", "d")
	g.Act("a", "answer", "", "1")
	g.Act("b", "answer", "", "1")
	if g.closing.IsZero() {
		t.Fatal("a couple that left holds the others up")
	}
	g.Subscribe("c")
	g.Subscribe("d")
	if g.Act("c", "answer", "", "1"); !g.closing.IsZero() {
		t.Fatal("c is back and answers: the card waits for d too")
	}

	g.phase, g.ready = "end", map[string]bool{"a": true} // a tapped "Jeszcze raz"
	leave(t, g, "a", "b", "c", "d")
	if g.Subscribe("a"); g.phase != "end" {
		t.Fatal("the rematch started without the others, whose phones only wake up")
	}
}

// "Bez pasa" binds the couple playing. Those who watch may propose to skip the round, say when that couple went home.
func TestWatchersMaySkip(t *testing.T) {
	g := twoCouples(t, "wyzwania")
	g.noPass = true
	players, watchers := []string{"a", "b"}, []string{"c", "d"}
	if g.pair != g.pairs[0] {
		players, watchers = watchers, players
	}
	if g.Act(players[0], "skip", "", "") == nil || g.vote != nil {
		t.Fatal("no pass, and yet they may propose to skip")
	}
	for _, id := range append(watchers, players...) {
		if err := g.Act(id, "skip", "", ""); err != nil {
			t.Fatalf("%s cannot agree to the skip: %v", id, err)
		}
	}
	if g.round != 2 {
		t.Fatalf("everyone agreed to skip: round=%d", g.round)
	}
}

// Dalej and the vote to end the game wait voteHold for a partner whose phone dropped out, then go on without them.
func TestDropMovesItOn(t *testing.T) {
	g := started(t, "wolisz")
	byID := map[string]chan []byte{}
	g.mu.Lock()
	for ch, id := range g.subs {
		byID[id] = ch
	}
	g.mu.Unlock()
	g.Act("a", "answer", "", "0")
	g.Act("b", "answer", "", "0")
	g.Act("a", "next", "", "")
	g.Unsubscribe(byID["b"])
	at(t, time.Now().Add(voteHold-time.Second))
	if g.dropped(); g.phase != "reveal" {
		t.Fatalf("a blink (a reload) must not take Dalej away from the partner: phase=%s", g.phase)
	}
	b := g.Subscribe("b") // back in time: Dalej still waits for this phone
	at(t, time.Now().Add(2*voteHold))
	if g.dropped(); g.phase != "reveal" {
		t.Fatalf("a phone that came back keeps its say: phase=%s", g.phase)
	}
	g.Unsubscribe(b)
	at(t, time.Now().Add(3*voteHold))
	if g.dropped(); g.phase != "question" || g.round != 2 {
		t.Fatalf("after voteHold Dalej goes on without the phone that left: phase=%s round=%d", g.phase, g.round)
	}
	b = g.Subscribe("b")
	g.Act("a", "quit", "", "")
	g.Unsubscribe(b)
	if g.phase != "question" {
		t.Fatalf("ending the game went through as the partner reloaded: phase=%s", g.phase)
	}
	at(t, time.Now().Add(4*voteHold))
	if g.dropped(); g.phase != "lobby" {
		t.Fatalf("ending the game waits only voteHold for a phone that left: phase=%s", g.phase)
	}
}

// A phone that drops in any phase starts the wait: when it is up, Dalej and a vote go on without it.
func TestDropInQuestionStillMovesOn(t *testing.T) {
	old := voteHold
	voteHold = 50 * time.Millisecond
	t.Cleanup(func() { voteHold = old })
	g := started(t, "wolisz")
	byID := map[string]chan []byte{}
	g.mu.Lock()
	for ch, id := range g.subs {
		byID[id] = ch
	}
	g.mu.Unlock()
	waitFor := func(what string, ok func() bool) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			g.mu.Lock()
			done := ok()
			g.mu.Unlock()
			if done {
				return
			}
			if time.Now().After(end) {
				t.Fatal(what)
			}
		}
	}
	g.Act("b", "answer", "", "0")
	g.Unsubscribe(byID["b"]) // answered, then the screen went dark: still in the question
	g.Act("a", "answer", "", "0")
	g.Act("a", "next", "", "")
	waitFor("Dalej waits for good for a phone that dropped during the question", func() bool { return g.phase == "question" && g.round == 2 })
	b := g.Subscribe("b")
	g.Unsubscribe(b)
	g.Act("a", "skip", "", "")
	waitFor("a skip vote waits for good for a phone that dropped just before it", func() bool { return g.round == 3 || g.phase == "reveal" })
}
