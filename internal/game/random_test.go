package game

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Random evenings: one to four couples play random games with stray taps, phones dropping out and server
// restarts in between. Whatever happens every page renders, secrets stay secret, a restart changes nothing
// on the screens and the game can be played to its end. EVENINGS=1000 plays more of them.
func TestRandomEvenings(t *testing.T) {
	evenings, _ := strconv.Atoi(os.Getenv("EVENINGS"))
	was := clock
	t.Cleanup(func() { clock, closeDelay = was, 0 })
	for i := range max(evenings, 2*maxPairs) {
		closeDelay = time.Duration(i/maxPairs%2) * time.Hour // every other table: the 3-2-1 ends when the test says so (see move)
		e := &evening{T: t, g: New(t.TempDir()), subs: map[string]chan []byte{}, now: march}
		clock = func() time.Time { return e.now }
		couples := i%maxPairs + 1
		for n := range 2 * couples {
			id := fmt.Sprint("p", n)
			e.ids = append(e.ids, id)
			e.subs[id] = e.g.Subscribe(id)
			if err := e.g.JoinAs(id, "Gracz "+id, fmt.Sprintf("#0000%02x", n), []string{"f", "m", ""}[rand.IntN(3)], e.g.key, n/2); err != nil {
				t.Fatal(err)
			}
		}
		for range 3 {
			e.play()
			e.now = e.now.AddDate(0, 2, 1) // questions come back after two months
		}
	}
}

type evening struct {
	*testing.T
	g     *Game
	ids   []string
	subs  map[string]chan []byte // phones connected now
	now   time.Time
	trail []string // what was done in this game, for the report
}

func (e *evening) fail(format string, args ...any) {
	e.Helper()
	e.Fatalf("%s\nmode %s, %s, round %d: %s\nlast steps: %s", fmt.Sprintf(format, args...), e.g.cfg["mode"], e.g.phase, e.g.round, e.g.mode, strings.Join(e.trail[max(0, len(e.trail)-12):], " · "))
}

func (e *evening) act(id, act, key, value string) error {
	err := e.g.Act(id, act, key, value)
	e.trail = append(e.trail, fmt.Sprintf("%s %s %q %q %v", id, act, key, value, err))
	return err
}

func (e *evening) see(id string) (v snapshot) {
	if err := json.Unmarshal(e.g.view(id), &v); err != nil {
		e.fail("the page of %q: %v", id, err)
	}
	return v
}

// play plays one game from the menu to its end and back.
func (e *evening) play() {
	e.trail = nil
	for _, key := range []string{"mode", "tone", "length"} {
		opts := menuFor(e.g.multi())[key]
		e.act("p0", "config", key, opts[rand.IntN(len(opts))].ID)
	}
	e.act("p0", "config", "length", []string{"krotka", "krotka", "srednia"}[rand.IntN(3)])
	for range rand.IntN(6) {
		e.act("p0", "config", "mix", fmt.Sprint(mixModes[rand.IntN(len(mixModes))], ":", rand.IntN(4)))
	}
	if err := e.act("p0", "start", "", ""); err != nil {
		if err != errSolo && err != errHistory && err != errNoModes {
			e.fail("start: %v", err)
		}
		return
	}
	for steps := 0; e.g.phase != "lobby" && (e.g.phase != "end" || e.g.endStep < len(e.g.endSteps())-1); steps++ {
		if steps > 4000 {
			e.fail("the game does not end")
		}
		switch n := rand.IntN(40); {
		case n == 0 && len(e.subs) > 1: // a phone goes dark…
			id := e.ids[rand.IntN(len(e.ids))]
			if ch := e.subs[id]; ch != nil {
				e.trail = append(e.trail, id+" drops")
				delete(e.subs, id)
				e.g.Unsubscribe(ch)
			}
		case n == 1:
			e.back() // …and comes back
		case n == 2:
			e.restart()
		case n < 6: // a stray tap
			acts := []string{"answer", "next", "no", "draw", "undo", "clear", "giveup", "timer", "start", "config", "kick", "letter", "list", "ban", "open", "claimed"}
			e.act(e.ids[rand.IntN(len(e.ids))], acts[rand.IntN(len(acts))], []string{"", "new", "1", "mode"}[rand.IntN(4)], []string{"", "0", "1", "7", "x", "1,2", "wolisz"}[rand.IntN(7)])
		default:
			if !e.move() {
				e.back()
				if !e.move() {
					e.fail("nobody has anything to tap")
				}
			}
		}
		e.secrets()
	}
	if e.back(); e.g.phase == "end" {
		e.restart()
	}
	if g := e.g; g.phase == "end" && g.scored() {
		if _, won := rewards(g.playing[0]); g.household() && *won != [2]string{} && len(g.store.prizes) == 0 {
			e.fail("the prize is not among those to claim: %q", *won)
		}
	}
	if e.g.phase == "end" {
		e.act("p0", "quit", "", "")
	}
	for _, p := range e.see("p0").Prizes {
		e.act("p0", "claimed", "", p.ID)
	}
	if left := e.g.store.prizes; e.g.home() && len(left) > 0 {
		e.fail("prizes that cannot be ticked off: %v", left)
	}
	if e.g.phase != "lobby" {
		e.fail("no way back to the menu")
	}
}

func (e *evening) back() {
	for _, id := range e.ids {
		if e.subs[id] == nil {
			e.trail = append(e.trail, id+" is back")
			e.subs[id] = e.g.Subscribe(id)
		}
	}
}

// restart stops the server and starts it again: the same pages must come back.
func (e *evening) restart() {
	if e.g.phase == "question" && e.g.duel == nil && (e.g.mode == "rysowanie" || !e.g.deadline.IsZero()) {
		return // a drawing counts as out of time and a running clock waits for Start again
	}
	e.back()
	e.g.Flush()
	old, r := e.g, New(e.g.store.dir)
	for _, id := range e.ids {
		e.subs[id] = r.Subscribe(id)
	}
	if old.duel != nil && old.phase == "question" { // a race goes on with a new task, from the same points
		if r.duel == nil || !slices.Equal(old.duel.Points, r.duel.Points) || !slices.Contains([]string{"start", "pause", "over"}, r.duel.Stage) {
			e.fail("the race after a restart: %+v, before: %+v", r.duel, old.duel)
		}
		e.g = r
		return
	}
	// what may get lost: the taps on Dalej, a vote, the drawing on its result and the note about the last secret dare; the ideas for a stake are new
	old.ready, old.vote, old.strokes, old.colors, old.told, old.ideas = r.ready, r.vote, r.strokes, r.colors, r.told, r.ideas
	old.epoch, old.deadline = r.epoch, r.deadline
	closing := r.closing
	if closing.IsZero() != old.closing.IsZero() {
		e.fail("the 3-2-1 before the restart: %v, after: %v", old.closing, closing)
	}
	old.closing, r.closing = time.Time{}, time.Time{} // the milliseconds left differ
	defer func() { r.closing = closing }()
	for _, id := range append(e.ids, "") {
		before, after := string(old.view(id)), string(r.view(id))
		for i := range min(len(before), len(after)) {
			if before[i] != after[i] {
				e.fail("a restart changed the page of %q:\n…%.300s\n…%.300s", id, before[max(0, i-40):], after[max(0, i-40):])
			}
		}
	}
	e.trail = append(e.trail, "restart")
	e.g = r
}

// move makes one sensible tap of a random phone that has one, as play.js would offer it.
func (e *evening) move() bool {
	if !e.g.closing.IsZero() && rand.IntN(3) > 0 { // the 3-2-1 is over; until then the answers below may still change
		e.trail = append(e.trail, "3-2-1")
		e.g.mu.Lock()
		defer e.g.mu.Unlock()
		e.g.finish()
		e.g.save()
		return true
	}
	clock := func() bool { // of a race; it runs whoever is there
		d := e.g.duel
		if d == nil || e.g.phase != "question" || d.Stage == "pause" {
			return false
		}
		e.trail = append(e.trail, d.Stage+" is over")
		e.g.mu.Lock()
		defer e.g.mu.Unlock()
		e.g.duelOn()
		e.g.save()
		return true
	}
	if rand.IntN(3) == 0 && clock() {
		return true
	}
	for _, i := range rand.Perm(len(e.ids)) {
		id := e.ids[i]
		if e.subs[id] == nil {
			continue
		}
		v := e.see(id)
		try := func(act, key, value string) bool {
			if err := e.act(id, act, key, value); err != nil {
				e.fail("%s cannot %s %q %q: %v", id, act, key, value, err)
			}
			return true
		}
		mine := v.Me == v.Subject
		switch {
		case v.Vote != nil && !v.Vote.Agreed:
			return try([]string{"quit", "no", "no", "no"}[rand.IntN(4)], "", "")
		case v.Phase == "stake" && (!v.Players[v.Me].Ready || rand.IntN(9) == 0):
			return try("stake", "", []string{"", "stawka " + id, "stawka " + id}[rand.IntN(3)])
		case v.Phase == "end" && v.Sealed:
			return try("open", "", "")
		case (v.Phase == "reveal" || v.Phase == "end") && !v.Players[v.Me].Ready:
			return try("next", "", "")
		case v.Vote == nil && v.Phase != "end" && rand.IntN(200) == 0:
			return try("quit", "", "")
		case v.Phase != "question" || v.Active != 0 && v.Active != v.Pair:
			continue
		case v.MaySkip && rand.IntN(30) == 0:
			return try("skip", "", "")
		}
		done := v.MyAnswer != nil && v.Closing == 0
		switch v.Q.Kind {
		case "choice", "yesno":
			if !done && (v.Mode != "blef" || !mine) {
				return try("answer", "", strconv.Itoa(rand.IntN(len(v.Q.Options))))
			}
		case "scale":
			if !done {
				return try([]string{"answer", "change"}[rand.IntN(5)/4], "", strconv.Itoa(rand.IntN(cmp.Or(v.Q.Max, 100)+1)))
			}
		case "text":
			if !done {
				return try([]string{"answer", "change"}[rand.IntN(5)/4], "", []string{"kot", "kota", "deszcz"}[rand.IntN(3)])
			}
		case "write":
			if mine {
				return try("answer", "", "raz\ndwa\ntrzy")
			}
		case "finish":
			if mine {
				return try("answer", strconv.Itoa(rand.IntN(2)), "raz")
			}
		case "duel":
			switch d := v.Duel; {
			case d.Stage == "pause" && d.Idle:
				return try("next", "", "")
			case d.Stage == "pause" || d.Stage == "start": // it goes on by itself
				return true
			case d.Stage != "play" && d.Stage != "judge" || v.Duel.Tap != nil || d.Kind == "wymien" && d.Mine != d.Judge:
				continue
			case d.Kind == "quiz":
				return try("answer", "", fmt.Sprint(rand.IntN(4), ":", rand.IntN(9000)))
			case d.Kind == "refleks":
				return try("answer", "", fmt.Sprint(rand.IntN(4)/3-1+rand.IntN(2), ":", rand.IntN(9000)))
			}
			return try("answer", "", fmt.Sprint(rand.IntN(2), ":", rand.IntN(2)))
		case "draw":
			if mine {
				return try([]string{"draw", "undo", "clear"}[rand.IntN(3)], "new:2", "1,2,3,4")
			} else if rand.IntN(6) == 0 {
				return try("giveup", "", "")
			}
			return try("answer", "", []string{"nie to", e.g.cur.Q}[rand.IntN(2)])
		case "talk":
			if !v.Players[v.Me].Ready {
				return try("next", "", "")
			}
		case "pick":
			if mine {
				return try("answer", "", strconv.Itoa(rand.IntN(2)))
			}
		case "choose":
			if !mine {
				return try("answer", "", strconv.Itoa(rand.IntN(len(v.Q.Options))))
			}
		case "dare":
			if k := v.Q.Options[0]; k == "Finał" || k == "Kara" {
				if !v.Players[v.Me].Ready {
					return try("next", "", "")
				}
				continue
			}
			if v.Timer == "ready" && rand.IntN(2) == 0 {
				return try("timer", "", "")
			}
			if !mine && (v.NoPass || rand.IntN(2) == 0) {
				return try("answer", "", "0")
			} else if !mine {
				return try("answer", "", "1")
			}
		}
	}
	return clock() // everybody who can has tapped, and the race waits only for its clock
}

// secrets checks that no page holds what its viewer may not know yet.
func (e *evening) secrets() {
	g := e.g
	for _, id := range append([]string{"", "stranger"}, e.ids...) {
		raw, v := string(g.view(id)), e.see(id)
		p, me := g.find(id)
		for _, other := range e.ids {
			if other != id && (g.phase != "end" && g.phase != "lobby" || g.phase == "end" && g.sealed()) && strings.Contains(raw, `"stawka `+other+`"`) {
				e.fail("%q reads the stake of %s", id, other)
			}
			if strings.Contains(raw, `"`+other+`"`) {
				e.fail("%q reads the secret id of %s", id, other)
			}
		}
		if (id != "") == strings.Contains(raw, `"key":"`+g.key) {
			e.fail("the join code belongs on the projector only, page of %q", id)
		}
		if g.phase != "question" {
			continue
		}
		if d := v.Duel; d != nil && d.Stage != "result" && (d.Right != 0 || slices.ContainsFunc(d.Sides, func(s viewSide) bool { return len(s.Taps) > 0 })) ||
			v.Duel != nil && (v.Duel.Stage == "start" || v.Duel.Stage == "pause") && v.Q.Text+strings.Join(v.Q.Options, "") != "" {
			e.fail("%q reads the answers or the question of a race too early", id)
		}
		if v.Answers != nil || v.Texts != nil || v.Before != nil && v.Before.Said != [2]string{} {
			e.fail("%q reads the answers before the result", id)
		}
		doer := p == g.pair && me == g.subj
		switch {
		case g.mode == "rysowanie" && !doer && v.Q.Text != "":
			e.fail("%q reads the word being drawn", id)
		case g.mode == "wyzwania" && g.pending == nil && g.kara == "" && g.cur.Secret && !doer && v.Q.Text != "Sekretne wyzwanie":
			e.fail("%q reads the secret dare", id)
		case g.kara == "wybor" && len(v.Q.Options) > 0 && (p != g.pair || me != 1-g.subj):
			e.fail("%q reads the dares the partner picks from", id)
		case v.MyAnswer != nil && *v.MyAnswer != p.answers[me]:
			e.fail("%q reads an answer that is not theirs", id)
		}
	}
}
