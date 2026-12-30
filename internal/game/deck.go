// Building the deck of rounds for a game and moving through it.
package game

import (
	"math/rand/v2"
	"slices"
	"time"
)

// card is one round of a game: a question and the mode it is played in.
type card struct {
	mode   string
	q      question
	dare   *question // "wyzwania": q is the truth, dare the task; the player picks one
	before *roundRec // a question asked again: the round when it was asked before
}

// pick takes up to want questions from pool: never asked ones first, then ones drawn from
// the older half of those asked, so a question comes back only after most of the others did.
func (g *Game) pick(mode string, pool []question, want int) []question {
	want = min(want, len(pool))
	var fresh, asked []question
	for _, q := range pool {
		if g.store.asked[q.id(mode)] == 0 {
			fresh = append(fresh, q)
		} else {
			asked = append(asked, q)
		}
	}
	shuffle := func(qs []question) { rand.Shuffle(len(qs), func(i, j int) { qs[i], qs[j] = qs[j], qs[i] }) }
	shuffle(fresh)
	if len(fresh) >= want {
		return fresh[:want]
	}
	slices.SortFunc(asked, func(a, b question) int { return g.store.asked[a.id(mode)] - g.store.asked[b.id(mode)] })
	need := want - len(fresh)
	older := asked[:max(need, len(asked)/2)] // random within, so games do not come back in the same sets
	shuffle(older)
	out := append(fresh, older[:need]...)
	shuffle(out)
	return out
}

// cards draws up to want rounds of one mode in tone ("mieszany": from every tone; "rozkrecanie": an
// equal share of each, mildest first).
func (g *Game) cards(mode, tone string, all map[string][]question, want int) []card {
	var pool []question
	seen := map[string]bool{} // the same text in two tones or packs is one question
	// shortcut: several couples in a spotlight mode share one seat in it (g.subj), so cards for a gender
	// are left out; deal them per couple if such games feel too tame.
	several := len(g.playing) > 1 && subjectModes[mode]
	for _, q := range all[mode] {
		id := q.id(mode)
		if (q.Tone == tone || tone == "mieszany" || tone == "rozkrecanie") && q.valid(mode) && !g.store.banned[id] && !seen[id] &&
			q.fits(g.playing, -1) && (!several || q.Who == "" && q.To == "") &&
			q.Kind != "final" && q.Kind != "kara" && g.hasGear(q) && (q.Tone != "ostro" || len(g.playing) <= 1) { // a finale only ends a game, a penalty follows a pass; Ostro is for one couple
			seen[id] = true
			pool = append(pool, q)
		}
	}
	if mode != "rozmowy" {
		// One round per turn: with several couples taking turns the game is that many times longer,
		// and everyone is in the spotlight equally often.
		each := 1
		if turnModes[mode] {
			each = max(1, len(g.playing))
		}
		want = min(want*each, len(pool))
		if subjectModes[mode] && want > 1 {
			want -= want % (2 * each)
		}
	}
	if tone != "rozkrecanie" {
		return g.deal(mode, pool, want)
	}
	var out []card
	for i, t := range g.tones() {
		var tp []question
		for _, q := range pool {
			if q.Tone == t {
				tp = append(tp, q)
			}
		}
		out = append(out, g.deal(mode, tp, part(want, len(g.tones()), i))...)
	}
	return out
}

// tones is what "rozkrecanie" goes through, mildest first: the tones of the menu, Ostro only for one couple.
func (g *Game) tones() []string {
	var out []string
	for _, o := range menuFor(len(g.playing) > 1)["tone"] {
		if o.ID == "rozkrecanie" {
			break
		}
		out = append(out, o.ID)
	}
	return out
}

// part is the size of share i when n is split into k shares as equal as can be.
func part(n, k, i int) int { return n*(i+1)/k - n*i/k }

// deal draws up to want cards of one mode from pool. With one couple in a spotlight mode a card for a
// gender suits only one of the two, so the seats get their cards in turn, as next() hands out the turns;
// when the next seat has none left the deal ends, and nobody plays more rounds than the other.
func (g *Game) deal(mode string, pool []question, want int) []card {
	if !subjectModes[mode] || len(g.playing) != 1 {
		return g.draw(mode, pool, want)
	}
	if t, d := len(byKind(pool, "prawda")), len(byKind(pool, "wyzwanie")); mode == "wyzwania" && min(t, d) > 0 {
		want = min(want, t, d) // a round takes a truth and a dare
	}
	var out []card
	pool = slices.Clone(pool)
	for i := range want {
		c := g.draw(mode, slices.DeleteFunc(slices.Clone(pool), func(q question) bool { return !q.fits(g.playing, i%2) }), 1)
		if len(c) == 0 {
			break
		}
		out = append(out, c[0])
		pool = slices.DeleteFunc(pool, func(q question) bool {
			return q.id(mode) == c[0].q.id(mode) || c[0].dare != nil && q.id(mode) == c[0].dare.id(mode)
		})
	}
	return out
}

// draw draws up to want cards of one mode from pool.
func (g *Game) draw(mode string, pool []question, want int) []card {
	var picked []question
	if mode == "rozmowy" { // a third of the cards per depth level, shallow first
		for level := 1; level <= 3; level++ {
			var lv []question
			for _, q := range pool {
				if q.Level == level {
					lv = append(lv, q)
				}
			}
			picked = append(picked, g.pick(mode, lv, part(want, 3, level-1))...)
		}
	} else {
		if mode == "wyzwania" { // every round offers one truth and one dare to choose from
			truths, dares := byKind(pool, "prawda"), byKind(pool, "wyzwanie")
			if n := min(want, len(truths), len(dares)); n > 0 {
				ts, ds := g.pick(mode, truths, n), g.pick(mode, dares, n)
				out := make([]card, n)
				for i := range out {
					out[i] = card{mode: mode, q: ts[i], dare: &ds[i]}
				}
				return out
			}
		}
		picked = g.pick(mode, pool, want)
	}
	out := make([]card, len(picked))
	for i, q := range picked {
		out[i] = card{mode: mode, q: q}
	}
	return out
}

// fits reports whether a card written for a gender suits every couple in pairs, with seat subj in
// the spotlight (-1: none, so either partner may be who). Someone with no form gets only cards
// that say nothing about them.
func (q question) fits(pairs []*pair, subj int) bool {
	for _, p := range pairs {
		form := func(seat int) string {
			if seat < len(p.players) {
				return p.players[seat].Form
			}
			return ""
		}
		as := func(s int) bool { return (q.Who == "" || q.Who == form(s)) && (q.To == "" || q.To == form(1-s)) }
		if subj >= 0 && !as(subj) || subj < 0 && !as(0) && !as(1) {
			return false
		}
	}
	return true
}

// hasGear reports whether the couple ticked every piece of gear the card needs; the gear is the household's,
// so with several couples no card that needs any is dealt.
func (g *Game) hasGear(q question) bool {
	return len(q.Need) == 0 || !g.multi() && !slices.ContainsFunc(q.Need, func(n string) bool { return !slices.Contains(g.store.meta.Gear, n) })
}

// fits reports whether the card suits the couples; in "wyzwania" both the truth and the dare must.
func (c card) fits(pairs []*pair, subj int) bool {
	return c.q.fits(pairs, subj) && (c.dare == nil || c.dare.fits(pairs, subj))
}

func byKind(pool []question, kind string) []question {
	var out []question
	for _, q := range pool {
		if q.Kind == kind {
			out = append(out, q)
		}
	}
	return out
}

func (g *Game) start() error {
	// Every complete couple that is here plays; a half-seated one would be left out, so it blocks the start instead.
	var playing []*pair
	for _, p := range g.live() {
		if len(p.players) < 2 {
			return errAlone
		}
		playing = append(playing, p)
	}
	if len(playing) == 0 {
		return ErrBad
	}
	if len(playing) > 1 && !multiModes[g.cfg["mode"]] {
		return errSolo
	}
	all, length := loadQuestions(g.store.dir), g.cfg["length"]
	var deck []card
	before := g.playing
	g.playing = playing // cards() sizes the deck by it; back as it was if the game does not start
	switch g.cfg["mode"] {
	case "mix":
		// Shuffled modes take turns, two rounds each, until the evening is full.
		modes := slices.Clone(mixModes)
		if len(playing) > 1 {
			modes = slices.DeleteFunc(modes, func(m string) bool { return !multiModes[m] })
		}
		rand.Shuffle(len(modes), func(i, j int) { modes[i], modes[j] = modes[j], modes[i] })
		tones := []string{g.cfg["tone"]}
		if g.cfg["tone"] == "rozkrecanie" { // each pair of rounds gets a tone in turn, so every tone has its share
			tones = g.tones()
		}
		total, share := roundsFor[length], map[[2]string]int{}
		for i := 0; i < total/2; i++ {
			share[[2]string{modes[i%len(modes)], tones[i*len(tones)/(total/2)]}] += 2
		}
		piles := map[string][]card{}
		for _, m := range modes {
			for _, t := range tones {
				piles[m] = append(piles[m], g.cards(m, t, all, share[[2]string{m, t}])...)
			}
		}
		for more := true; more; {
			more = false
			for _, m := range modes {
				n := min(2, len(piles[m]))
				deck, piles[m] = append(deck, piles[m][:n]...), piles[m][n:]
				more = more || n > 0
			}
		}
	case "rocznica":
		var err error
		if deck, err = g.anniversary(all, roundsFor[length]); err != nil {
			g.playing = before
			return err
		}
	default:
		deck = g.cards(g.cfg["mode"], g.cfg["tone"], all, roundsOf(g.cfg["mode"], length))
	}
	if g.cfg["mode"] != "rocznica" {
		deck = g.withRepeat(deck, all)
		if g.cfg["tone"] == "rozkrecanie" { // the mix and a question that came back are in any order of tones
			rank := func(c card) int { return slices.IndexFunc(menu["tone"], func(o opt) bool { return o.ID == c.q.Tone }) }
			slices.SortStableFunc(deck, func(a, b card) int { return rank(a) - rank(b) })
		}
	}
	// the last round of a hot evening for one couple: one big dare for both
	if t := g.cfg["tone"]; (t == "ostro" || t == "rozkrecanie") && len(playing) == 1 && len(deck) > 0 {
		var finals []question
		for _, q := range all["wyzwania"] {
			if q.Kind == "final" && q.valid("wyzwania") && !g.store.banned[q.id("wyzwania")] && q.fits(playing, -1) && g.hasGear(q) {
				finals = append(finals, q)
			}
		}
		if f := g.pick("wyzwania", finals, 1); len(f) > 0 {
			deck = append(deck, card{mode: "wyzwania", q: f[0]})
		}
	}
	if len(deck) == 0 {
		g.playing = before
		return errNoQuestions
	}
	for _, p := range playing {
		p.matches, p.score, p.points, p.found, p.coupons, p.nopass = 0, 0, [2]int{}, nil, [2]int{}, [2]bool{}
	}
	g.deck, g.rounds, g.round, g.showList, g.showStats, g.showProfile, g.showLetters, g.talk = deck, len(deck), 0, false, false, false, false, nil
	if m := g.store.month(); m != nil && g.home() { // the summary was there to see before the game
		g.store.markMonth(m.Key)
	}
	g.phase = "question" // before lead(): from here on the first couple playing is the leading one
	g.lead()
	g.epoch++
	g.next()
	return nil
}

func (g *Game) next() {
	g.ready, g.vote = map[string]bool{}, nil
	if g.round == g.rounds {
		g.phase = "end"
		g.store.record(g)
		return
	}
	g.mode = g.deck[g.round].mode
	g.round++
	for _, p := range g.playing {
		p.answers, p.texts = [2]int{-1, -1}, [2]string{}
	}
	g.stmts, g.subj, g.pending = nil, -1, nil
	g.kara, g.choices, g.chosen, g.noPass, g.told, g.deadline = "", nil, false, false, "", time.Time{}
	g.closing = time.Time{}
	g.strokes, g.colors, g.ink, g.guesses = nil, nil, 0, nil
	clear(g.sent)
	// Whose round it is. When couples take turns they go round the table, and the spotlight
	// moves to the other partner once everyone had a go. Counted from the earlier rounds of the
	// same kind: in the mix the other modes in between must not make the turns uneven.
	g.pair = g.playing[0]
	if subjectModes[g.mode] {
		k, n := 0, 1
		for _, c := range g.deck[:g.round-1] {
			if subjectModes[c.mode] && turnModes[c.mode] == turnModes[g.mode] {
				k++
			}
		}
		if turnModes[g.mode] {
			n = len(g.playing)
		}
		g.pair, g.subj = g.playing[k%n], k/n%2
	}
	turn := g.subj
	// a question asked again is about the same person as before, so the answers can be compared
	if g.before = g.deck[g.round-1].before; g.before != nil && g.subj >= 0 && g.before.Subj >= 0 {
		if seat := slices.IndexFunc(g.players, func(pl *player) bool { return pl.Name == g.before.Names[g.before.Subj] }); seat >= 0 {
			g.subj = seat
		}
	}
	if g.deck[g.round-1].q.Kind == "final" && !g.deck[g.round-1].fits(g.playing, g.subj) {
		g.subj = 1 - g.subj // the finale is for both: the one it is written for leads it
	}
	// A card for a gender that does not suit this turn trades places with the nearest one of the mode
	// further on that does, and with none the round is skipped. One asked before is not taken: it
	// brings its own spotlight.
	if !g.deck[g.round-1].fits(g.playing, g.subj) {
		rest := g.deck[g.round:]
		j := slices.IndexFunc(rest, func(c card) bool {
			return c.mode == g.mode && c.before == nil && c.q.Kind != "final" && c.fits(g.playing, turn)
		})
		if j < 0 {
			g.next()
			return
		}
		g.deck[g.round-1], rest[j] = rest[j], g.deck[g.round-1]
		g.subj, g.before = turn, nil
	}
	g.cur = g.deck[g.round-1].q
	if g.deck[g.round-1].dare != nil {
		g.pending = &g.deck[g.round-1]
	}
	if g.mode == "wyzwania" && g.cur.Kind != "final" && g.nopass[g.subj] { // the penalty "pas" holds for one round
		g.noPass, g.nopass[g.subj] = true, false
	}
	if g.mode == "rysowanie" {
		g.deadline = time.Now().Add(drawTime)
		epoch, round := g.epoch, g.round
		time.AfterFunc(drawTime, func() {
			g.mu.Lock()
			defer g.mu.Unlock()
			if g.epoch == epoch && g.round == round && g.phase == "question" { // still this very round
				g.endDrawing(false)
				g.save()
				g.broadcast()
			}
		})
	}
	g.phase = "question"
}
