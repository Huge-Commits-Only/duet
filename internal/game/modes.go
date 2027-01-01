// The game modes: what the menu offers, how many rounds each takes, how a question is shown and scored.
package game

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

type opt struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// modeDef is everything that describes a game mode in one place. A new mode is one entry
// here plus how its question looks (viewQ), how a round is scored (score) and, when it
// does not follow the usual "both answer, then reveal" round, its own actions in do.
type modeDef struct {
	id, name string
	rule     string                // one line of rules, shown in the menu and when the mode first comes up in a game
	rounds   [3]int                // for a short, medium and long evening; slower modes get fewer
	subject  bool                  // one player is in the spotlight (alternating) and individual points are given
	multi    string                // with several couples: "all" answer at once, couples take "turns", "" = one couple only
	mix      bool                  // part of "Wieczór mix"
	valid    func(q question) bool // does a question from a pack have what this mode needs
}

var modes = []modeDef{
	{
		id: "wolisz", name: "Co wolisz",
		rule:   "Oboje wybieracie w tajemnicy jedną z dwóch opcji. Liczy się, czy wybierzecie to samo.",
		rounds: [3]int{8, 20, 36}, subject: false, multi: "all", mix: true,
		valid: func(q question) bool { return q.A != "" && q.B != "" },
	},
	{
		id: "kto", name: "Kto prędzej…",
		rule:   "Oboje wskazujecie, kogo z Was dotyczy pytanie. Liczy się, czy się zgadzacie.",
		rounds: [3]int{8, 20, 36}, subject: false, multi: "all", mix: true,
		valid: func(q question) bool { return q.Q != "" },
	},
	{
		id: "nigdy", name: "Nigdy przenigdy",
		rule:   "Oboje w tajemnicy odpowiadacie, czy Wam się zdarzyło. Ekran odsłania obie odpowiedzi.",
		rounds: [3]int{8, 20, 36}, subject: false, multi: "all", mix: true,
		valid: func(q question) bool { return q.Q != "" },
	},
	{
		id: "znasz", name: "Jak dobrze mnie znasz",
		rule:   "Jedno odpowiada o sobie, drugie zgaduje jego odpowiedź. Trafienie to punkt.",
		rounds: [3]int{8, 20, 36}, subject: true, multi: "all", mix: true,
		valid: func(q question) bool { return q.Q != "" && len(q.Options) >= 2 && len(q.Options) <= 4 },
	},
	{
		id: "skala", name: "Skala",
		rule:   "Jedno ustawia suwak od 0 do 100, drugie zgaduje. Im bliżej, tym więcej punktów.",
		rounds: [3]int{8, 20, 36}, subject: true, multi: "all", mix: true,
		valid: func(q question) bool { return q.Q != "" },
	},
	{
		id: "szacowanie", name: "Szacowanie",
		rule:   "Jedno podaje liczbę o sobie, drugie zgaduje. Im bliżej, tym więcej punktów.",
		rounds: [3]int{8, 20, 36}, subject: true, multi: "all", mix: true,
		valid: func(q question) bool { return q.Q != "" && q.Max >= 1 && q.Max <= 1000 },
	},
	{
		id: "telepatia", name: "Telepatia",
		rule:   "Wpiszcie pierwsze skojarzenie ze słowem z ekranu. Wygrywacie razem, gdy wpiszecie to samo.",
		rounds: [3]int{8, 20, 36}, subject: false, multi: "all", mix: true,
		valid: func(q question) bool { return q.Q != "" },
	},
	{
		id: "tak", name: "Wspólne TAK",
		rule:   "Odpowiadacie tak albo nie na pomysły. Ekran pokaże tylko to, na co zgodziliście się oboje.",
		rounds: [3]int{8, 20, 36}, subject: false, multi: "all", mix: true,
		valid: func(q question) bool { return q.Q != "" },
	},
	{
		id: "rozmowy", name: "Głębokie rozmowy",
		rule:   "Karty do rozmowy, od lekkich po najgłębsze. Bez punktów, po prostu rozmawiajcie.",
		rounds: [3]int{3, 9, 15}, subject: false, multi: "", mix: false,
		valid: func(q question) bool { return q.Q != "" && q.Level >= 1 && q.Level <= 3 },
	},
	{
		id: "wyzwania", name: "Wyzwania",
		rule:   "Ekran losuje pytanie albo zadanie dla jednego z Was. Partner ocenia, czy zaliczone. Za pas jest kara.",
		rounds: [3]int{6, 14, 24}, subject: true, multi: "turns", mix: true,
		valid: func(q question) bool {
			return q.Q != "" && slices.Contains([]string{"prawda", "wyzwanie", "final", "kara", "stawka"}, q.Kind)
		},
	},
	{
		id: "blef", name: "Blef",
		rule:   "Jedno odpowiada na pytanie o sobie: raz prawdą, raz zmyśleniem. Drugie zgaduje, co jest prawdą.",
		rounds: [3]int{4, 8, 12}, subject: true, multi: "turns", mix: true,
		valid: func(q question) bool { return q.Q != "" && (q.Kind == "" || q.Kind == "zdanie") },
	},
	{
		id: "rysowanie", name: "Rysowanie",
		rule:   "Jedno rysuje hasło palcem na telefonie, drugie zgaduje. Macie 60 sekund.",
		rounds: [3]int{4, 8, 12}, subject: true, multi: "turns", mix: true,
		valid: func(q question) bool { return q.Q != "" },
	},
	{
		id: "pojedynek", name: "Pojedynek",
		rule:   "Wyścig do 15 punktów bez przerw: quiz, refleks, „wymień 3” i kto kogo lepiej zna.",
		rounds: [3]int{1, 1, 1}, subject: false, multi: "all", mix: true,
		valid: func(q question) bool {
			return q.Q != "" && (q.Kind == "wymien" || q.Kind == "quiz" && len(q.Options) == 4)
		},
	},
	{
		id: "rocznica", name: "Wieczór rocznicowy",
		rule:   "Pytania z Waszej historii: te, przy których najbardziej się różniliście, i te sprzed miesięcy. Ekran pokaże, co odpowiedzieliście wtedy.",
		rounds: [3]int{8, 20, 36}, subject: false, multi: "", mix: false,
		valid: func(q question) bool { return false },
	},
	{
		id: "mix", name: "Wieczór mix",
		rule:   "Gra sama przeplata tryby i liczy wspólny wynik. Które i ile rund, ustalacie sami.",
		rounds: [3]int{8, 20, 36}, subject: false, multi: "all", mix: false,
		valid: func(q question) bool { return false },
	},
}

// The lookups the rest of the code uses, all derived from modes.
var (
	modeByID     = map[string]modeDef{}
	rules        = map[string]string{}
	subjectModes = map[string]bool{} // one player in the spotlight; individual points
	multiModes   = map[string]bool{} // playable by several couples
	turnModes    = map[string]bool{} // …one couple at a time, the others watch
	mixModes     []string            // what "Wieczór mix" interleaves, two rounds at a time

	// menu is what the phones can pick before a game; keys match Game.cfg.
	menu = map[string][]opt{
		"tone": {{"lekko", "Lekko"}, {"romantycznie", "Romantycznie"}, {"pikantnie", "Pikantnie 18+"}, {"ostro", "Ostro 18+"},
			{"rozkrecanie", "Rozkręcanie"}, {"mieszany", "Mieszany"}},
		"length": {{"krotka", "ok. 10 min"}, {"srednia", "ok. 25 min"}, {"dluga", "ok. 45 min"}},
		// gear the couple has at home, ticked in the lobby and kept in meta.json: cards that need other gear are left out
		"gear": {{"wiazanie", "Kajdanki i sznur"}, {"opaska", "Opaska na oczy"}, {"zabawki", "Wibrator i dildo"}, {"wosk", "Wosk, lód i olejek"}},
	}
)

// menuFor is the menu as offered now: Ostro is for one couple alone.
func menuFor(multi bool) map[string][]opt {
	if !multi {
		return menu
	}
	m := maps.Clone(menu)
	m["tone"] = slices.DeleteFunc(slices.Clone(m["tone"]), func(o opt) bool { return o.ID == "ostro" })
	return m
}

func init() {
	for _, m := range modes {
		modeByID[m.id], rules[m.id] = m, m.rule
		menu["mode"] = append(menu["mode"], opt{m.id, m.name})
		subjectModes[m.id], multiModes[m.id], turnModes[m.id] = m.subject, m.multi != "", m.multi == "turns"
		if m.mix {
			mixModes = append(mixModes, m.id)
		}
	}
}

// mixMax is the most rounds a mode takes in a mix; a duel is a long series already, one is plenty.
func mixMax(mode string) int {
	if mode == "pojedynek" {
		return 1
	}
	return 10
}

// evenMix is a mix with as many rounds in each mode that is on (in all of them, when none is), by the length of the evening.
func evenMix(now map[string]int, length string) map[string]int {
	n, none, out := map[string]int{"krotka": 1, "srednia": 2, "dluga": 4}[length], true, map[string]int{}
	for _, k := range now {
		none = none && k == 0
	}
	for m, k := range now {
		if k > 0 || none {
			out[m] = min(n, mixMax(m))
		}
	}
	return out
}

// mixRounds is how many rounds each mode gets in "Wieczór mix": as set in the menu and kept for the next evening,
// two each to begin with.
func (g *Game) mixRounds() map[string]int {
	out := evenMix(map[string]int{}, "srednia")
	for _, m := range mixModes {
		out[m] = min(2, mixMax(m))
		if n, ok := g.store.meta.Mix[m]; ok {
			out[m] = min(max(n, 0), mixMax(m))
		}
	}
	return out
}

// minutes is about how long a mix takes: in every mode a medium game is some 25 minutes, and a duel 5.
func (g *Game) minutes(mix map[string]int) int {
	sum := 0.0
	for m, n := range mix {
		per := 5.0
		if m != "pojedynek" {
			per = 25 / float64(modeByID[m].rounds[1])
		}
		if turnModes[m] { // every couple has its turn
			per *= float64(max(1, len(g.live())))
		}
		sum += per * float64(n)
	}
	return int(sum+4) / 5 * 5
}

func roundsOf(mode, length string) int {
	return modeByID[mode].rounds[map[string]int{"krotka": 0, "srednia": 1, "dluga": 2}[length]]
}

// drawTime is how long a "rysowanie" round lasts; the only timed mode. A var so tests can shorten it.
var drawTime = 60 * time.Second

// maxInk caps one drawing (numbers, i.e. two per point) so a stuck phone cannot grow it without bound.
const maxInk = 12000

// drawColors is how many pen colors there are, the eraser included (PALETTE in common.js).
const drawColors = 17

// viewQ is the current question in the shape the pages render: a list of options, or a 0-100 scale.
type viewQ struct {
	Kind    string   `json:"kind"` // choice | scale | text | yesno | talk | pick | dare | choose | write | finish | draw | duel
	Text    string   `json:"text"`
	Options []string `json:"options"`       // choices; the two end labels of a scale; the depth label of a talk card
	Max     int      `json:"max,omitempty"` // "szacowanie": the top of the scale (0 = the usual 0-100)
}

// p and me are the viewer's couple and seat there (-1 for the projector):
// in "rysowanie" only the one drawing may see the word before the reveal, and "kto" offers the couple's own names.
func (g *Game) viewQ(p *pair, me int) *viewQ {
	you, other := g.forms(p, me)
	q := g.cur.gendered(you, other)
	switch g.mode {
	case "rysowanie":
		if drawing := p == g.pair && me == g.subj; !drawing && g.phase != "reveal" {
			return &viewQ{"draw", "", nil, 0}
		}
		return &viewQ{"draw", q.Q, nil, 0}
	case "wolisz":
		return &viewQ{"choice", "Co wolisz?", []string{q.A, q.B}, 0}
	case "kto":
		// every couple has its own two names, so the projector lists none; nor does a lone guest who walked in mid-game
		if me < 0 && g.multi() || len(p.players) < 2 {
			return &viewQ{"choice", q.Q, nil, 0}
		}
		return &viewQ{"choice", q.Q, []string{p.players[0].Name, p.players[1].Name}, 0}
	case "znasz":
		return &viewQ{"choice", q.Q, q.Options, 0}
	case "nigdy":
		return &viewQ{"choice", q.Q, nigdyOptions, 0}
	case "szacowanie":
		return &viewQ{"scale", q.Q, []string{q.A, q.B}, q.Max}
	case "telepatia":
		return &viewQ{"text", q.Q, nil, 0}
	case "tak":
		return &viewQ{"yesno", q.Q, []string{"Tak", "Nie"}, 0}
	case "wyzwania":
		if g.pending != nil {
			return &viewQ{"pick", "Prawda czy wyzwanie?", []string{"Prawda", "Wyzwanie"}, 0}
		}
		switch g.kara {
		case "wybor": // only the partner, who picks, reads the two dares
			var opts []string
			for _, c := range g.choices {
				if p == g.pair && me == 1-g.subj {
					opts = append(opts, c.gendered(you, other).Q)
				}
			}
			return &viewQ{"choose", gender("Partner wybiera dla ciebie jedno z dwóch wyzwań.", you, other), opts, 0}
		case "kupon":
			return &viewQ{"dare", gender("Partner dostaje kupon na jedno życzenie i wykorzysta go, kiedy zechce.", you, other), []string{"Kara"}, 0}
		case "pas":
			return &viewQ{"dare", "Następna prawda albo wyzwanie bez pasa: nie odmówisz i nie pominiesz.", []string{"Kara"}, 0}
		}
		if q.Secret && (p != g.pair || me != g.subj) {
			q.Q = "Sekretne wyzwanie"
		}
		return &viewQ{"dare", q.Q, []string{map[string]string{"prawda": "Prawda", "wyzwanie": "Wyzwanie", "final": "Finał", "kara": "Kara"}[q.Kind]}, 0}
	case "blef":
		switch {
		case q.Kind == "zdanie" && g.stmts == nil:
			return &viewQ{"finish", q.Q, nil, 0}
		case q.Kind == "zdanie":
			return &viewQ{"choice", strings.TrimSuffix(q.Q, "…") + " " + g.stmts[0], []string{"Prawda", "Ściema"}, 0}
		case g.stmts == nil:
			return &viewQ{"write", q.Q, nil, 0}
		}
		return &viewQ{"choice", q.Q, g.stmts, 0}
	case "pojedynek": // the question comes out with the clock, for everyone at once
		switch {
		case g.duel == nil || !slices.Contains([]string{"play", "judge", "result"}, g.duel.Stage) || g.duel.Kind == "refleks":
			return &viewQ{"duel", "", nil, 0}
		case g.duel.Kind == "szybko":
			return &viewQ{"duel", "", []string{q.A, q.B}, 0}
		}
		return &viewQ{"duel", q.Q, q.Options, 0}
	case "rozmowy":
		return &viewQ{"talk", q.Q, []string{[]string{"Poziom 1 · Rozgrzewka", "Poziom 2 · Głębiej", "Poziom 3 · Od serca"}[q.Level-1]}, 0}
	}
	lo, hi := q.A, q.B
	if lo == "" || hi == "" {
		lo, hi = "wcale", "bardzo"
	}
	return &viewQ{"scale", q.Q, []string{lo, hi}, 0}
}

// nigdyOptions are the two answers in "Nigdy przenigdy", with no gendered verbs.
var nigdyOptions = []string{"Zdarzyło mi się", "Nigdy przenigdy"}

// subject is the seat in the spotlight this round, or -1 when both answer for themselves or the finale is for both.
func (g *Game) subject() int {
	if g.cur.Kind == "final" && g.cur.Who+g.cur.To == "" {
		return -1
	}
	return g.subj
}

func (g *Game) maxAnswer() int {
	switch g.mode {
	case "blef":
		if g.cur.Kind == "zdanie" && g.stmts != nil {
			return 1 // the truth or a bluff
		}
		return len(g.stmts) - 1 // -1 until the answers exist: nothing to pick yet
	case "skala":
		return 100
	case "szacowanie":
		return g.cur.Max
	case "znasz":
		return len(g.cur.Options) - 1
	}
	return 1
}

// score settles a round for one couple once both its answers are in.
func (g *Game) score(p *pair) {
	a, b := p.answers[0], p.answers[1]
	p.gain, p.hit = 0, false
	defer func() {
		if p.hit {
			p.matches++
		}
		// what couples are ranked by: closeness in "skala", otherwise one per match
		if g.mode == "skala" || g.mode == "szacowanie" {
			p.score += p.gain
		} else if p.hit {
			p.score++
		}
	}()
	switch g.mode {
	case "blef": // finding the truth scores for the guesser, a successful bluff for the bluffer
		if p.hit = a == b; !p.hit {
			p.points[g.subj]++
			return
		}
		p.gain = 1
	case "telepatia":
		p.hit = sameWord(p.texts[0], p.texts[1])
		return
	case "tak":
		if p.hit = a == 0 && b == 0; p.hit { // option 0 is "Tak"
			p.found = append(p.found, g.cur.Q)
			if len(g.playing) == 1 { // the saved list belongs to the couple at home, not to an evening with guests
				g.store.addYes(g.cur.Q)
			}
		}
		return
	case "skala", "szacowanie":
		d := max(a-b, b-a)
		if g.mode == "szacowanie" { // closeness relative to the range: 2 off out of 10 is far, out of 1000 spot on
			d = d * 100 / g.cur.Max
		}
		switch {
		case d <= 5:
			p.gain = 3
		case d <= 15:
			p.gain = 2
		case d <= 30:
			p.gain = 1
		}
		p.hit = d <= 15
	case "znasz":
		if p.hit = a == b; p.hit {
			p.gain = 1
		}
	default:
		p.hit = a == b
	}
	if s := g.subject(); s >= 0 {
		p.points[1-s] += p.gain
	}
}

// said is what one seat of a couple answered, as the screen puts it.
func (g *Game) said(p *pair, seat int) string {
	a := p.answers[seat]
	if a < 0 && g.mode != "telepatia" {
		return ""
	}
	switch g.mode {
	case "telepatia":
		return p.texts[seat]
	case "skala", "szacowanie":
		return strconv.Itoa(a)
	case "nigdy":
		return nigdyOptions[a]
	case "kto":
		return p.players[a].Name
	case "wolisz":
		return []string{g.cur.A, g.cur.B}[a]
	case "znasz":
		return g.cur.Options[a]
	case "tak":
		return []string{"Tak", "Nie"}[a]
	}
	return ""
}

// detail says what a couple answered, for the ranking shown when several couples play.
func (g *Game) detail(p *pair) string {
	return p.players[0].Name + ": " + g.said(p, 0) + " · " + p.players[1].Name + ": " + g.said(p, 1)
}

var diacritics = strings.NewReplacer("ą", "a", "ć", "c", "ę", "e", "ł", "l", "ń", "n", "ó", "o", "ś", "s", "ź", "z", "ż", "z")

// foldWord makes "Plaża! " and "plaza" the same answer.
func foldWord(s string) string {
	return diacritics.Replace(strings.ToLower(strings.TrimFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsPunct(r) })))
}

// sameWord reports whether two typed answers are one word, also in another form: "plaża" and "plaży",
// "kot" and "kota", but not "kot" and "kotlet". A short common start allows one letter of ending, a longer one two.
func sameWord(a, b string) bool {
	x, y := []rune(foldWord(a)), []rune(foldWord(b))
	n := 0
	for n < len(x) && n < len(y) && x[n] == y[n] {
		n++
	}
	if n == len(x) && n == len(y) {
		return n > 0 // "?" and "!" are not one word
	}
	tail := 1
	if n >= 4 {
		tail = 2
	} else if n < len(x) && !strings.ContainsRune("aeiouy", x[n]) || n < len(y) && !strings.ContainsRune("aeiouy", y[n]) {
		return false // a short start takes only a vowel ending: "lis" and "lisa", not "lis" and "list" or "kura" and "kurs"
	}
	// one may add an ending, both may change the last letter: "kwiat" and "kwiatek", not "święta" and "świece"
	return n >= 3 && max(len(x), len(y))-n <= tail && min(len(x), len(y))-n <= 1
}
