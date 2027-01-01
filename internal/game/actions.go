// Everything a phone can do during a game.
package game

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// act is every in-game action a phone can take.
func (g *Game) Act(id, act, key, value string) error { return g.ActAt("", id, act, key, value) }

// step names the screen the phones are on; it changes with every new game, round, phase, truth-or-dare pick,
// bluff written, penalty, task of a duel, screen of the end, envelope opened and timer started.
func (g *Game) step() string {
	task := ""
	if g.duel != nil {
		task = fmt.Sprint(g.duel.Task, g.duel.Stage)
	}
	return fmt.Sprint(g.epoch, ":", g.round, ":", g.phase, ":", g.pending != nil, ":", g.stmts != nil, ":", g.kara, ":", task, ":", g.endStep, ":", g.opened, ":", g.deadline.IsZero())
}

// ActAt is Act from a phone that saw the screen step; a tap meant for an earlier screen (double tap,
// both tapping at once) is dropped without an error. An empty step skips the check.
func (g *Game) ActAt(step, id, act, key, value string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if step != "" && step != g.step() {
		return nil
	}
	// a phone sends a batch of the drawing again when its answer got lost; taken twice, it would
	// draw the points twice or take back two strokes, so a batch id ("<id>|<key>") is taken once
	batch := ""
	if b, rest, ok := strings.Cut(key, "|"); ok && (act == "draw" || act == "clear" || act == "undo") {
		if b == g.batch {
			return nil
		}
		batch, key = b, rest
	}
	if err := g.do(id, act, key, value); err != nil {
		if p, _ := g.find(id); p != nil { // a rematch that could not start took back everyone's yes
			g.broadcast()
		}
		return err
	}
	if batch != "" {
		g.batch = batch
	}
	g.botsThink()
	if act != "draw" && act != "clear" && act != "undo" { // strokes are not saved, and there are many of them
		g.save()
	}
	g.broadcast()
	return nil
}

// do applies one action; people and bots go through the same rules. Caller holds mu.
func (g *Game) do(id, act, key, value string) error {
	p, me := g.find(id)
	if p == nil || g.phase != "lobby" && !slices.Contains(g.playing, p) { // seated, and not just watching a game in progress
		return ErrBad
	}
	// When couples take turns, only the one playing answers, draws or gives up; anyone may quit, refuse to, or skip (see skip).
	if g.phase == "question" && turnModes[g.mode] && p != g.pair && act != "skip" && act != "quit" && act != "no" {
		return ErrBad
	}
	// the saved list, prizes, statistics, backup and gear belong to the household (couple 1), and only with no guests around
	if (p != g.pairs[0] || !g.home()) && (slices.Contains([]string{"list", "stats", "profile", "letters", "month", "yesdone", "yesdel", "claimed"}, act) || act == "config" && key == "gear") {
		return ErrBad
	}
	switch {
	case act == "config" && key == "gear" && g.phase == "lobby":
		if !slices.ContainsFunc(menu["gear"], func(o opt) bool { return o.ID == value }) {
			return ErrBad
		}
		g.store.toggleGear(value)
	case act == "config" && key == "mix" && g.phase == "lobby": // value: "<mode>:<rounds>"
		mode, n, _ := strings.Cut(value, ":")
		rounds, err := strconv.Atoi(n)
		if err != nil || !slices.Contains(mixModes, mode) || rounds < 0 || rounds > mixMax(mode) {
			return ErrBad
		}
		g.store.setMix(map[string]int{mode: rounds})
	case act == "config" && g.phase == "lobby":
		ok := false
		for _, o := range menuFor(g.multi())[key] {
			ok = ok || o.ID == value
		}
		if !ok {
			return ErrBad
		}
		g.cfg[key] = value
		if key == "length" && g.cfg["mode"] == "mix" { // the length of a mix is its rounds: as many in every mode that is on
			g.store.setMix(evenMix(g.mixRounds(), value))
		}
	case act == "start" && g.phase == "lobby":
		if err := g.start(); err != nil {
			return err
		}
	case act == "stake" && g.phase == "stake": // "" = nothing to win for this player
		value = strings.Join(strings.Fields(value), " ")
		if utf8.RuneCountInString(value) > maxStake {
			return ErrBad
		}
		p.stakes[me], g.ready[id] = value, true
		return g.carryOut()
	case act == "bot" && g.phase == "lobby":
		if err := g.toggleBot(p); err != nil {
			return err
		}
		g.lead()
	case act == "botpair" && g.phase == "lobby":
		if err := g.toggleBotPair(); err != nil {
			return err
		}
	case act == "kick" && g.phase == "lobby":
		// someone took a seat by mistake, or left their phone behind: key is the couple's number, value the seat
		n, err := strconv.Atoi(key)
		seat, err2 := strconv.Atoi(value)
		if err != nil || err2 != nil || n < 1 || n > maxPairs || seat < 0 || seat >= len(g.pairs[n-1].players) {
			return ErrBad
		}
		// the household clears any seat; a guest only their own couple's and bots
		if kp := g.pairs[n-1]; p != g.pairs[0] && kp != p && !kp.players[seat].Bot {
			return ErrBad
		}
		g.pairs[n-1].leave(seat)
		g.lead()
	case act == "list" && g.phase == "lobby":
		g.showList, g.showStats, g.showProfile, g.showLetters = !g.showList, false, false, false
	case act == "stats" && g.phase == "lobby":
		g.showStats, g.showList, g.showProfile, g.showLetters = !g.showStats, false, false, false
	case act == "profile" && g.phase == "lobby":
		g.showProfile, g.showList, g.showStats, g.showLetters = !g.showProfile, false, false, false
	case act == "letters" && g.phase == "lobby":
		// opening is for good: the letters are marked read and stay on the projector until hidden
		if !g.showLetters {
			if g.shownLetters = g.store.openLetters(); len(g.shownLetters) == 0 {
				return ErrBad
			}
		}
		g.showLetters, g.showList, g.showStats, g.showProfile = !g.showLetters, false, false, false
	case act == "month" && g.phase == "lobby":
		if m := g.store.month(); m != nil {
			g.store.markMonth(m.Key)
		}
	case act == "letter" && (g.phase == "end" || g.phase == "lobby" && g.home()): // at the end of a game, or later from the menu
		if g.phase == "end" && (!g.household() || p != g.playing[0]) || g.phase == "lobby" && p != g.pairs[0] { // the household's own letters only
			return ErrBad
		}
		if err := g.writeLetter(p.players[me].Name, value); err != nil {
			return err
		}
	case act == "yesdone" && g.phase == "lobby":
		if !g.store.toggleYes(value) {
			return ErrBad
		}
	case act == "yesdel" && g.phase == "lobby":
		if !g.store.removeYes(value) {
			return ErrBad
		}
	case act == "claimed" && g.phase == "lobby":
		if !g.store.claim(value) {
			return ErrBad
		}
	case act == "draw" && g.phase == "question" && g.mode == "rysowanie" && me == g.subj:
		// value: "x,y,x,y…" on a 0-1000 square; key "new" or "new:<color>" starts a stroke, otherwise the last one continues
		fields := strings.Split(value, ",")
		if g.ink+len(fields) > maxInk {
			return errInk
		}
		if len(fields)%2 != 0 {
			return ErrBad
		}
		color := 0
		if c, ok := strings.CutPrefix(key, "new:"); ok {
			n, err := strconv.Atoi(c)
			if err != nil || n < 0 || n >= drawColors {
				return ErrBad
			}
			color, key = n, "new"
		}
		pts := make([]int, len(fields))
		for i, f := range fields {
			n, err := strconv.Atoi(f)
			if err != nil || n < 0 || n > 1000 {
				return ErrBad
			}
			pts[i] = n
		}
		if key == "new" || len(g.strokes) == 0 {
			g.strokes, g.colors = append(g.strokes, nil), append(g.colors, color)
		}
		last := len(g.strokes) - 1
		g.strokes[last] = append(g.strokes[last], pts...)
		g.ink += len(pts)
	case act == "clear" && g.phase == "question" && g.mode == "rysowanie" && me == g.subj:
		g.strokes, g.colors, g.ink = nil, nil, 0
		clear(g.sent) // a drawing that shrank goes out whole
	case act == "undo" && g.phase == "question" && g.mode == "rysowanie" && me == g.subj:
		if n := len(g.strokes); n > 0 {
			g.ink -= len(g.strokes[n-1])
			g.strokes, g.colors = g.strokes[:n-1], g.colors[:n-1]
			clear(g.sent)
		}
	case act == "giveup" && g.phase == "question" && g.mode == "rysowanie" && me != g.subj:
		g.endDrawing(false) // shows the word, unlike "skip"
	case act == "answer" && g.phase == "question" && g.mode == "rysowanie":
		// only the partner guesses, as often as they like until the time is up
		value = strings.TrimSpace(value)
		if n := utf8.RuneCountInString(value); me == g.subj || n < 1 || n > 30 {
			return ErrBad
		}
		right := func(w string) bool { return sameWord(w, value) }
		if !right(g.cur.Q) && !slices.ContainsFunc(g.cur.Alt, right) {
			g.guesses = append(g.guesses, value)
			g.guesses = g.guesses[max(0, len(g.guesses)-3):]
			break
		}
		g.points[me] += 2 // guessing is worth more than being understood
		g.points[g.subj]++
		g.endDrawing(true)
	case act == "timer" && g.phase == "question" && g.timed() && g.deadline.IsZero():
		// either phone starts the clock once they are ready; when it runs out the partner judges as usual
		d := time.Duration(g.cur.Secs) * time.Second
		g.deadline = time.Now().Add(d)
		epoch, round, end := g.epoch, g.round, g.deadline
		time.AfterFunc(d, func() {
			g.mu.Lock()
			defer g.mu.Unlock()
			if g.epoch == epoch && g.round == round && g.deadline.Equal(end) {
				g.broadcast() // the projector rings and the phones say the time is up
			}
		})
	case act == "answer" && g.phase == "question" && g.mode == "wyzwania":
		n, err := strconv.Atoi(value)
		if err != nil || !g.decides(me, n) {
			return ErrBad
		}
		g.answer(p, me, n, "")
	case act == "answer" && g.phase == "question" && g.mode == "pojedynek":
		return g.duelTap(id, value)
	case act == "answer" && g.phase == "question" && g.mode == "blef" && g.stmts == nil:
		if me != g.subj {
			return ErrBad
		}
		return g.bluff(key, value)
	case act == "answer" && g.phase == "question" && g.mode == "telepatia":
		value = strings.TrimSpace(value)
		if n := utf8.RuneCountInString(value); n < 1 || n > 30 {
			return ErrBad
		}
		g.answer(p, me, 0, value)
	case act == "change" && g.phase == "question" && slices.Contains([]string{"telepatia", "skala", "szacowanie"}, g.mode):
		p.answers[me], g.closing = -1, time.Time{} // typing or moving the slider takes longer than the 3-2-1: the round waits for the new answer
	case act == "answer" && g.phase == "question" && g.mode != "rozmowy":
		n, err := strconv.Atoi(value)
		if err != nil || n < 0 || n > g.maxAnswer() || g.mode == "blef" && me == g.subj { // the one bluffing already answered
			return ErrBad
		}
		g.answer(p, me, n, "")
	case act == "next" && g.duel != nil && g.duel.Stage == "pause" && g.duel.Idle >= duelIdle: // somebody is back at the table
		g.duel.Idle = 0
		g.duelNext()
	case act == "next" && (g.phase == "reveal" || g.together()),
		act == "next" && g.phase == "end" && g.endStep < len(g.endSteps())-1 && !g.sealed(),
		act == "again" && g.phase == "end" && g.endStep == len(g.endSteps())-1:
		g.ready[id] = true // everyone here moves on together, once they all saw the result or read the card
		return g.carryOut()
	case act == "open" && g.phase == "end" && g.sealed(): // the winner's tap; the partner's too, if the winner's phone is gone
		g.opened = true
	case act == "skip" && g.phase == "question":
		return g.skip(p, me)
	case act == "quit" && g.phase != "lobby" && g.phase != "end":
		// ending the game is proposed by one and goes through when everyone here agrees
		if g.vote == nil {
			g.vote = &vote{id, map[string]bool{}}
		}
		g.vote.yes[id] = true
		return g.carryOut()
	case act == "ban" && (g.phase == "question" || g.phase == "reveal") && g.onCard() && p == g.pairs[0]:
		g.store.ban(g.cur.id(g.mode)) // "nie pokazuj więcej": the household's choice, not the guests'
	case act == "no" && g.vote != nil:
		g.vote = nil
	case act == "quit" && g.phase == "end":
		g.phase = "lobby"
		g.lead()
	default:
		return ErrBad
	}
	return nil
}

// used notes the current question as asked. A game with a bot is a test: it uses nothing up.
func (g *Game) used() {
	if !g.hasBots() {
		g.store.mark(g.cur.id(g.mode))
	}
}

// onCard reports whether the round shows a card of the packs; a coupon, a lost pass and a duel are not one.
func (g *Game) onCard() bool { return g.kara != "kupon" && g.kara != "pas" && g.duel == nil }

// timed reports whether the round is a dare with a clock (secs) that the phones start.
func (g *Game) timed() bool {
	return g.mode == "wyzwania" && g.pending == nil && g.kara == "" && g.cur.Kind == "wyzwanie" && g.cur.Secs > 0
}

// bluff takes what the one bluffing wrote: the true answer and two made up, one per line, or the end of the
// sentence and whether it is the truth (key: 0) or a bluff (1). The partner then looks for the truth.
func (g *Game) bluff(key, value string) error {
	parts, truth := strings.Split(value, "\n"), 0
	for i, s := range parts {
		parts[i] = strings.Join(strings.Fields(s), " ")
		if n := utf8.RuneCountInString(parts[i]); n < 1 || n > maxBluff {
			return ErrBad
		}
	}
	if g.cur.Kind == "zdanie" {
		if len(parts) != 1 || key != "0" && key != "1" {
			return ErrBad
		}
		truth = int(key[0] - '0')
	} else {
		if len(parts) != 3 {
			return ErrBad
		}
		if a, b, c := foldWord(parts[0]), foldWord(parts[1]), foldWord(parts[2]); a == b || b == c || a == c {
			return errSame
		}
		truth = rand.IntN(3) // the true one comes first: it goes to any of the three places
		parts[0], parts[truth] = parts[truth], parts[0]
	}
	g.stmts, g.answers[g.subj] = parts, truth
	return nil
}

// maySkip reports whether couple p may skip this round: not a penalty (a dare the partner picked is one too), nor a
// duel or the finale, nor one with "no pass". All that binds the couple playing: the others only watch, and may move
// on once nobody of that couple is here.
func (g *Game) maySkip(p *pair) bool {
	if g.phase != "question" || g.duel != nil || !slices.Contains(g.playing, p) {
		return false
	}
	if turnModes[g.mode] && p != g.pair {
		return len(g.present([]*pair{g.pair})) == 0
	}
	return g.kara == "" && !g.chosen && g.cur.Kind != "final" && !g.noPass
}

// skip ends the round without points, and whoever skips gets a penalty for it, with nobody to ask.
func (g *Game) skip(p *pair, me int) error {
	if !g.maySkip(p) {
		return ErrBad
	}
	if g.pending == nil && g.onCard() { // nothing was shown yet while truth or dare is being picked
		g.used()
	}
	if turnModes[g.mode] && p != g.pair { // the couple whose turn it was went home: nobody is to blame
		g.next()
		return nil
	}
	g.punish(p, me)
	return nil
}

// punish draws the penalty of seat me of couple p for skipping a round: a penalty card or a wish coupon for the
// partner. Passing on a truth or dare may also bring a dare the partner picks or no pass next time. Only kinds
// the packs have cards for are drawn. The round goes on as a card of "wyzwania" for that couple, whatever its mode was.
func (g *Game) punish(p *pair, me int) {
	passed, tone := g.mode == "wyzwania" && p == g.pair && me == g.subj, g.cur.Tone
	g.mode, g.pair, g.subj, g.pending, g.stmts, g.before, g.noPass = "wyzwania", p, me, nil, nil, nil, false
	g.deadline, g.closing, g.ready = time.Time{}, time.Time{}, map[string]bool{}
	for _, x := range g.playing {
		x.answers, x.texts = [2]int{-1, -1}, [2]string{}
	}
	karas, dares := g.penaltyPool("kara", tone), g.penaltyPool("wyzwanie", tone)
	if len(karas) == 0 { // an own pack, or a tone with too little for friends at the table
		karas = g.penaltyPool("kara", "lekko")
	}
	kinds := []string{"kupon"}
	if len(karas) > 0 {
		kinds = append(kinds, "kara")
		if !passed { // most often something to do right now
			kinds = append(kinds, "kara", "kara")
		}
	}
	if passed {
		kinds = append(kinds, "pas")
		if len(dares) >= 2 {
			kinds = append(kinds, "wybor")
		}
	}
	switch g.kara = kinds[rand.IntN(len(kinds))]; g.kara {
	case "kara":
		g.cur = g.pick("wyzwania", karas, 1)[0]
		g.used()
	case "wybor":
		g.choices = g.pick("wyzwania", dares, 2)
	case "kupon":
		g.coupons[1-g.subj]++
	case "pas":
		g.nopass[g.subj] = true
	}
}

// penaltyPool is the cards of kind a penalty can draw for the one in the spotlight, in the tone of the card skipped.
// A secret dare is left out: the partner who picks it would read it.
func (g *Game) penaltyPool(kind, tone string) []question {
	var out []question
	for _, q := range loadQuestions(g.store.dir)["wyzwania"] {
		id := q.id("wyzwania")
		if q.Kind == kind && q.Tone == tone && !q.Secret && q.valid("wyzwania") && !g.store.banned[id] && g.hasGear(q) && g.forTable(q) &&
			q.fits([]*pair{g.pair}, g.subj) && id != g.cur.id("wyzwania") {
			out = append(out, q)
		}
	}
	return out
}

// around reports whether a player takes part right now: a dropped phone counts for voteHold more
// (a reload or a screen that went dark must not lose them their say).
func (g *Game) around(pl *player) bool {
	return g.here(pl) || clock().Sub(g.gone[pl.ID]) < voteHold
}

// present lists the ids of the people of these couples taking part right now: bots never hold anyone up.
func (g *Game) present(pairs []*pair) []string {
	var ids []string
	for _, p := range pairs {
		for _, pl := range p.players {
			if !pl.Bot && g.around(pl) {
				ids = append(ids, pl.ID)
			}
		}
	}
	return ids
}

// agreed reports whether someone said yes and nobody present in these couples is still missing.
// With nobody here nothing goes through: the round waits for the phones to come back.
func (g *Game) agreed(set map[string]bool, pairs []*pair) bool {
	here := g.present(pairs)
	return len(set) > 0 && len(here) > 0 && !slices.ContainsFunc(here, func(id string) bool { return !set[id] })
}

// dropped runs voteHold after a phone dropped out (or the server started): a phone not back by then
// no longer holds up the round, a vote or Dalej, without anyone tapping again.
func (g *Game) dropped() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.moved()
}

// moved carries a game on after a phone came or went: the one everybody waited for may be the one who left,
// and the first one back may be all it takes, as nothing goes through while nobody is here.
func (g *Game) moved() {
	if g.phase != "lobby" {
		g.settle()
		_ = g.carryOut() // a rematch that cannot start: the result of the last game stays up
		g.duelResume()
		g.botsThink()
		g.save()
	}
	g.broadcast()
}

// together reports whether the card has nothing to answer, only Dalej for everyone it is for: a talk card, a penalty, the finale.
func (g *Game) together() bool {
	return g.phase == "question" && (g.mode == "rozmowy" || g.mode == "wyzwania" && (g.cur.Kind == "final" || g.kara != "" && g.kara != "wybor"))
}

// carryOut does what everyone agreed on: the first question once the stakes are set, the next round after a reveal
// or a card without answers, the end of the game, its next screen, or the same game once more. Also called when a
// phone drops out, as the one still missing may be the one who left.
func (g *Game) carryOut() error {
	switch {
	case g.vote != nil && g.agreed(g.vote.yes, g.playing):
		g.vote, g.phase, g.duel = nil, "lobby", nil
		g.lead()
	case g.phase == "stake" && g.agreed(g.ready, g.playing):
		g.next()
	case g.phase == "reveal" && g.agreed(g.ready, g.playing), g.together() && g.agreed(g.ready, g.answering()):
		if g.onCard() {
			g.used()
		}
		g.next()
	case g.phase == "end" && g.agreed(g.ready, g.playing):
		g.ready = map[string]bool{} // if it cannot start, "Jeszcze raz" is there to tap again
		if g.endStep == len(g.endSteps())-1 {
			return g.start()
		}
		g.endStep++
	}
	return nil
}

// endDrawing closes a "rysowanie" round: guessed in time, or the clock ran out.
func (g *Game) endDrawing(guessed bool) {
	g.hit, g.gain = guessed, 0
	if guessed {
		g.gain = 2
		g.matches++
		g.pair.score++
	}
	g.used()
	g.phase = "reveal"
}

// closeDelay is the 3-2-1 before a result. The answers are in, but until it ends everyone may still change theirs:
// a slip of the finger used to be final. The pages count it down (clocks in common.js). A var so tests can skip it (0).
var closeDelay = 3 * time.Second

// answer takes an answer, also in place of an earlier one: whoever changes their mind starts the 3-2-1 anew.
func (g *Game) answer(p *pair, me, n int, text string) {
	if p.answers[me] == n && p.texts[me] == text {
		return // the other half of a double tap
	}
	if g.mode != "tak" || p.answers[me] < 0 { // in "tak" the count jumping back would give away that a yes was taken back
		g.closing = time.Time{}
	}
	p.answers[me], p.texts[me] = n, text
	g.settle()
}

// decides reports whether seat me may choose option n (of two) in a dare now: the one in the spotlight picks truth
// or dare, the partner judges it (0 = done, 1 = passed) or picks the dare that is the penalty.
func (g *Game) decides(me, n int) bool {
	switch {
	case n < 0 || n > 1:
		return false
	case g.pending != nil:
		return me == g.subj
	}
	return me != g.subj && !g.together() && (n == 0 || !g.noPass || g.kara == "wybor")
}

// settle starts the 3-2-1 once nobody is left to answer. A couple whose phones are gone
// (guests who went home) does not hold up the others; it just scores nothing.
func (g *Game) settle() {
	if g.phase != "question" || !g.closing.IsZero() || !g.decided() {
		return
	}
	if closeDelay == 0 {
		g.finish()
		return
	}
	g.closing = time.Now().Add(closeDelay)
	end := g.closing
	time.AfterFunc(closeDelay, func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		if g.phase == "question" && g.closing.Equal(end) { // nobody changed their mind, skipped the round or ended the game
			g.finish()
			g.botsThink()
			g.save()
			g.broadcast()
		}
	})
}

// answering is the couples that answer this round: when they take turns, the others only watch.
func (g *Game) answering() []*pair {
	if turnModes[g.mode] {
		return []*pair{g.pair}
	}
	return g.playing
}

// decided reports whether the round can end: at least one couple answered and nobody who still may is missing.
func (g *Game) decided() bool {
	if g.mode == "wyzwania" { // one of the two decides
		return g.answers != [2]int{-1, -1}
	}
	done := false
	for _, p := range g.answering() {
		for me, pl := range p.players {
			if p.answers[me] < 0 && g.around(pl) {
				return false
			}
		}
		done = done || p.answers[0] >= 0 && p.answers[1] >= 0
	}
	return done // nobody answered: the round waits for the phones to come back
}

// finish ends the round with the answers as they stand.
func (g *Game) finish() {
	g.closing = time.Time{}
	if g.mode == "wyzwania" {
		g.dare()
		return
	}
	for _, p := range g.answering() {
		if p.answers[0] >= 0 && p.answers[1] >= 0 {
			g.score(p)
			g.note(p)
		}
	}
	g.used()
	if g.mode == "tak" {
		g.next() // no reveal: showing a card that did not match would expose who said yes
		return
	}
	g.phase = "reveal"
}

// dare carries out what one of the two decided in "wyzwania" (see decides).
func (g *Game) dare() {
	n := max(g.answers[0], g.answers[1])
	g.answers = [2]int{-1, -1}
	switch {
	case g.pending != nil: // only the picked card is used up
		if n == 1 {
			g.cur = *g.pending.dare
		}
		g.pending = nil
		return
	case g.kara == "wybor":
		g.cur, g.kara, g.choices, g.chosen, g.deadline = g.choices[n], "", nil, true, time.Time{} // a clock of the dare passed on is not this one's
		return
	}
	told := ""
	if g.cur.Secret { // the projector reveals it once judged
		told = g.cur.gendered(g.forms(g.pair, -1)).Q
	}
	g.used()
	if n == 0 {
		g.points[g.subj]++
		g.matches++
		g.pair.score++
	}
	if n == 0 || g.chosen { // passing on the dare the partner picked brings no other penalty
		g.next()
	} else {
		g.punish(g.pair, g.subj)
	}
	g.told = told
}
