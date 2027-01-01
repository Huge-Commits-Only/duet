package game

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// saveDelay is how long a file waits for more changes: a tap of every phone, each written and synced
// to the card under the game's lock, held up the whole table on a Pi. A var so tests can change it.
var saveDelay = 1500 * time.Millisecond

// saved is the game as written to game.json after every change, so a restarted
// container picks the evening up where it was. Phones reconnect by their id.
type saved struct {
	Key         string // join code in the QR link
	Pairs       []savedPair
	Playing     []int // indices into Pairs
	Active      int   // index of the couple whose turn it is
	Cfg         map[string]string
	Phase       string
	Deck        []savedCard
	Mode        string
	Cur         question
	Round       int
	Rounds      int
	Subj        int
	ShowList    bool
	ShowStats   bool
	ShowProfile bool
	Pending     bool
	Kara        string // a penalty for skipping or passing, shown now
	Choices     []question
	Chosen      bool
	NoPass      bool
	Stmts       []string
	Guesses     []string
	Talk        []roundRec // for "Do pogadania" at the end
	EndStep     int
	Opened      bool
	Duel        *duel
}

type savedPair struct {
	Players []savedPlayer
	Answers [2]int
	Texts   [2]string
	Points  [2]int
	Stakes  [2]string
	Matches int
	Score   int
	Gain    int
	Hit     bool
	Found   []string
	Coupons [2]int
	Nopass  [2]bool
}

type savedPlayer struct {
	ID, Name, Color, Form string
	Bot                   bool
}

type savedCard struct {
	Mode   string
	Q      question
	Dare   *question
	Before *roundRec // a question asked again
}

// save writes the current state within saveDelay, see Flush. Caller holds mu. The drawing itself is not kept:
// a drawing round cut short by a restart simply counts as out of time.
func (g *Game) save() {
	s := saved{
		Key: g.key, Cfg: g.cfg, Phase: g.phase, Mode: g.mode, Cur: g.cur, Round: g.round, Rounds: g.rounds,
		Subj: g.subj, ShowList: g.showList, ShowStats: g.showStats, ShowProfile: g.showProfile,
		Pending: g.pending != nil, Stmts: g.stmts, Guesses: g.guesses,
		Kara: g.kara, Choices: g.choices, Chosen: g.chosen, NoPass: g.noPass, Talk: g.talk, EndStep: g.endStep, Opened: g.opened, Duel: g.duel,
	}
	for _, p := range g.pairs {
		sp := savedPair{Answers: p.answers, Texts: p.texts, Points: p.points, Stakes: p.stakes,
			Matches: p.matches, Score: p.score, Gain: p.gain, Hit: p.hit, Found: p.found, Coupons: p.coupons, Nopass: p.nopass}
		for _, pl := range p.players {
			sp.Players = append(sp.Players, savedPlayer{pl.ID, pl.Name, pl.Color, pl.Form, pl.Bot})
		}
		s.Pairs = append(s.Pairs, sp)
	}
	for _, p := range g.playing {
		s.Playing = append(s.Playing, slices.Index(g.pairs[:], p))
	}
	s.Active = slices.Index(g.pairs[:], g.pair)
	for _, c := range g.deck {
		s.Deck = append(s.Deck, savedCard{c.mode, c.q, c.dare, c.before})
	}
	g.store.write("game.json", s)
}

// Flush writes the files waiting for it now, outside the game's lock; the server calls it before it stops.
func (g *Game) Flush() {
	g.saving.Lock() // an older state must never land after a newer one
	defer g.saving.Unlock()
	g.mu.Lock()
	defer g.mu.Unlock()
	s, files, data, failed := g.store, g.store.waiting, map[string][]byte{}, g.store.failed() != nil
	s.waiting = map[string]any{}
	for name, v := range files { // all at once: the files describe the same moment
		b, err := json.Marshal(v)
		if err != nil {
			s.noted(name, err)
			continue
		}
		data[name] = b
	}
	for name, b := range data {
		g.mu.Unlock() // the card is slow: the game goes on meanwhile
		err := writeFile(filepath.Join(s.dir, name), b)
		g.mu.Lock()
		s.noted(name, err)
		if _, newer := s.waiting[name]; err != nil && !newer {
			s.write(name, files[name]) // a full card: again until there is room
		}
	}
	if failed != (s.failed() != nil) {
		g.broadcast() // the projector shows a warning, or drops it, without waiting for a tap
	}
}

// load restores what save wrote, or leaves the fresh lobby when there is nothing usable.
func (g *Game) load() {
	var s saved
	g.store.read("game.json", &s)
	if g.key = s.Key; g.key == "" {
		b := make([]byte, 3)
		_, _ = rand.Read(b) // never fails on supported platforms
		g.key = hex.EncodeToString(b)
	}
	for i, sp := range s.Pairs {
		if i >= maxPairs {
			break
		}
		p := g.pairs[i]
		for _, pl := range sp.Players[:min(2, len(sp.Players))] {
			if pl.Bot && strings.Count(pl.ID, ":") < 3 { // saved before bot ids were secret (see toggleBot)
				pl.ID += ":" + rand.Text()
			}
			p.players = append(p.players, &player{ID: pl.ID, Name: pl.Name, Color: pl.Color, Form: pl.Form, Bot: pl.Bot})
		}
		p.stakes = sp.Stakes
	}
	for k := range g.cfg { // only known options; anything else keeps its default
		for _, o := range menu[k] {
			if o.ID == s.Cfg[k] {
				g.cfg[k] = o.ID
			}
		}
	}
	defer g.lead()
	// A game in progress is only resumed when everything it needs is there.
	var playing []*pair
	for _, i := range s.Playing {
		if i >= 0 && i < maxPairs && len(g.pairs[i].players) == 2 {
			playing = append(playing, g.pairs[i])
		}
	}
	// a hand-edited or damaged file must not bring in a card the rules cannot handle (a "szacowanie" with max 0 divides by it)
	// (a coupon, a stake and a duel do not show the card: the one before it is still there)
	broken := !s.Cur.valid(s.Mode) && s.Kara != "kupon" && s.Kara != "pas" && s.Mode != "pojedynek" && s.Phase != "stake" || slices.ContainsFunc(s.Deck, func(c savedCard) bool {
		return !c.Q.valid(c.Mode) || c.Dare != nil && !c.Dare.valid(c.Mode) || c.Before != nil && (c.Before.Subj < -1 || c.Before.Subj > 1)
	}) ||
		s.Kara == "wybor" && (len(s.Choices) != 2 || slices.ContainsFunc(s.Choices, func(q question) bool { return !q.valid("wyzwania") }))
	// …nor a seat or an answer the arrays and option lists do not have
	top := (&Game{mode: s.Mode, cur: s.Cur, stmts: s.Stmts}).maxAnswer()
	broken = broken || s.Subj < -1 || s.Subj > 1 || s.Phase != "stake" && subjectModes[s.Mode] != (s.Subj >= 0) || !slices.Contains([]string{"lobby", "stake", "question", "reveal", "end"}, s.Phase) ||
		slices.ContainsFunc(s.Playing, func(i int) bool { // the others keep 0s or another game's answers
			return i >= 0 && i < len(s.Pairs) && slices.ContainsFunc(s.Pairs[i].Answers[:], func(a int) bool { return a < -1 || a > top })
		})
	if broken && s.Phase != "" && s.Phase != "lobby" {
		log.Printf("gra z game.json nie pasuje do zasad, zaczynam od menu")
	}
	if s.Phase == "" || s.Phase == "lobby" || len(playing) == 0 || len(playing) != len(s.Playing) ||
		s.Round < 1 && s.Phase != "stake" || s.Round < 0 || s.Round > len(s.Deck) || s.Rounds != len(s.Deck) || broken {
		g.showList = s.Phase == "lobby" && s.ShowList
		g.showStats = s.Phase == "lobby" && s.ShowStats
		g.showProfile = s.Phase == "lobby" && s.ShowProfile
		return
	}
	for i, sp := range s.Pairs[:min(maxPairs, len(s.Pairs))] {
		p := g.pairs[i]
		p.answers, p.texts, p.points = sp.Answers, sp.Texts, sp.Points
		p.matches, p.score, p.gain, p.hit, p.found = sp.Matches, sp.Score, sp.Gain, sp.Hit, sp.Found
		p.coupons, p.nopass = sp.Coupons, sp.Nopass
	}
	for _, c := range s.Deck {
		g.deck = append(g.deck, card{c.Mode, c.Q, c.Dare, c.Before})
	}
	g.playing = playing
	g.phase, g.mode, g.cur, g.round, g.rounds = s.Phase, s.Mode, s.Cur, s.Round, s.Rounds
	g.subj, g.talk, g.stmts, g.guesses = s.Subj, s.Talk, s.Stmts, s.Guesses
	if g.phase == "stake" {
		g.ideas = [2][]string{g.stakeIdeas(0), g.stakeIdeas(1)}
		g.lead()
		return
	}
	g.kara, g.choices, g.chosen, g.noPass = s.Kara, s.Choices, s.Chosen, s.NoPass
	if g.kara == "" && !g.chosen { // a penalty is not the question it was given for
		g.before = g.deck[g.round-1].before
	}
	g.endStep, g.opened = min(max(0, s.EndStep), len(g.endSteps())-1), s.Opened
	if s.Pending && g.deck[g.round-1].dare != nil {
		g.pending = &g.deck[g.round-1]
	}
	if s.Active >= 0 && s.Active < maxPairs && slices.Contains(playing, g.pairs[s.Active]) {
		g.pair = g.pairs[s.Active]
	}
	g.lead()
	if g.phase == "question" && g.mode == "rysowanie" {
		g.endDrawing(false)
	}
	if g.mode == "pojedynek" && g.phase != "end" { // the points stay; the task cut short gives way to a new one once the phones are back
		if g.duel = s.Duel; g.duel == nil || len(g.duel.Points) != len(g.sides()) || g.duel.Side < -1 || g.duel.Side >= len(g.duel.Points) || g.duel.At < 0 {
			g.duel, g.phase = &duel{Points: make([]int, len(g.sides())), Side: -1}, "question"
		}
		d := g.duel
		if d.Kind == "wymien" && d.Side >= 0 && d.Stage != "result" && d.Stage != "pause" {
			d.Side-- // whoever was naming three things starts over
		}
		if d.Stage = "over"; g.phase == "question" {
			d.Stage = "pause"
		}
	}
	g.botsThink() // their timers did not survive the restart
}
