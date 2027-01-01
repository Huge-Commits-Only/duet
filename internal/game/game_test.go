package game

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestJoin(t *testing.T) {
	g := New(t.TempDir())
	if g.join("a", "abcdefghijklmnopqrstu", "#ff00aa") != errName {
		t.Error("a 21-character name must say what the limit is")
	}
	for _, bad := range [][3]string{{"", "Natalia", "#ff00aa"}, {"a", "  ", "#ff00aa"}, {"a", "Natalia", "red"}} {
		if g.join(bad[0], bad[1], bad[2]) != ErrBad {
			t.Errorf("join%v: want ErrBad", bad)
		}
	}
	a, b := g.Subscribe("a"), g.Subscribe("b")
	if g.join("a", "Natalia", "#ff00aa") != nil || g.join("b", "Jan", "#00ffaa") != nil {
		t.Fatal("two players must fit")
	}
	if g.join("b", "Jan", "#ff00aa") != ErrColor {
		t.Error("two online players must not share a color")
	}
	if g.join("c", "Trzeci", "#0000ff") != ErrFull {
		t.Error("third player while both online: want ErrFull")
	}
	if g.join("a", "Olga", "#ff00aa") != nil || g.players[0].Name != "Olga" || len(g.players) != 2 {
		t.Error("rejoin with same id must update in place")
	}
	g.Unsubscribe(b)
	if g.join("c", "Trzeci", "#00ffaa") != ErrFull {
		t.Error("a phone that just went away (screen off) keeps its seat for a while")
	}
	defer func(was func() time.Time) { clock = was }(clock)
	clock = func() time.Time { return time.Now().Add(seatHold) }
	if g.join("c", "Trzeci", "#00ffaa") != nil || g.players[1].ID != "c" {
		t.Error("new phone must take the seat of a phone gone for a while")
	}
	for _, name := range []string{"Ala\x1b[2J", "Ala\nKot"} {
		if g.join("d", name, "#0000ff") != ErrBad {
			t.Errorf("name %q: control characters must be rejected", name)
		}
	}

	var v struct {
		Players []player
		Me      int
	}
	json.Unmarshal(<-a, &v)
	if v.Me != 0 || len(v.Players) != 2 || !v.Players[0].Online || v.Players[1].Online {
		t.Errorf("view for a: %+v", v)
	}
}

// A phone that finds no seat is told so, not that its color is taken: at a full table every color is.
func TestFullTable(t *testing.T) {
	g := New(t.TempDir())
	for i := range 7 {
		id := fmt.Sprint("p", i)
		g.Subscribe(id)
		if err := g.JoinAs(id, id, fmt.Sprintf("#00000%d", i), "", g.key, i/2); err != nil {
			t.Fatal(err)
		}
	}
	g.Subscribe("x")
	if err := g.JoinAs("x", "Obcy", "#000000", "", g.key, 0); err != ErrFull {
		t.Fatalf("couple 1 is complete, couple 4 has room: %v", err)
	}
	g.Subscribe("p7")
	g.JoinAs("p7", "p7", "#000007", "", g.key, 3)
	if err := g.JoinAs("x", "Obcy", "#000000", "", g.key, 3); err != ErrNoSeat {
		t.Fatalf("every couple is complete: %v", err)
	}
}

func TestWoliszFlow(t *testing.T) {
	dir := t.TempDir()
	g := New(dir)
	a := g.Subscribe("a")
	g.Subscribe("b")
	g.join("a", "Natalia", "#ff00aa")
	if g.Act("a", "start", "", "") == nil {
		t.Fatal("start needs two players")
	}
	g.join("b", "Jan", "#00ffaa")
	if g.Act("x", "start", "", "") == nil || g.Act("a", "config", "tone", "lodowato") == nil {
		t.Fatal("strangers and unknown options must be rejected")
	}
	if err := g.Act("b", "config", "tone", "romantycznie"); err != nil || g.cfg["mode"] != "mix" {
		t.Fatal("the menu starts on Wieczór mix", err)
	}
	g.Act("a", "config", "mode", "wolisz")
	if err := g.Act("a", "start", "", ""); err != nil {
		t.Fatal(err)
	}
	if g.rounds != 8 || g.cur.Tone != "romantycznie" {
		t.Fatalf("rounds=%d tone=%q", g.rounds, g.cur.Tone)
	}

	// b answered, a did not: a must not learn b's answer before the reveal
	g.Act("b", "answer", "", "1")
	var v struct {
		Answered [2]bool
		MyAnswer *int
		Answers  *[2]int
	}
	json.Unmarshal(<-a, &v)
	if !v.Answered[1] || v.Answered[0] || v.MyAnswer != nil || v.Answers != nil {
		t.Fatalf("leaky view: %+v", v)
	}
	if g.Act("a", "next", "", "") == nil || g.Act("a", "answer", "", "2") == nil {
		t.Fatal("next before reveal and bad answers must be rejected")
	}

	seen := map[string]bool{}
	for i := 0; i < 8; i++ {
		g.Act("a", "answer", "", "1")
		g.Act("b", "answer", "", string(rune('0'+i%2))) // round 1: b already said "1"; then agree on odd i
		if g.phase != "reveal" {
			t.Fatalf("round %d: phase %s", i, g.phase)
		}
		seen[g.cur.id("wolisz")] = true
		all(g, "next")
	}
	if g.phase != "end" || g.matches != 5 || len(seen) != 8 {
		t.Fatalf("phase=%s matches=%d distinct=%d", g.phase, g.matches, len(seen))
	}

	// a restarted server remembers what was asked; 12 in the pack, 8 used -> too few fresh ones, so the pool restarts
	g.Flush()
	os.Remove(filepath.Join(dir, "game.json")) // the evening after, not this game again
	g2 := New(dir)
	g2.players = g.players
	g2.Subscribe("a") // a couple with nobody connected does not play
	g2.cfg["mode"], g2.cfg["tone"], g2.cfg["length"] = "wolisz", "romantycznie", "krotka"
	if len(g2.store.asked) != 8 || g2.start() != nil {
		t.Fatalf("asked=%d", len(g2.store.asked))
	}
	if g2.rounds != 8 {
		t.Fatalf("exhausted pool must restart to a full game, got %d rounds", g2.rounds)
	}

	if g.Act("a", "quit", "", "") != nil || g.phase != "lobby" {
		t.Fatal("quit must return to the lobby")
	}
}

// started returns a game in its first question, with players a (seat 0) and b (seat 1).
func started(t *testing.T, mode string) *Game {
	g := New(t.TempDir())
	g.Subscribe("a")
	g.Subscribe("b")
	g.join("a", "Natalia", "#ff00aa")
	g.join("b", "Jan", "#00ffaa")
	if err := g.Act("a", "config", "mode", mode); err != nil {
		t.Fatal(err)
	}
	if err := g.Act("a", "start", "", ""); err != nil {
		t.Fatal(err)
	}
	if g.phase == "stake" {
		g.Act("a", "stake", "", "masaż")
		g.Act("b", "stake", "", "zmywanie")
	}
	return g
}

// begin is Start and, when the game gives points, both going without a stake.
func begin(g *Game, id string) error {
	err := g.Act(id, "start", "", "")
	g.mu.Lock()
	stake := g.phase == "stake"
	g.mu.Unlock()
	if stake {
		all(g, "stake")
	}
	return err
}

// lastScreen goes through the screens of the end to the one with "Jeszcze raz".
func lastScreen(g *Game) {
	for g.phase == "end" && g.endStep < len(g.endSteps())-1 {
		g.Act("a", "open", "", "") // refused when there is no envelope
		all(g, "next")
	}
}

// bluffing is what the one in the spotlight of "blef" writes: three answers, or the end of a sentence.
func bluffing(g *Game) string {
	if g.cur.Kind == "zdanie" {
		return "raz"
	}
	return "raz\ndwa\ntrzy"
}

func endView(g *Game, id string) (v struct {
	Winner int
	Stakes [2]string
	Points [2]int
}) {
	json.Unmarshal(g.view(id), &v)
	return v
}

func TestSeveralCouples(t *testing.T) {
	g := New(t.TempDir())
	for _, id := range []string{"a", "b", "c", "d"} {
		g.Subscribe(id)
	}
	seat := func(id, name, color string, n int) error { return g.JoinAs(id, name, color, "", g.key, n) }
	if seat("a", "Natalia", "#ff0000", 0) != nil || seat("b", "Jan", "#00ff00", 0) != nil || seat("c", "Kasia", "#0000ff", 1) != nil {
		t.Fatal("joining two couples")
	}
	if seat("x", "Piąty", "#123456", 0) != ErrFull || seat("x", "Piąty", "#123456", 4) != ErrBad {
		t.Fatal("a complete couple takes no third player; there are four couples at most")
	}
	if g.Act("a", "start", "", "") != errAlone {
		t.Fatal("a player without a partner must block the start")
	}
	seat("d", "Tomek", "#ffff00", 1)
	g.Act("a", "config", "mode", "rozmowy")
	if g.Act("a", "start", "", "") != errSolo {
		t.Fatal("a talk is for one couple only")
	}
	g.Act("c", "config", "mode", "skala")
	if err := g.Act("d", "start", "", ""); err != nil || len(g.playing) != 2 {
		t.Fatalf("start with two couples: %v", err)
	}

	// each phone sees its own couple; the question is about seat 0 of every couple
	var c struct {
		Players  []player
		Me, Pair int
		Multi    bool
		Scored   bool
		Subject  int
		Pairs    []viewPair
		Answers  *[2]int
		Hit      bool
		MyAnswer *int
	}
	json.Unmarshal(g.view("c"), &c)
	if c.Players[0].Name != "Kasia" || c.Me != 0 || c.Pair != 2 || !c.Multi || c.Scored || c.Subject != 0 || len(c.Pairs) != 2 {
		t.Fatalf("view of the second couple: %+v", c)
	}

	g.Act("a", "answer", "", "50")
	g.Act("b", "answer", "", "52")
	g.Act("c", "answer", "", "10")
	if g.phase != "question" {
		t.Fatal("the round waits for every couple")
	}
	g.Act("d", "answer", "", "90")
	p0, p1 := g.pairs[0], g.pairs[1]
	if g.phase != "reveal" || p0.score != 3 || p0.points != [2]int{0, 3} || !p0.hit || p1.score != 0 || p1.hit {
		t.Fatalf("scores per couple: %d %v / %d", p0.score, p0.points, p1.score)
	}
	c.Answers = nil
	json.Unmarshal(g.view("c"), &c)
	if c.Answers == nil || *c.Answers != [2]int{10, 90} || c.Hit {
		t.Fatalf("a phone sees its own couple's reveal: %+v", c.Answers)
	}
	screen := string(g.view(""))
	if strings.Contains(screen, `"answers"`) || !strings.Contains(screen, `"detail":"Natalia: 50 · Jan: 52"`) || !strings.Contains(screen, `"detail":"Kasia: 10 · Tomek: 90"`) {
		t.Fatalf("the projector shows every couple in the ranking, not one couple's answers: %s", screen)
	}

	// someone who walks in during the game only watches
	seat("e", "Gość", "#00ffff", 2)
	if g.Act("e", "skip", "", "") == nil {
		t.Fatal("a couple that is not playing cannot act")
	}
	for g.phase != "end" {
		if g.phase == "reveal" {
			all(g, "next")
		} else {
			g.next()
		}
	}
	if v := viewOf(g, "d"); v.Scored || v.Stakes != nil || v.End != "wygrana" {
		t.Fatalf("rewards are for a single couple only, several get a ranking: %+v", v)
	}
	h := g.store.history
	if len(h) != 1 || len(h[0].Pairs) != 2 || h[0].winner() != "Natalia i Jan" || h[0].Pairs[0].Score != 3 {
		t.Fatalf("history: %+v", h)
	}

	// guests who left keep their seats, but neither play nor block the couple that stayed
	all(g, "quit")
	for ch, id := range g.subs {
		if id == "c" || id == "d" {
			g.Unsubscribe(ch)
		}
	}
	g.Act("a", "config", "mode", "rysowanie")
	if g.multi() || g.Act("a", "start", "", "") != nil || len(g.playing) != 1 || g.playing[0] != g.pairs[0] {
		t.Fatalf("with the guests gone the first couple plays alone: multi=%v playing=%d", g.multi(), len(g.playing))
	}

	// in the lobby a player can move to another couple
	all(g, "quit")
	if seat("b", "Jan", "#00ff00", 3) != nil || len(g.pairs[0].players) != 1 || g.pairs[3].players[0].Name != "Jan" {
		t.Fatal("moving to another couple in the lobby")
	}
}

func TestEmptyLobbyView(t *testing.T) {
	// the pages index into these without checking, so they must be lists even when empty
	v := string(New(t.TempDir()).view(""))
	if !strings.Contains(v, `"pairs":[]`) || !strings.Contains(v, `"players":[]`) {
		t.Fatalf("empty lobby: %s", v)
	}
}

func TestCouplesTakingTurns(t *testing.T) {
	g := New(t.TempDir())
	for i, id := range []string{"a", "b", "c", "d"} {
		g.Subscribe(id)
		if err := g.JoinAs(id, strings.ToUpper(id), fmt.Sprintf("#00000%d", i), "", g.key, i/2); err != nil {
			t.Fatal(err)
		}
	}
	g.Act("a", "config", "mode", "rysowanie")
	if err := g.Act("a", "start", "", ""); err != nil {
		t.Fatal(err)
	}
	// twice the rounds of a game for two: every player draws as often as there
	if g.rounds != 8 {
		t.Fatalf("rounds=%d", g.rounds)
	}
	ids := [2][2]string{{"a", "b"}, {"c", "d"}}
	drew := map[string]int{}
	for g.phase != "end" {
		pi := slices.Index(g.pairs[:], g.pair)
		drawer, guesser, other := ids[pi][g.subj], ids[pi][1-g.subj], ids[1-pi]
		drew[drawer]++
		word := g.cur.Q
		// the couple that watches sees no word, cannot draw or guess, and is told whose turn it is
		for _, w := range other {
			if strings.Contains(string(g.view(w)), word) || g.Act(w, "draw", "new", "1,1") == nil || g.Act(w, "answer", "", word) == nil ||
				!strings.Contains(string(g.view(w)), fmt.Sprintf(`"active":%d`, pi+1)) {
				t.Fatalf("round %d: the watching couple must only watch", g.round)
			}
		}
		if g.Act(drawer, "draw", "new", "1,1,2,2") != nil || !strings.Contains(string(g.view("")), `"strokes"`) {
			t.Fatal("the projector shows the drawing of the couple playing")
		}
		if g.Act(guesser, "answer", "", word) != nil || g.phase != "reveal" {
			t.Fatal("the partner guesses")
		}
		if o := g.pairs[1-pi]; o.hit || o.gain != 0 {
			t.Fatalf("round %d: the couple watching has the result of its own turn", g.round)
		}
		all(g, "next") // anyone may move the game on
	}
	if len(drew) != 4 || drew["a"] != 2 || drew["b"] != 2 || drew["c"] != 2 || drew["d"] != 2 {
		t.Fatalf("everyone draws equally often: %v", drew)
	}
	if g.pairs[0].score != 4 || g.pairs[1].score != 4 {
		t.Fatalf("a guessed drawing is a point for the couple: %d %d", g.pairs[0].score, g.pairs[1].score)
	}

	// dares and bluffs go round the table too; the mix may now use every mode but the talk
	all(g, "quit")
	g.Act("a", "config", "mode", "wyzwania")
	g.Act("a", "start", "", "")
	if g.rounds != 12 || g.Act("c", "answer", "", "0") == nil {
		t.Fatalf("dares: rounds=%d; the other couple cannot pick", g.rounds)
	}
	if g.Act("a", "quit", "", "") != nil || g.Act("c", "no", "", "") != nil || g.vote != nil {
		t.Fatal("but it may refuse to end the game")
	}
	g.Act("a", "answer", "", "1") // a picks a dare
	g.Act("b", "answer", "", "0") // b: done
	if g.pairs[0].score != 1 || g.pair != g.pairs[1] || g.subj != 0 {
		t.Fatalf("then the next couple: score=%d", g.pairs[0].score)
	}
	// a restart keeps whose turn it is
	g.Flush()
	if r := New(g.store.dir); r.pair != r.pairs[1] || r.round != 2 {
		t.Fatalf("restored turn: round=%d", r.round)
	}
}

func TestKickAndBackup(t *testing.T) {
	g := started(t, "wolisz")
	g.Act("a", "answer", "", "0")
	g.Act("b", "answer", "", "0")
	if g.Act("a", "kick", "1", "1") == nil {
		t.Fatal("nobody is removed in the middle of a game")
	}
	data, err := g.Backup("a")
	if _, err2 := g.Backup("stranger"); err != nil || err2 == nil {
		t.Fatal("only a seated player gets the backup")
	}
	if g.Restore("a", data) == nil {
		t.Fatal("no restore while a game is on")
	}
	all(g, "quit")

	// restore into a fresh server: what was asked comes back
	fresh := New(t.TempDir())
	fresh.Subscribe("z")
	fresh.join("z", "Zoe", "#123456")
	if fresh.Restore("z", []byte(`{"some":"other json"}`)) != errNotBackup || fresh.Restore("z", []byte(`nonsense`)) != errNotBackup {
		t.Fatal("a file that is not a backup must be refused")
	}
	if err := fresh.Restore("z", data); err != nil || len(fresh.store.asked) != 1 {
		t.Fatalf("restore: %v asked=%d", err, len(fresh.store.asked))
	}
	if len(disk(fresh).asked) != 1 {
		t.Fatal("a restore is written to disk")
	}

	// removing a player from the menu frees the seat
	if g.Act("a", "kick", "1", "5") == nil || g.Act("a", "kick", "9", "0") == nil || g.Act("a", "kick", "1", "1") != nil || len(g.players) != 1 {
		t.Fatalf("kick: %d players left", len(g.players))
	}
	if g.Act("b", "start", "", "") == nil {
		t.Fatal("a removed player is out")
	}
}

// all makes everyone taking part do the same: moving on after a reveal and quitting
// wait for all of them. With nobody connected, player "a" acts alone.
func all(g *Game, act string) error {
	g.mu.Lock()
	ids := g.present(g.playing)
	g.mu.Unlock()
	if len(ids) == 0 {
		ids = []string{"a"}
	}
	var err error
	for _, id := range ids {
		if e := g.Act(id, act, "", ""); err == nil {
			err = e
		}
	}
	return err
}

func TestRejoinOnAnotherPhone(t *testing.T) {
	g := started(t, "znasz")
	g.Subscribe("a2") // Natalia's home-screen app: new storage, new id
	if g.JoinAs("a2", "natalia", "#ff00aa", "f", g.key, 0) != ErrTaken {
		t.Fatal("while Safari still holds her seat, the name alone must not take it: a guest can read it off the projector")
	}
	byID := map[string]chan []byte{}
	g.mu.Lock()
	for ch, id := range g.subs {
		byID[id] = ch
	}
	g.mu.Unlock()
	g.Unsubscribe(byID["a"]) // Safari closed
	if g.JoinAs("a2", "natalia", "#ff00aa", "f", g.key, 0) != ErrTaken {
		t.Fatal("a phone that just went away (screen off) keeps its seat for seatHold, also against its name")
	}
	at(t, time.Now().Add(seatHold))
	if err := g.JoinAs("a2", "natalia", "#ff00aa", "f", g.key, 0); err != nil {
		t.Fatalf("the same name takes back its own seat, even mid-game: %v", err)
	}
	if p := g.pairs[0].players[0]; p.ID != "a2" || len(g.pairs[0].players) != 2 || g.pairs[0].stakes[0] != "masaż" {
		t.Fatalf("seat and stake must stay with Natalia: %+v %v", p, g.pairs[0].stakes)
	}
	g.Subscribe("x")
	if g.JoinAs("x", "Obcy", "#123456", "", g.key, 0) != ErrFull {
		t.Fatal("someone else still finds the couple complete")
	}
}

// A guest clears only their own couple's seats and bots; the household any.
func TestKickRules(t *testing.T) {
	g := New(t.TempDir())
	for i, id := range []string{"a", "b", "c", "d"} {
		g.Subscribe(id)
		if err := g.JoinAs(id, "Gracz "+id, fmt.Sprintf("#00000%d", i), "", g.key, i/2); err != nil {
			t.Fatal(err)
		}
	}
	if g.Act("c", "kick", "1", "1") == nil {
		t.Fatal("a guest must not remove the household")
	}
	if err := g.Act("c", "kick", "2", "1"); err != nil || len(g.pairs[1].players) != 1 {
		t.Fatalf("a guest clears a seat in their own couple: %v", err)
	}
	if err := g.Act("a", "kick", "1", "1"); err != nil || len(g.pairs[0].players) != 1 {
		t.Fatalf("and the household in theirs: %v", err)
	}
	if err := g.Act("a", "kick", "2", "0"); err != nil || len(g.pairs[1].players) != 0 {
		t.Fatalf("the household clears any seat: %v", err)
	}
}

// A game that cannot start leaves the lobby as it was.
func TestFailedStart(t *testing.T) {
	g := New(t.TempDir())
	g.Subscribe("a")
	g.Subscribe("b")
	g.join("a", "Natalia", "#ff00aa")
	g.join("b", "Jan", "#00ffaa")
	if g.Act("a", "config", "mode", "rocznica") != nil || g.Act("a", "start", "", "") == nil || g.playing != nil || g.phase != "lobby" {
		t.Fatalf("an anniversary without history must not start: playing=%v phase=%s", g.playing, g.phase)
	}
}

// A saved game with a card the rules cannot handle is not resumed: the players wait in the lobby.
func TestBrokenSaveStartsInLobby(t *testing.T) {
	g := started(t, "szacowanie")
	g.mu.Lock()
	g.cur.Max = 0 // a hand-edited game.json: the score would divide by it
	g.save()
	g.mu.Unlock()
	g.Flush()
	if r := New(g.store.dir); r.phase != "lobby" || len(r.pairs[0].players) != 2 {
		t.Fatalf("phase %s, %d players", r.phase, len(r.pairs[0].players))
	}
}

func TestSharedOncePerBroadcast(t *testing.T) {
	g, n := &Game{}, 0
	f := func() int { n++; return n }
	shared(g, "x", f)
	shared(g, "x", f)
	g.memo = map[string]any{}
	first, again := shared(g, "x", f), shared(g, "x", f)
	if first != 3 || again != 3 || n != 3 {
		t.Fatalf("worked out each time outside a broadcast, once within one: %d", n)
	}
}

// A game somebody wins asks both for their stake before the first question; one without points starts at once.
func TestStakeAfterStart(t *testing.T) {
	if g := started(t, "wolisz"); g.round != 1 || g.Act("a", "stake", "", "masaż") == nil {
		t.Fatal("nobody wins in wolisz, and yet it asks for a stake")
	}
	g := New(t.TempDir())
	for id, name := range map[string]string{"a": "Natalia", "b": "Jan"} {
		g.Subscribe(id)
		g.join(id, name, "#ff00a"+map[string]string{"a": "a", "b": "b"}[id])
	}
	g.Act("a", "config", "mode", "znasz")
	g.Act("a", "start", "", "")
	if g.phase != "stake" || len(viewOf(g, "a").Ideas) != 3 || len(viewOf(g, "").Ideas) != 0 {
		t.Fatalf("phase=%s, ideas for a phone %v, for the projector %v", g.phase, viewOf(g, "a").Ideas, viewOf(g, "").Ideas)
	}
	if g.Act("a", "stake", "", strings.Repeat("ż", maxStake+1)) == nil || g.Act("a", "answer", "", "0") == nil {
		t.Fatal("a stake has a limit, and there is nothing to answer yet")
	}
	g.Act("a", "stake", "", "kolacja")
	g.Act("a", "stake", "", " masaż \n pleców ") // changed their mind while the partner was still writing
	if v := string(g.view("b")) + string(g.view("")); g.phase != "stake" || strings.Contains(v, "masaż") || viewOf(g, "a").MyStake != "masaż pleców" {
		t.Fatalf("it waits for the other one, who sees nothing of it: phase=%s %s", g.phase, v)
	}
	g.Act("b", "stake", "", "")
	if g.phase != "question" || g.round != 1 || g.pairs[0].stakes != [2]string{"masaż pleców", ""} {
		t.Fatalf("phase=%s round=%d stakes=%q", g.phase, g.round, g.pairs[0].stakes)
	}
	all(g, "quit")
	g.Act("b", "kick", "1", "0")
	if strings.Contains(string(g.view("b")), "masaż") {
		t.Fatal("b took the seat of a and sees the stake of a")
	}
}

// An idea for a stake speaks to the one who loses: a woman asking a man reads "kiedy wiedziałeś".
func TestStakeIdeasSpeakToTheLoser(t *testing.T) {
	g := started(t, "znasz")
	g.cfg["tone"], g.subj = "romantycznie", -1
	g.players[0].Form, g.players[1].Form = "f", "m"
	for range 2000 { // three of some fifty at a time
		for _, idea := range g.stakeIdeas(0) {
			if strings.Contains(idea, "wiedziałaś") {
				t.Fatalf("the form of the winner in %q", idea)
			} else if strings.Contains(idea, "wiedziałeś") {
				return
			}
		}
	}
	t.Fatal("no idea with a gender form came up")
}

// A phone opens its stream a moment after joining: until then its seat waits as for a phone that
// went away, and a phone that lost its seat is not waited for any more.
func TestJoinedSeatWaits(t *testing.T) {
	g := New(t.TempDir())
	a := g.Subscribe("a")
	if g.join("a", "Natalia", "#ff00aa") != nil || g.join("b", "Jan", "#00ffaa") != nil {
		t.Fatal("two players must fit")
	}
	if g.join("c", "Trzeci", "#0000ff") != ErrFull {
		t.Error("a phone that has not opened its stream yet keeps its seat")
	}
	defer func(was func() time.Time) { clock = was }(clock)
	clock = func() time.Time { return time.Now().Add(seatHold) }
	if g.join("c", "Trzeci", "#0000ff") != nil {
		t.Fatal("after seatHold the seat is free")
	}
	g.Unsubscribe(a)
	if _, ok := g.gone["b"]; ok {
		t.Error("the phone that lost its seat is still waited for")
	}
}

func TestCoupleThatLeftHoldsNobodyUp(t *testing.T) {
	g := New(t.TempDir())
	subs := map[string]chan []byte{}
	for i, id := range []string{"a", "b", "c", "d"} {
		subs[id] = g.Subscribe(id)
		g.JoinAs(id, strings.ToUpper(id), fmt.Sprintf("#00000%d", i), "", g.key, i/2)
	}
	g.Act("a", "config", "mode", "skala")
	g.Act("a", "start", "", "")
	g.Act("a", "answer", "", "50")
	g.Act("b", "answer", "", "50")
	g.Unsubscribe(subs["c"])
	if g.phase != "question" {
		t.Fatal("a couple with one phone still here is waited for")
	}
	g.Unsubscribe(subs["d"]) // the second couple went home mid-round
	if g.phase != "question" {
		t.Fatal("two phones that went dark for a moment lost their answers")
	}
	at(t, time.Now().Add(voteHold))
	if g.dropped(); g.phase != "reveal" || g.pairs[0].score != 3 || g.pairs[1].score != 0 {
		t.Fatalf("the round goes on without them: phase=%s", g.phase)
	}
	all(g, "next")
	g.Unsubscribe(subs["a"])
	g.Unsubscribe(subs["b"])
	if g.phase != "question" || g.round != 2 {
		t.Fatal("with everyone gone nothing is settled")
	}
}

func TestLoneWatcherInKto(t *testing.T) {
	// someone who walks in alone during "kto" has no partner whose name the options could show
	g := started(t, "kto")
	g.Subscribe("e")
	if err := g.JoinAs("e", "Gość", "#00ffff", "", g.key, 2); err != nil {
		t.Fatal(err)
	}
	if v := string(g.view("e")); !strings.Contains(v, `"phase":"question"`) {
		t.Fatalf("watcher view: %s", v)
	}
}
