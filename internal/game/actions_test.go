package game

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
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
