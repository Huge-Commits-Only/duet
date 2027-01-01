// Package game is the Duet game itself: the state, the modes and the rules.
// It knows nothing about HTTP; see internal/server for that.
//
// This file: the state, who is seated, and what each viewer gets to see.
package game

import (
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

type player struct {
	ID     string `json:"-"` // secret: identifies the phone, never broadcast
	Name   string `json:"name"`
	Color  string `json:"color"`
	Form   string `json:"form"` // "m" or "f": how to address the player; "" = not chosen
	Online bool   `json:"online"`
	Bot    bool   `json:"bot,omitempty"`   // a stand-in for trying the game out alone
	Ready  bool   `json:"ready,omitempty"` // reveal: tapped "Dalej"
}

// vote is a proposal to end the game; it goes through once everyone here agreed.
type vote struct {
	by  string          // id of the player who proposed it
	yes map[string]bool // ids of those who agreed, the proposer included
}

// maxPairs is how many couples can sit at one projector.
const maxPairs = 4

// pair is one couple and everything that is scored per couple.
// Arrays are indexed by the seat within the couple (0 or 1), in the order they joined.
type pair struct {
	players []*player // at most 2
	answers [2]int    // -1 = not answered yet; an option index, or 0-100 in "skala"
	texts   [2]string // the word typed in "telepatia"
	points  [2]int    // individual points, only in subjectModes
	stakes  [2]string // what the loser does for this player; secret until the envelope at the end
	matches int       // rounds that counted as a match
	score   int       // what couples are ranked by when several play
	gain    int       // points the guesser got in the round being revealed
	hit     bool      // the round being revealed counted as a match
	found   []string  // "tak": cards both said yes to in this game
	coupons [2]int    // wishes this player may claim from the partner (a penalty for skipping or passing)
	nopass  [2]bool   // "wyzwania": this player cannot pass their next truth or dare (a penalty for passing)
}

type Game struct {
	mu    sync.Mutex
	conns map[string]int         // open event streams per player id
	gone  map[string]time.Time   // when a seated phone's last stream closed: its seat waits seatHold for it
	subs  map[chan []byte]string // stream -> viewer id ("" = screen)
	memo  map[string]any         // during a broadcast: parts of the view that are the same for every phone
	to    chan []byte            // during a broadcast: the stream the view is for
	sent  map[chan []byte][2]int // per projector stream: the drawing it has, as the last stroke and its length (see sketch)
	store *store
	key   string // join code: phones need it (from the QR link) to take a seat

	saving sync.Mutex // held while files are written (see Flush); taken before mu, never under it

	// The couple the single-couple modes are about: the first one playing (in the lobby, the first one seated).
	// Embedded, so g.players, g.answers, g.points… mean that couple's.
	*pair
	pairs   [maxPairs]*pair
	playing []*pair // the couples in the current game: every complete one at the time it started

	phase        string // lobby | stake | question | reveal | end
	cfg          map[string]string
	deck         []card
	mode         string // mode of the current round; differs from cfg["mode"] only in "mix"
	cur          question
	subj         int      // seat in the spotlight this round (in every couple), -1 = none
	stmts        []string // "blef": the three statements, once the subject wrote them
	pending      *card    // "wyzwania": truth or dare not chosen yet
	strokes      [][]int  // "rysowanie": the drawing, each stroke as x,y,x,y… on a 0-1000 square
	ink          int      // numbers in strokes
	batch        string   // id of the last batch of the drawing taken (see ActAt)
	colors       []int    // "rysowanie": color of each stroke, an index into PALETTE in common.js
	guesses      []string // "rysowanie": the latest wrong guesses
	deadline     time.Time
	closing      time.Time // when the 3-2-1 ends the round with the answers as they stand; zero = someone still has to answer
	epoch        int       // bumped on every start, so a timer from an abandoned game does nothing
	round        int       // 1-based number of the current question
	rounds       int
	showList     bool              // lobby: the projector shows the saved list of mutual yeses
	showStats    bool              // lobby: the projector shows the statistics
	showProfile  bool              // lobby: the projector shows the couple's profile
	talk         []roundRec        // scored rounds of this game, for "Do pogadania" at its end
	before       *roundRec         // the current question was asked before: that round
	showLetters  bool              // lobby: the projector shows the letters just opened…
	shownLetters []letter          // …these
	botStage     map[string]string // per bot: the situation its pending move was scheduled for
	ready        map[string]bool   // ids of the players done with this screen: they set their stake, tapped "Dalej"…
	vote         *vote
	ideas        [2][]string // "stake": what each could ask for, to pick with one tap
	endStep      int         // "end": which of endSteps is on
	opened       bool        // "end": the envelope with the prize was opened
	duel         *duel       // "pojedynek": the race

	// a penalty for skipping a round or passing on a truth or dare; it is shown as a card of "wyzwania"
	kara    string     // the one shown now: kara | wybor | kupon | pas
	choices []question // "wybor": the two dares the partner picks one from
	chosen  bool       // the dare was picked by the partner as a penalty: passing on it brings no other
	noPass  bool       // the one in the spotlight cannot pass this round (the penalty "pas")
	told    string     // the secret dare judged last, for the projector to reveal
}

func New(dataDir string) *Game {
	g := &Game{
		conns: map[string]int{}, gone: map[string]time.Time{}, subs: map[chan []byte]string{}, sent: map[chan []byte][2]int{}, store: openStore(dataDir), botStage: map[string]string{},
		ready: map[string]bool{}, // a game resumed by load() skips next(), which would make it
		phase: "lobby", cfg: map[string]string{"mode": "mix", "tone": "lekko", "length": "krotka"},
	}
	for i := range g.pairs {
		g.pairs[i] = &pair{}
	}
	g.pair, g.store.flush = g.pairs[0], g.Flush
	g.store.migrate(loadQuestions(dataDir))
	g.load()
	for _, p := range g.pairs { // after a restart every phone gets the time to come back
		for _, pl := range p.players {
			g.gone[pl.ID] = clock()
		}
	}
	g.settle()                          // stopped during the 3-2-1: it starts again
	time.AfterFunc(voteHold, g.dropped) // Dalej or a vote of a phone that does not come back after the restart
	return g
}

var (
	ErrBad         = errors.New("niepoprawne dane: odśwież stronę i spróbuj jeszcze raz")
	errName        = errors.New("imię może mieć najwyżej 20 znaków")
	errInk         = errors.New("rysunek jest za duży: wyczyść go i narysuj prościej")
	ErrFull        = errors.New("ta para jest już w komplecie: wybierz inny numer pary")
	ErrNoSeat      = errors.New("wszystkie pary są już w komplecie: przy tym stole nie ma wolnego miejsca")
	ErrColor       = errors.New("ten kolor ma już ktoś inny, wybierz inny")
	ErrTaken       = errors.New("to imię gra już na innym telefonie: zamknij tam grę albo poczekaj, aż się rozłączy")
	ErrKey         = errors.New("zeskanuj kod QR z ekranu, żeby dołączyć")
	errNoQuestions = errors.New("brak pytań dla tego trybu i tonu: wybierz inny ton albo tryb")
	errAlone       = errors.New("ktoś czeka jeszcze na swoją drugą połowę: poczekajcie, aż dołączy")
	errSolo        = errors.New("ten tryb jest tylko dla jednej pary")
	errNoModes     = errors.New("w miksie nie ma żadnego trybu: dodaj rundy choć jednemu")
	errSame        = errors.New("każda odpowiedź musi być inna: popraw powtórzoną")
	colorRe        = regexp.MustCompile(`^#[0-9a-f]{6}$`)
)

const (
	maxStake = 80 // characters
	maxBluff = 60 // characters of one answer in "blef"
)

// seatHold is how long the seat of a phone that went away (screen off, lost Wi-Fi) is kept for it.
const seatHold = 2 * time.Minute

// voteHold is how long a vote or Dalej waits for a phone that went away before going on without it.
// A var so tests can keep its timer from firing while another test moves the clock.
var voteHold = 30 * time.Second

// Key is the join code phones need to take a seat; it goes into the QR link.
func (g *Game) Key() string { return g.key }

// Healthy returns the last save that failed and has not succeeded since, or nil: the health check
// turns red and the projector says so before the evening is lost.
func (g *Game) Healthy() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.store.failed()
}

// find returns the couple a phone belongs to and its seat there, or nil.
func (g *Game) find(id string) (*pair, int) {
	for _, p := range g.pairs {
		for i, pl := range p.players {
			if id != "" && pl.ID == id {
				return p, i
			}
		}
	}
	return nil, -1
}

func (g *Game) seat(id string) int {
	_, i := g.find(id)
	return i
}

// seated is the couples with at least one player, in order.
func (g *Game) seated() []*pair {
	var out []*pair
	for _, p := range g.pairs {
		if len(p.players) > 0 {
			out = append(out, p)
		}
	}
	return out
}

// here reports whether a player's phone is connected (a bot always is).
func (g *Game) here(pl *player) bool { return pl.Bot || g.conns[pl.ID] > 0 }

// live is the seated couples with at least one player here. Couples whose phones are all
// gone (guests who left) keep their seats but neither play nor block anyone.
func (g *Game) live() []*pair {
	var out []*pair
	for _, p := range g.seated() {
		if slices.ContainsFunc(p.players, g.here) {
			out = append(out, p)
		}
	}
	return out
}

// home reports whether only the household sits at the table: couple 1 is here and nobody else is.
// The saved list, statistics and backup are theirs alone.
func (g *Game) home() bool {
	live := g.live()
	return len(live) == 1 && live[0] == g.pairs[0]
}

// multi reports whether several couples are in play (in the lobby: here to play).
func (g *Game) multi() bool {
	if g.phase == "lobby" {
		return len(g.live()) > 1
	}
	return len(g.playing) > 1
}

// lead points the embedded couple at the one the single-couple code should talk about.
func (g *Game) lead() {
	switch {
	case g.phase != "lobby" && slices.Contains(g.playing, g.pair):
		// in a game next() decides: the couple whose turn it is, or the first one
	case g.phase != "lobby" && len(g.playing) > 0:
		g.pair = g.playing[0]
	case len(g.live()) > 0:
		g.pair = g.live()[0]
	case len(g.seated()) > 0:
		g.pair = g.seated()[0]
	default:
		g.pair = g.pairs[0]
	}
}

// viewPair is one couple as shown in the lobby and in the ranking.
type viewPair struct {
	N       int      `json:"n"` // 1-based number picked when joining
	Players []player `json:"players"`
	Score   int      `json:"score"`
	Done    bool     `json:"done"`             // both answered this round
	Hit     bool     `json:"hit"`              // reveal: this round counted
	Gain    int      `json:"gain"`             // reveal: points for this round
	Detail  string   `json:"detail,omitempty"` // reveal: what they answered
}

// viewVote is a vote to end the game as the pages show it.
type viewVote struct {
	By      string   `json:"by"`      // who proposed it
	Agreed  bool     `json:"agreed"`  // the viewer already said yes
	Waiting []string `json:"waiting"` // who still has to agree
}

func (g *Game) viewPlayers(p *pair) []player {
	out := []player{}
	for _, pl := range p.players {
		c := *pl
		c.Online, c.Ready = g.here(pl), g.ready[pl.ID]
		out = append(out, c)
	}
	return out
}

// snapshot is everything one viewer gets in each update.
type snapshot struct {
	Phase      string            `json:"phase"`
	Players    []player          `json:"players"`
	Me         int               `json:"me"`
	Pair       int               `json:"pair"`             // number of the viewer's couple, 1-based
	Pairs      []viewPair        `json:"pairs"`            // every couple seated (lobby) or playing
	Multi      bool              `json:"multi"`            // several couples
	Active     int               `json:"active,omitempty"` // several couples taking turns: the number of the one playing now
	Solo       []string          `json:"solo,omitempty"`
	Cfg        map[string]string `json:"cfg"`
	Menu       map[string][]opt  `json:"menu"`
	Round      int               `json:"round"`
	Step       string            `json:"step"` // echoed back with every action, so a late tap cannot land on the next screen
	Rounds     int               `json:"rounds"`
	Matches    int               `json:"matches"`
	Mode       string            `json:"mode"` // mode of the current round
	Rule       string            `json:"rule,omitempty"`
	Key        string            `json:"key,omitempty"`     // join code, only for the projector
	Unsaved    bool              `json:"unsaved,omitempty"` // the projector: a save failed (full or read-only card)
	Scored     bool              `json:"scored"`            // this game gives individual points and rewards
	Subject    int               `json:"subject"`           // seat the question is about, -1 = both
	Points     [2]int            `json:"points"`
	Gain       int               `json:"gain"`
	Hit        bool              `json:"hit"`
	ListLen    int               `json:"listLen"`              // saved mutual yeses
	List       []yesItem         `json:"list,omitempty"`       // only while shown on the projector
	HasStats   bool              `json:"hasStats"`             // at least one game was recorded
	Stats      *stats            `json:"stats,omitempty"`      // only while shown on the projector
	HasProfile bool              `json:"hasProfile"`           // at least one round was counted
	Profile    *profile          `json:"profile,omitempty"`    // only while shown on the projector
	Talk       []string          `json:"talk,omitempty"`       // at the end: questions to talk about, where the answers differed most
	Before     *viewBefore       `json:"before,omitempty"`     // a question asked again: what the two said then (the projector shows it in the reveal)
	LettersDue int               `json:"lettersDue,omitempty"` // lobby: letters from the time capsule waiting to be opened
	Letters    []viewLetter      `json:"letters,omitempty"`    // shown on the projector: just opened, or all of them at the end of an anniversary
	CanWrite   bool              `json:"canWrite,omitempty"`   // at the end: this phone may leave a letter for a year from now
	MyLetter   string            `json:"myLetter,omitempty"`
	Month      *monthView        `json:"month,omitempty"`   // lobby: the previous month, until someone moves on
	MyText     string            `json:"myText,omitempty"`  // own word in "telepatia"
	Texts      *[2]string        `json:"texts,omitempty"`   // both words, in the reveal
	Strokes    [][]int           `json:"strokes,omitempty"` // "rysowanie": sent to the projector (and once to the one drawing); from stroke From on, its first At numbers already sent
	From       int               `json:"from,omitempty"`
	At         int               `json:"at,omitempty"`
	Colors     []int             `json:"colors,omitempty"`
	Guesses    []string          `json:"guesses,omitempty"`
	Left       int64             `json:"left,omitempty"`    // ms until the round times out
	Secs       int               `json:"secs,omitempty"`    // how long that clock runs in all
	Closing    int64             `json:"closing,omitempty"` // ms until the round ends: everyone answered, and may still change it
	Picked     *int              `json:"picked,omitempty"`  // "wyzwania": what was decided, while it may still be changed (no secret: they sit together)
	Timer      string            `json:"timer,omitempty"`   // a dare with secs: "ready" until Start, "on" while it runs, "done"
	Secret     bool              `json:"secret,omitempty"`
	NoPass     bool              `json:"noPass,omitempty"`
	MaySkip    bool              `json:"maySkip,omitempty"` // this phone may skip the round, for a penalty
	Told       string            `json:"told,omitempty"`    // the projector: the secret dare just judged
	Coupons    [2]int            `json:"coupons"`
	Gear       []string          `json:"gear,omitempty"`  // lobby: the gear ticked
	Found      []string          `json:"found,omitempty"` // "tak": mutual yeses of this game (never the non-matches)
	MyStake    string            `json:"myStake"`
	Ideas      []string          `json:"ideas,omitempty"`   // "stake": what this player could ask for
	Mix        map[string]int    `json:"mix,omitempty"`     // lobby: rounds per mode in "Wieczór mix"
	MixMins    int               `json:"mixMins,omitempty"` // …and about how long they take, in minutes
	Prizes     []prize           `json:"prizes,omitempty"`  // lobby: won and not yet claimed
	End        string            `json:"end,omitempty"`     // at the end: which screen is on, see endSteps
	Sealed     bool              `json:"sealed,omitempty"`  // at the end: the prize is still in its envelope
	Duel       *viewDuel         `json:"duel,omitempty"`    // "pojedynek"
	Vote       *viewVote         `json:"vote,omitempty"`    // a proposal to end the game
	Banned     bool              `json:"banned,omitempty"`  // the current question will not come back
	Q          *viewQ            `json:"q,omitempty"`
	Answered   *[2]bool          `json:"answered,omitempty"`
	MyAnswer   *int              `json:"myAnswer,omitempty"`
	Answers    *[2]int           `json:"answers,omitempty"`
	Winner     *int              `json:"winner,omitempty"` // at the end; -1 = draw
	Stakes     *[2]string        `json:"stakes,omitempty"` // at the end; only the revealed ones
}

// view renders the state as seen by one viewer, so secrets (a partner's answer
// before the reveal) are only ever added for the viewer allowed to see them. Caller holds mu.
//
// Everything about "the couple" (players, me, answers, points…) is the viewer's own couple;
// the projector gets the leading one. All couples are listed in Pairs.
func (g *Game) view(id string) []byte {
	p, me := g.find(id)
	if p == nil {
		p = g.pair
	}
	multi := g.multi()
	v := snapshot{Phase: g.phase, Players: g.viewPlayers(p), Me: me, Multi: multi, Pairs: []viewPair{}, Cfg: g.cfg, Menu: menuFor(multi), Round: g.round, Step: g.step(), Rounds: g.rounds, Matches: p.matches,
		Scored: g.scored(), Subject: -1, Mode: g.cfg["mode"], Points: p.points,
		ListLen: len(g.store.yes), HasStats: len(g.store.history) > 0, HasProfile: len(g.store.rounds) > 0, Coupons: p.coupons}
	v.Pairs, v.Pair, v.Solo, v.Vote = g.pairsView(), slices.Index(g.pairs[:], p)+1, g.soloModes(multi), g.voteView(id)
	if me >= 0 && g.phase == "stake" {
		v.MyStake = p.stakes[me]
	}
	if g.phase == "question" || g.phase == "reveal" {
		v.Mode, v.Banned, v.Before = g.mode, g.onCard() && g.store.banned[g.cur.id(g.mode)], g.beforeView(p)
		if v.Before != nil && g.phase == "question" { // the old answers only come out with the new ones
			v.Before.Said = [2]string{}
		}
	}
	if id == "" {
		v.Key, v.Unsaved, v.Told = g.key, g.store.failed() != nil, g.told
	}
	// the one drawing gets it once per stream too: a reloaded phone paints its pad again
	if _, seen := g.sent[g.to]; g.mode == "rysowanie" && (g.phase == "question" || g.phase == "reveal") && (id == "" || !seen && p == g.pair && me == g.subj) {
		v.Strokes, v.Colors, v.From, v.At = g.sketch()
	}
	// With several couples the projector shows the ranking, not one couple's answers,
	// unless they take turns: then it shows the couple playing, like in a game for two.
	turn := multi && turnModes[g.mode] && (g.phase == "question" || g.phase == "reveal")
	if turn {
		v.Active = slices.Index(g.pairs[:], g.pair) + 1
	}
	own := id != "" || !multi || turn
	if g.phase != "lobby" && own {
		v.Found = p.found // in the lobby the saved list is shown only on request
	}
	g.phaseView(&v, id, p, me, own)
	b, _ := json.Marshal(v)
	return b
}

// pairsView lists the couples: seated ones in the lobby (not those whose phones are all gone), the playing ones in a game.
func (g *Game) pairsView() []viewPair {
	out, shown := []viewPair{}, g.live()
	if g.phase != "lobby" {
		shown = g.playing
	}
	for _, sp := range shown {
		vp := viewPair{N: slices.Index(g.pairs[:], sp) + 1, Players: g.viewPlayers(sp), Score: sp.score}
		switch g.phase {
		case "question":
			vp.Done = sp.answers[0] >= 0 && sp.answers[1] >= 0
		case "reveal":
			vp.Hit, vp.Gain, vp.Detail = sp.hit, sp.gain, g.detail(sp)
		}
		out = append(out, vp)
	}
	return out
}

// soloModes are the games the menu greys out while several couples sit at the table.
func (g *Game) soloModes(multi bool) []string {
	var out []string
	for _, o := range menu["mode"] {
		if multi && !multiModes[o.ID] {
			out = append(out, o.ID)
		}
	}
	return out
}

// voteView is a running vote as viewer id sees it: who proposed it, who is still missing, and whether they agreed.
func (g *Game) voteView(id string) *viewVote {
	if g.vote == nil {
		return nil
	}
	vv := &viewVote{Agreed: g.vote.yes[id], Waiting: []string{}} // with nobody here null would break the pages
	if bp, seat := g.find(g.vote.by); bp != nil {
		vv.By = bp.players[seat].Name
	}
	for _, pid := range g.present(g.playing) {
		if wp, seat := g.find(pid); !g.vote.yes[pid] {
			vv.Waiting = append(vv.Waiting, wp.players[seat].Name)
		}
	}
	return vv
}

// phaseView adds what only one phase shows. own: the viewer may see this couple's answers.
func (g *Game) phaseView(v *snapshot, id string, p *pair, me int, own bool) {
	switch g.phase {
	case "lobby":
		v.Rule, v.Mix = rules[g.cfg["mode"]], g.mixRounds()
		v.MixMins = g.minutes(v.Mix)
		if g.home() { // the household's gear and prizes, not for guests to see
			v.Gear, v.Prizes = g.store.meta.Gear, g.store.prizes
		}
		if g.home() && me >= 0 && p == g.pairs[0] { // the letter for a year from now, under "Więcej"
			v.CanWrite, v.MyLetter = true, g.store.myLetter(p.players[me].Name)
		}
		if g.showList && g.home() {
			v.List = g.store.yes
		}
		if g.showStats && g.home() {
			v.Stats = shared(g, "stats", g.store.stats)
		}
		if g.showProfile && g.home() {
			v.Profile = shared(g, "profile", func() *profile { return g.store.profile(clock()) })
		}
		if g.home() {
			v.LettersDue = len(g.store.due())
			if g.showLetters {
				v.Letters = viewLetters(g.shownLetters)
			} else if m := shared(g, "month", g.store.month); m != nil && m.Key != g.store.meta.MonthShown && !g.showList && !g.showStats && !g.showProfile {
				v.Month = m
			}
		}
	case "stake":
		if me >= 0 && p == g.pair {
			v.Ideas = g.ideas[me]
		}
	case "question":
		v.Q, v.Subject, v.Guesses = g.viewQ(p, me), g.subject(), g.guesses
		if !g.deadline.IsZero() {
			v.Left = max(0, time.Until(g.deadline).Milliseconds())
		}
		if g.mode == "rysowanie" {
			v.Secs = int(drawTime.Seconds())
		}
		if !g.closing.IsZero() {
			v.Closing = max(1, time.Until(g.closing).Milliseconds())
			if g.mode == "wyzwania" {
				v.Picked = new(max(g.answers[0], g.answers[1]))
			}
		}
		if g.duel != nil {
			v.Duel, v.Secs = g.viewDuel(id), g.duel.secs()
		}
		if g.timed() {
			v.Timer, v.Secs = "ready", g.cur.Secs
			if !g.deadline.IsZero() {
				v.Timer = map[bool]string{true: "on", false: "done"}[v.Left > 0]
			}
		}
		v.Secret, v.NoPass, v.MaySkip = g.mode == "wyzwania" && g.pending == nil && g.kara == "" && g.cur.Secret, g.noPass, me >= 0 && g.maySkip(p)
		v.Answered = &[2]bool{p.answers[0] >= 0, p.answers[1] >= 0}
		if me >= 0 && p.answers[me] >= 0 {
			v.MyAnswer, v.MyText = &p.answers[me], p.texts[me]
		}
	case "reveal":
		v.Q, v.Subject = g.viewQ(p, me), g.subject()
		if g.duel != nil {
			v.Duel = g.viewDuel(id)
		}
		if own {
			v.Gain, v.Hit, v.Answers = p.gain, p.hit, &p.answers
			if g.mode == "telepatia" {
				v.Texts = &p.texts
			}
		}
	case "end":
		v.End, v.Rounds = g.endSteps()[g.endStep], g.counted()
		if len(g.playing) == 1 {
			v.Talk = widest(g.talk, 3)
		}
		if g.household() && me >= 0 && p == g.playing[0] {
			v.CanWrite, v.MyLetter = true, g.store.myLetter(p.players[me].Name)
		}
		if g.cfg["mode"] == "rocznica" && g.household() {
			v.Letters = viewLetters(g.store.opened())
		}
		if v.Scored { // nobody wins a game without points, so there is nothing to reward
			v.Winner, v.Stakes = rewards(p)
			if v.Sealed = g.sealed(); v.Sealed {
				v.Stakes = nil
			}
		}
	}
}

// scored reports whether this game gives points, so somebody wins it and there is a prize. Points are between the
// two of a couple, so only when one couple plays.
func (g *Game) scored() bool {
	return g.phase != "lobby" && len(g.playing) == 1 && slices.ContainsFunc(g.deck, func(c card) bool {
		return c.q.Kind != "final" && (subjectModes[c.mode] || c.mode == "pojedynek")
	})
}

// counted is how many rounds of the game have something to agree on: not a duel, nor the finale for both.
func (g *Game) counted() int {
	n := 0
	for _, c := range g.deck {
		if c.mode != "pojedynek" && c.q.Kind != "final" {
			n++
		}
	}
	return n
}

// endSteps are the screens at the end of a game, one after the other: who won and what they get, how well the
// answers matched, what to talk about, and what next. One with nothing to show is left out. The list must not change
// while the phones come and go: endStep is a place in it.
func (g *Game) endSteps() []string {
	var out []string
	if g.scored() || len(g.playing) > 1 {
		out = append(out, "wygrana")
	}
	if len(g.playing) == 1 && g.cfg["mode"] != "rozmowy" && g.counted() > 0 {
		out = append(out, "zgodnosc")
	}
	if len(g.playing) == 1 && len(widest(g.talk, 3)) > 0 || g.cfg["mode"] == "rocznica" && len(g.store.opened()) > 0 {
		out = append(out, "pogadanie")
	}
	return append(out, "koniec")
}

// sealed reports whether the prize of the winner (or of both, after a draw) still waits in its envelope.
func (g *Game) sealed() bool {
	if g.opened || !g.scored() {
		return false
	}
	_, st := rewards(g.playing[0])
	return *st != [2]string{}
}

// rewards is the winner (-1 = draw) and the stakes revealed: a draw reveals both, otherwise only the winner's.
func rewards(p *pair) (*int, *[2]string) {
	w, st := -1, p.stakes
	if p.points[0] != p.points[1] {
		w = 0
		if p.points[1] > p.points[0] {
			w = 1
		}
		st[1-w] = ""
	}
	return &w, &st
}

// broadcast sends everyone a fresh snapshot. Caller holds mu.
func (g *Game) broadcast() {
	if g.multi() && g.cfg["tone"] == "ostro" { // Ostro is for one couple: another one at the table brings the evening down a notch
		g.cfg["tone"] = "pikantnie"
	}
	g.memo = map[string]any{}
	defer func() { g.memo, g.to = nil, nil }()
	for ch, id := range g.subs {
		select { // snapshots are complete, so a stale unread one can be dropped
		case <-ch:
			delete(g.sent, ch) // …but for the drawing, which then goes out whole
		default:
		}
		g.to = ch
		ch <- g.view(id)
	}
}

// sketch is the drawing for the projector on stream g.to: only what came since its last update, as the
// whole of it every 120 ms grew with the square of its size. A new stream, or one after an undo, gets all of it.
func (g *Game) sketch() (strokes [][]int, colors []int, from, at int) {
	pos, ok := g.sent[g.to]
	if n := len(g.strokes); g.to != nil && n > 0 {
		g.sent[g.to] = [2]int{n - 1, len(g.strokes[n-1])}
	} else if g.to != nil {
		g.sent[g.to] = [2]int{}
	}
	if !ok || pos[0] >= len(g.strokes) {
		return g.strokes, g.colors, 0, 0
	}
	return append([][]int{g.strokes[pos[0]][pos[1]:]}, g.strokes[pos[0]+1:]...), g.colors[pos[0]:], pos[0], pos[1]
}

// shared works out a part of the view once per broadcast: the couple's profile and statistics
// are the same for every phone, and adding up the whole history for each one shows on a Pi.
func shared[T any](g *Game, key string, f func() T) T {
	if v, ok := g.memo[key].(T); ok {
		return v
	}
	v := f()
	if g.memo != nil {
		g.memo[key] = v
	}
	return v
}

// leave takes the player in seat i out of the couple.
func (p *pair) leave(i int) { p.players = slices.Delete(p.players, i, i+1) }

func (g *Game) join(id, name, color string) error { return g.JoinAs(id, name, color, "", g.key, 0) }

// JoinAs seats a phone in couple number n (0-based). A phone that is not seated yet
// needs the join code from the QR link. A phone already seated keeps its seat while a
// game is on; in the lobby it may move to another couple.
func (g *Game) JoinAs(id, name, color, form, key string, n int) error {
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) > 20 {
		return errName
	}
	if id == "" || len(id) > 64 || name == "" || strings.ContainsFunc(name, unicode.IsControl) || !colorRe.MatchString(color) ||
		form != "" && form != "m" && form != "f" || n < 0 || n >= maxPairs {
		return ErrBad
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	old, at := g.find(id)
	if key != g.key && old == nil {
		return ErrKey
	}
	target := g.pairs[n]
	// The same person on a new phone, or in the home-screen app (its storage is separate from Safari's):
	// they take back their own seat in the couple instead of finding it "full". Only from a phone that is
	// gone: a guest who reads a name off the projector must not take over a seat, and with it the backup.
	same := -1
	if old == nil {
		same = slices.IndexFunc(target.players, func(pl *player) bool { return !pl.Bot && strings.EqualFold(pl.Name, name) })
		// a screen turned off for a moment does not free the seat either: like any seat, it waits seatHold
		if same >= 0 && (g.conns[target.players[same].ID] > 0 || clock().Sub(g.gone[target.players[same].ID]) < seatHold) {
			return ErrTaken
		}
	}
	// a full couple is said before a taken color: at a full table every color is taken, and that is not the reason
	if (old == nil || old != target && g.phase == "lobby") && same < 0 && len(target.players) == 2 && g.freeSeat(target) < 0 {
		if !slices.ContainsFunc(g.pairs[:], func(p *pair) bool { return len(p.players) < 2 || g.freeSeat(p) >= 0 }) {
			return ErrNoSeat
		}
		return ErrFull
	}
	for _, p := range g.pairs {
		for i, pl := range p.players {
			if p == target && i == same {
				continue // their own old seat and color
			}
			if pl.ID != id && pl.Color == color && g.conns[pl.ID] > 0 {
				return ErrColor // the projector tells the players apart by color
			}
		}
	}
	np := &player{ID: id, Name: name, Color: color, Form: form}
	if old != nil && (old == target || g.phase != "lobby") {
		old.players[at] = np // same seat, new name, color or form
	} else if same >= 0 {
		target.players[same] = np // the seat and the secret stake stay theirs
	} else {
		slot := g.freeSeat(target)
		switch {
		case len(target.players) < 2:
			target.players = append(target.players, np)
		case slot >= 0:
			target.players[slot] = np
			target.stakes[slot] = "" // a different phone took the seat: the old secret is not theirs
		}
		if old != nil { // moved over from another couple
			old.leave(at)
		}
	}
	if g.conns[id] == 0 { // its stream opens a moment after joining: until then the seat waits as for a phone that went away
		g.gone[id] = clock()
	}
	g.lead()
	g.save()
	g.broadcast()
	return nil
}

// freeSeat is a seat of the couple another phone may take, or -1: a phone that went away a while ago
// frees its seat when the couple is complete; a bot at once: a real partner simply takes its place.
func (g *Game) freeSeat(p *pair) int {
	return slices.IndexFunc(p.players, func(pl *player) bool {
		return g.conns[pl.ID] == 0 && (pl.Bot || clock().Sub(g.gone[pl.ID]) >= seatHold)
	})
}

func (g *Game) Subscribe(id string) chan []byte {
	ch := make(chan []byte, 1)
	g.mu.Lock()
	defer g.mu.Unlock()
	g.subs[ch] = id
	if id != "" {
		g.conns[id]++
		delete(g.gone, id)
	}
	if g.phase == "end" { // a rematch does not start with whoever woke their phone first
		g.broadcast()
	} else {
		g.moved()
	}
	return ch
}

func (g *Game) Unsubscribe(ch chan []byte) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if id := g.subs[ch]; id != "" {
		if g.conns[id]--; g.conns[id] <= 0 {
			delete(g.conns, id)
			g.gone[id] = clock()
			time.AfterFunc(voteHold, g.dropped) // whatever waits for this phone by then (Dalej, a vote) goes on without it
		}
		for gid := range g.gone { // phones that lost their seat (removed, replaced) are not waited for
			if p, _ := g.find(gid); p == nil {
				delete(g.gone, gid)
			}
		}
	}
	delete(g.subs, ch)
	delete(g.sent, ch)
	g.moved()
}
