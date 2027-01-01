// "Pojedynek": a race to duelGoal points through short tasks that follow one another by themselves, with no Dalej.
package game

import (
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"
)

// duelGoal is how many points win the race.
const duelGoal = 15

// duelIdle is how many tasks in a row may pass with nobody playing before the race stops and waits for a tap.
const duelIdle = 3

// duelPace is one second of a duel. A var so tests can hold its clocks.
var duelPace = time.Second

// duelOrder is the tasks in turn, round and round:
//   - quiz: a question with four answers; 2 points for the first right one, 1 for the others
//   - szybko: two words; everyone taps their own pick and the one they expect of their partner, a point per hit
//   - refleks: a small game on the phone (see reflexes), a point for the best time
//   - wymien: name three things aloud in ten seconds, a point if whoever judges is happy; every side in turn
var duelOrder = []string{"quiz", "szybko", "refleks", "quiz", "szybko", "refleks", "wymien"}

// reflexes are the small games of "refleks": tap when the heart lights up, count the hearts, find the sign that
// differs, stop the clock at 5.00. The phones run and time them, so a slow connection costs nobody a point.
var reflexes = []string{"serce", "policz", "inny", "stoper"}

// duel is the state of the race. The sides are the two of a couple or, with several couples, the couples.
type duel struct {
	Points []int  // per side
	Task   int    // 1-based number of the task on now
	At     int    // place in duelOrder of the next kind
	Kind   string // one of duelOrder
	Game   string // "refleks": one of reflexes
	Side   int    // "wymien": the side naming the things, -1 in the other tasks
	Stage  string // start: the board with the name of the task | play | judge: "wymien", the time is up | result | pause
	Seen   []string
	Idle   int // tasks in a row nobody did anything in

	gain []int          // result: points of this task per side
	taps map[string]tap // what each phone sent in this task, by player id
	seed int            // "refleks": the same picture on every phone
	ask  []int          // "policz": the numbers to pick from; "serce": when it lights up, in ms
}

// tap is what one player did in a task: an option (-1: a false start or no result) and how long it took, in ms.
type tap struct{ val, ms int }

// sides lists who races against whom.
func (g *Game) sides() [][]*player {
	var out [][]*player
	if len(g.playing) == 1 {
		for _, pl := range g.playing[0].players {
			out = append(out, []*player{pl})
		}
		return out
	}
	for _, p := range g.playing {
		out = append(out, p.players)
	}
	return out
}

func (g *Game) startDuel() {
	g.duel = &duel{Points: make([]int, len(g.sides())), Side: -1}
	g.duelNext()
}

// duelReady reports whether the next task may start: it waits for a side whose phones just went away, and a race
// takes two.
func (g *Game) duelReady() bool {
	here, waiting := 0, false
	for _, s := range g.sides() {
		if slices.ContainsFunc(s, g.here) {
			here++
		} else {
			waiting = waiting || slices.ContainsFunc(s, g.around)
		}
	}
	return here >= 2 && !waiting
}

// duelResume goes on with a race that stopped because somebody was gone; one nobody was playing waits for a tap.
func (g *Game) duelResume() {
	if d := g.duel; d != nil && d.Stage == "pause" && d.Idle < duelIdle && g.duelReady() {
		g.duelNext()
	}
}

// duelNext starts the next task, or ends the race when somebody is over the line and in the lead.
func (g *Game) duelNext() {
	d := g.duel
	top, leaders := slices.Max(d.Points), 0
	for _, n := range d.Points {
		if n == top {
			leaders++
		}
	}
	more := d.Kind == "wymien" && d.Side+1 < len(d.Points) // everyone gets their three things before the race ends
	if top >= duelGoal && leaders == 1 && !more {
		g.endDuel(slices.Index(d.Points, top))
		return
	}
	d.taps, d.gain = map[string]tap{}, make([]int, len(d.Points))
	if d.Idle >= duelIdle || !g.duelReady() {
		d.Stage, g.deadline = "pause", time.Time{}
		return
	}
	if d.Task++; more {
		d.Side++
	} else {
		d.Side = -1
		if d.Kind = duelOrder[d.At%len(duelOrder)]; d.Kind == "wymien" && g.hasBots() { // a bot neither speaks nor listens
			d.At++
			d.Kind = duelOrder[d.At%len(duelOrder)]
		}
		if d.At++; d.Kind == "wymien" {
			d.Side = 0
		}
	}
	d.Game, d.ask, d.seed = "", nil, rand.IntN(1_000_000)
	if d.Kind == "refleks" {
		g.reflex()
	} else {
		g.duelCard()
	}
	lead := 2500 // ms to read what is coming; longer when it is new
	if what := d.Kind + d.Game; !slices.Contains(d.Seen, what) {
		d.Seen, lead = append(d.Seen, what), 4500
	}
	g.duelStage("start", lead)
}

// duelCard draws the question of a task; "szybko" borrows short ones from "Co wolisz".
func (g *Game) duelCard() {
	mode, kind := "pojedynek", g.duel.Kind
	if kind == "szybko" {
		mode, kind = "wolisz", ""
	}
	pool := slices.DeleteFunc(g.pool(mode, g.cfg["tone"], loadQuestions(g.store.dir)), func(q question) bool {
		return q.Kind != kind || len([]rune(q.A)) > 24 || len([]rune(q.B)) > 24
	})
	if len(pool) == 0 { // everything was banned, or the packs have none: the clock games need no card
		g.duel.Kind, g.duel.Side = "refleks", -1
		g.reflex()
		return
	}
	g.cur = g.pick(mode, pool, 1)[0]
	if kind == "quiz" { // in the pack the right answer comes first
		g.duel.seed = rand.IntN(4)
		opts := slices.Clone(g.cur.Options)
		opts[0], opts[g.duel.seed] = opts[g.duel.seed], opts[0]
		g.cur.Options = opts
	}
	g.used()
}

// reflex picks the next of the small games: all of them come up before one comes back.
func (g *Game) reflex() {
	d, n := g.duel, 0
	for _, s := range d.Seen {
		if strings.HasPrefix(s, "refleks") {
			n++
		}
	}
	fresh := slices.DeleteFunc(slices.Clone(reflexes), func(r string) bool { return slices.Contains(d.Seen, "refleks"+r) })
	if d.Game = reflexes[rand.IntN(len(reflexes))]; n < len(reflexes) {
		d.Game = fresh[rand.IntN(len(fresh))]
	}
	switch d.Game {
	case "serce":
		d.ask = []int{1500 + rand.IntN(3500)}
	case "policz":
		n := 5 + rand.IntN(8)
		first := n - rand.IntN(4)
		d.ask = []int{n, first, first + 1, first + 2, first + 3} // how many there are, and the four numbers to pick from
	}
}

// duelSecs is how long a task runs, in seconds.
func (d *duel) secs() int {
	switch {
	case d.Stage == "judge":
		return 8
	case d.Kind == "szybko":
		return 8
	case d.Kind == "refleks":
		return 12
	}
	return 10
}

// duelStage moves the race on to a stage that lasts ms thousandths of duelPace.
func (g *Game) duelStage(stage string, ms int) {
	d := time.Duration(ms) * duelPace / 1000
	g.duel.Stage, g.deadline = stage, time.Now().Add(d)
	end := g.deadline
	time.AfterFunc(d, func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		if g.duel != nil && g.phase == "question" && g.deadline.Equal(end) { // still this very stage
			g.duelOn()
			g.botsThink()
			g.save()
			g.broadcast()
		}
	})
}

// duelOn ends the stage that is on and starts the one after it.
func (g *Game) duelOn() {
	switch d := g.duel; {
	case d.Stage == "start":
		g.duelStage("play", d.secs()*1000)
	case d.Stage == "play" && d.Kind == "wymien":
		g.duelStage("judge", d.secs()*1000)
	case d.Stage == "play", d.Stage == "judge":
		g.duelScore()
		g.duelStage("result", 3200)
	case d.Stage == "result":
		g.duelNext()
	}
}

// side is the index of the side a player races for.
func (g *Game) side(id string) int {
	return slices.IndexFunc(g.sides(), func(s []*player) bool {
		return slices.ContainsFunc(s, func(pl *player) bool { return pl.ID == id })
	})
}

// judge is the side that says whether the three things were right: the next one that is here.
func (g *Game) judge() int {
	sides := g.sides()
	for i := 1; i < len(sides); i++ {
		if j := (g.duel.Side + i) % len(sides); slices.ContainsFunc(sides[j], g.here) {
			return j
		}
	}
	return (g.duel.Side + 1) % len(sides)
}

// duelTap takes what a phone sends in a task: "<option>:<ms>", in "szybko" "<own pick>:<the partner's>".
func (g *Game) duelTap(id, value string) error {
	d, mine := g.duel, g.side(id)
	a, b, ok := strings.Cut(value, ":")
	val, err := strconv.Atoi(a)
	ms, err2 := strconv.Atoi(b)
	if d.Stage != "play" && d.Stage != "judge" || !ok || err != nil || err2 != nil || val < -1 || val > 3 || ms < 0 || ms > 60_000 {
		return ErrBad
	}
	_, again := d.taps[id]
	switch d.Kind {
	case "quiz":
		// with several couples the first tap of the two is the couple's answer
		if again || val < 0 || slices.ContainsFunc(g.sides()[mine], func(pl *player) bool { _, ok := d.taps[pl.ID]; return ok }) {
			return nil
		}
	case "szybko":
		if val < 0 || val > 1 || ms > 1 {
			return ErrBad
		}
	case "refleks":
		if again {
			return nil
		}
	case "wymien":
		if mine != g.judge() || val < 0 || val > 1 {
			return ErrBad
		}
	}
	d.taps[id] = tap{val, ms}
	if g.duelDone() {
		g.duelOn()
		if d.Stage == "judge" { // judged before the time was up
			g.duelOn()
		}
	}
	return nil
}

// duelDone reports whether nobody is left to answer.
func (g *Game) duelDone() bool {
	d := g.duel
	if d.Kind == "wymien" {
		return len(d.taps) > 0
	}
	for _, s := range g.sides() {
		tapped, missing := 0, 0
		for _, pl := range s {
			if _, ok := d.taps[pl.ID]; ok {
				tapped++
			} else if g.around(pl) {
				missing++
			}
		}
		if missing > 0 && (d.Kind != "quiz" || tapped == 0) {
			return false
		}
	}
	return true
}

// best is the fastest right tap of each side, in ms; -1 = none.
func (g *Game) best(right int) []int {
	var out []int
	for _, s := range g.sides() {
		b := -1
		for _, pl := range s {
			if t, ok := g.duel.taps[pl.ID]; ok && t.val == right && (b < 0 || t.ms < b) {
				b = t.ms
			}
		}
		out = append(out, b)
	}
	return out
}

// duelScore gives out the points of the task.
func (g *Game) duelScore() {
	d := g.duel
	if d.Idle++; len(d.taps) > 0 {
		d.Idle = 0
	}
	switch d.Kind {
	case "quiz", "refleks":
		right, first, second := 0, 1, 0
		if d.Kind == "quiz" {
			right, first, second = d.seed, 2, 1
		}
		times := g.best(right)
		fastest := -1
		for _, t := range times {
			if t >= 0 && (fastest < 0 || t < fastest) {
				fastest = t
			}
		}
		for i, t := range times {
			if t >= 0 {
				d.gain[i] = second
				if t == fastest {
					d.gain[i] = first
				}
			}
		}
	case "szybko":
		for _, p := range g.playing {
			for me, pl := range p.players {
				mine, ok := d.taps[pl.ID]
				theirs, ok2 := d.taps[p.players[1-me].ID]
				if ok && ok2 && mine.ms == theirs.val {
					d.gain[g.side(pl.ID)]++
				}
			}
		}
	case "wymien":
		for _, t := range d.taps { // at most one: the first tap of whoever judges
			d.gain[d.Side] = t.val
		}
	}
	for i, n := range d.gain {
		d.Points[i] += n
	}
}

// endDuel shows who won the race, until everyone taps Dalej. On its own the race is the whole game and its points
// are the score; in a mix the winner gets three.
func (g *Game) endDuel(winner int) {
	d := g.duel
	d.Kind, d.Stage, d.Side, d.taps, g.phase, g.deadline = "", "over", winner, nil, "reveal", time.Time{}
	for i, n := range d.Points {
		if g.cfg["mode"] != "pojedynek" {
			n = 0
			if i == winner {
				n = 3
			}
		}
		if len(g.playing) == 1 {
			g.playing[0].points[i] += n
		} else {
			g.playing[i].score += n
		}
	}
}

// viewDuel is the race as the pages show it.
type viewDuel struct {
	Goal  int        `json:"goal"`
	Task  int        `json:"task"`
	Kind  string     `json:"kind"`
	Game  string     `json:"game,omitempty"`
	Stage string     `json:"stage"`
	Sides []viewSide `json:"sides"`
	Mine  int        `json:"mine"`            // the viewer's side, -1 on the projector
	Side  int        `json:"side"`            // "wymien": who names the things; at the end: who won
	Judge int        `json:"judge"`           // "wymien": the side that says whether they were right
	Idle  bool       `json:"idle,omitempty"`  // pause: nobody was playing, a tap goes on
	Seed  int        `json:"seed,omitempty"`  // "refleks": the same picture on every phone
	Ask   []int      `json:"ask,omitempty"`   // "refleks": see duel.ask
	Tap   []int      `json:"tap,omitempty"`   // what the viewer sent: [option, ms]
	Right int        `json:"right,omitempty"` // result of a quiz: the right option, 1-based
}

type viewSide struct {
	Names  []string `json:"names"`
	Colors []string `json:"colors"`
	Points int      `json:"points"`
	Gain   int      `json:"gain,omitempty"`
	Done   bool     `json:"done,omitempty"` // has answered
	Away   bool     `json:"away,omitempty"` // no phone here
	Taps   [][]int  `json:"taps,omitempty"` // result: [option, ms] per player, empty = nothing sent
}

// viewDuel is the race for one viewer: what the others tapped comes out with the result. Caller holds mu.
func (g *Game) viewDuel(id string) *viewDuel {
	d := g.duel
	v := &viewDuel{Goal: duelGoal, Task: d.Task, Kind: d.Kind, Game: d.Game, Stage: d.Stage, Mine: -1, Side: d.Side, Judge: -1, Idle: d.Idle >= duelIdle}
	if d.Kind == "wymien" {
		v.Judge = g.judge()
	}
	if id != "" {
		v.Mine = g.side(id)
	}
	if t, ok := d.taps[id]; ok {
		v.Tap = []int{t.val, t.ms}
	}
	if d.Kind == "refleks" {
		v.Seed, v.Ask = d.seed, d.ask
	}
	if d.Kind == "quiz" && d.Stage == "result" {
		v.Right = d.seed + 1
	}
	for i, s := range g.sides() {
		side := viewSide{Points: d.Points[i], Away: !slices.ContainsFunc(s, g.here)}
		for _, pl := range s {
			side.Names, side.Colors = append(side.Names, pl.Name), append(side.Colors, pl.Color)
			t, ok := d.taps[pl.ID]
			side.Done = side.Done || ok
			if d.Stage == "result" {
				side.Gain = d.gain[i]
				if ok {
					side.Taps = append(side.Taps, []int{t.val, t.ms})
				} else {
					side.Taps = append(side.Taps, []int{})
				}
			}
		}
		v.Sides = append(v.Sides, side)
	}
	return v
}
