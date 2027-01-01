package game

import (
	"regexp"
	"strings"
)

// The packs are written for either gender ("zrobiłeś/aś", "chciał(a)byś", "pewny/a").
// gender picks one spelling: you is the form ("m" or "f") of the player the text is
// addressed to, other the form of their partner; "" leaves that person's words as written.
//
// Almost everything addresses "you". The partner only shows up as the one asking,
// in first person: "żebym robił(a)", "gdybym leżał(a) związany/a", "powinienem/powinnam".
// (A "Gdybym" that opens a sentence in "blef" is said by the one answering.)
var (
	reAsker     = regexp.MustCompile(`(żebym|gdybym) [^,.?!]*|powinienem/powinnam`)
	reParen     = regexp.MustCompile(`(ł|sam)\(a\)`)
	reAdjective = regexp.MustCompile(`y/a($|[^\p{L}])`)
)

// "partner" in the packs is the other one of the couple. When she is addressed as "f",
// it becomes "partnerka" in the right case. "partnera" is either accusative ("pocałuj partnera")
// or genitive ("szyję partnera"); the word before it tells which.
var (
	rePartner = regexp.MustCompile(`(?:(\p{L}+) )?(nagiego )?([Pp])artner(owi|em|ze|a)?($|[^\p{L}])`)
	// words followed by the genitive: nouns the partner "owns", and a few prepositions
	genitiveBefore = map[string]bool{
		"dominacji": true, "ciężarem": true, "tyłkiem": true, "koniec": true, "palców": true, "ustami": true, "słów": true, "rozkazie": true, "słowie": true, "dyktando": true, "kutasie": true, "dźwięk": true, "twarzą": true, "fantazji": true, "zawołanie": true, "rozkazu": true, "zaskoczenie": true,
		"dla": true, "do": true, "od": true, "u": true, "bez": true,
		"dłoni": true, "majtki": true, "palec": true, "piosenki": true, "plecach": true, "sutki": true,
		"szyję": true, "ud": true, "finał": true, "ucha": true, "kolanach": true, "ramiona": true,
		"ciało": true, "ciele": true, "bieliznę": true, "włosy": true, "usta": true, "ręce": true,
		"obok": true, "wobec": true, "z": true,
		"jądrach": true, "kutasa": true, "kutasem": true, "nogami": true, "ramionach": true, "udach": true, "tempo": true, "dotykaj": true, "krocze": true, "spermę": true, "poleceń": true, "łóżku": true, "rozkazów": true, "dyspozycji": true, "słowo": true, "zęby": true, "twarzy": true, "stóp": true, "ramię": true, "przyzwoleniem": true, "masturbacja": true, "kostki": true, "kieszeni": true, "gardle": true, "bioder": true, "ubrania": true, "jęk": true, "palcami": true, "rozkazy": true, "ustach": true, "ubranie": true, "torsie": true, "brzuch": true, "tors": true, "palca": true, "koszulę": true,
		"dotyczy": true, "dotykasz": true, "dotykam": true, "dotykać": true, "dotknąć": true, "dotknij": true, "dotykania": true, "słuchać": true, "słuchamy": true, "rozbieranie": true, "czesanie": true, "podglądanie": true, "przyłapanie": true, "wstaniem": true,
		"twarz": true, "oczach": true, "widok": true, "głos": true, "głosu": true, "imię": true, "imienia": true, "zapach": true, "smak": true, "oddech": true, "uśmiech": true, "łzy": true, "jęki": true, "słowa": true, "słowach": true, "gestu": true, "gestów": true,
		"ręka": true, "ręki": true, "ręką": true, "dłoń": true, "dłonie": true, "dłonią": true, "palce": true, "palcem": true, "język": true, "językiem": true, "ust": true, "policzku": true, "szyi": true, "karku": true, "piersi": true, "sutek": true, "sutków": true, "sutkach": true,
		"brzuchu": true, "brzucha": true, "dekolt": true, "plecy": true, "stopy": true, "uda": true, "udo": true, "tyłek": true, "tyłku": true, "pośladków": true, "łechtaczkę": true, "penis": true, "wytrysk": true, "soków": true, "skórze": true, "ciała": true, "nadgarstki": true,
		"koszula": true, "koszulkę": true, "bielizna": true, "zdjęcie": true, "zdjęć": true, "piosenkę": true, "inicjały": true, "danie": true, "słodycze": true, "torbie": true, "ramieniu": true,
		"rodziną": true, "rodziny": true, "rodziców": true, "znajomych": true, "dzieciństwa": true, "dzieciństwie": true, "stronach": true, "powrotu": true, "powrocie": true, "wyjeździe": true, "wejścia": true, "spóźnienia": true,
		"miłość": true, "miłości": true, "uczuć": true, "wady": true, "stracie": true, "intuicji": true, "nastroju": true, "bałagan": true, "planów": true, "marzeniami": true, "prośby": true, "zmartwień": true, "kompleksach": true, "fantazję": true,
		"dotykiem": true, "uległość": true, "wykonaniu": true, "wiara": true, "pomoc": true, "kariery": true, "rozkaz": true, "drobiazg": true, "obecność": true, "zazdrość": true, "obietnicę": true, "wyznanie": true, "niespodzianka": true, "uwadze": true, "pamięć": true, "podziękowania": true, "czułość": true, "pytania": true,
		"wyglądzie": true, "udzie": true, "całowania": true,
	}
)

func partnerka(s string) string {
	return rePartner.ReplaceAllStringFunc(s, func(m string) string {
		g := rePartner.FindStringSubmatch(m)
		before, naked, p, ending, after := g[1], g[2], g[3], g[4], g[5]
		word := map[string]string{"": "artnerka", "owi": "artnerce", "em": "artnerką", "ze": "artnerce"}[ending]
		if ending == "a" {
			word = "artnerkę"
			if genitiveBefore[strings.ToLower(before)] {
				word = "artnerki"
			}
		}
		if naked != "" { // "nagiego partnera" is always the accusative here
			naked = "nagą "
		}
		if before != "" {
			before += " "
		}
		return before + naked + p + word + after // "Partnera" at the start of an option stays capitalized
	})
}

func gender(s, you, other string) string {
	if other == "f" && strings.Contains(s, "artner") {
		s = partnerka(s)
	}
	if !strings.ContainsAny(s, "/(") {
		return s
	}
	out, at := "", 0
	for _, m := range reAsker.FindAllStringIndex(s, -1) {
		out, at = out+spell(s[at:m[0]], you)+spell(s[m[0]:m[1]], other), m[1]
	}
	return out + spell(s[at:], you)
}

// spell picks the spelling for one person by their form.
func spell(s, form string) string {
	if form == "" {
		return s
	}
	pick := func(m, fem string) string {
		if form == "f" {
			return fem
		}
		return m
	}
	s = strings.NewReplacer(
		"mógłbyś/mogłabyś", pick("mógłbyś", "mogłabyś"),
		"powinieneś/powinnaś", pick("powinieneś", "powinnaś"),
		"powinienem/powinnam", pick("powinienem", "powinnam"),
		"nastolatek/ka", pick("nastolatek", "nastolatka"),
		// the stem changes too: "zacząłeś" but "zaczęłaś", "doszedłeś" but "doszłaś"
		"ąłeś/aś", pick("ąłeś", "ęłaś"), "ąłem/am", pick("ąłem", "ęłam"), "ął(a)", pick("ął", "ęła"),
		"szedłeś/aś", pick("szedłeś", "szłaś"), "szedłem/am", pick("szedłem", "szłam"), "szedł(a)", pick("szedł", "szła"),
		"łeś/aś", pick("łeś", "łaś"),
		"łem/am", pick("łem", "łam"), // "blef": the sentence of the one bluffing
		"ym/ą", pick("ym", "ą"),
	).Replace(s)
	s = reParen.ReplaceAllString(s, "${1}"+pick("", "a"))
	return reAdjective.ReplaceAllString(s, pick("y", "a")+"${1}")
}

// gendered returns the question with its texts spelled for the given forms.
func (q question) gendered(you, other string) question {
	q.Q, q.A, q.B = gender(q.Q, you, other), gender(q.A, you, other), gender(q.B, you, other)
	opts := make([]string, len(q.Options)) // the deck shares the original slice
	for i, o := range q.Options {
		opts[i] = gender(o, you, other)
	}
	q.Options = opts
	return q
}

// forms says how to spell the current question for one viewer:
// p is their couple and me their seat there (-1 for the projector).
func (g *Game) forms(p *pair, me int) (you, other string) {
	form := func(seat int) string {
		if seat >= 0 && seat < len(p.players) {
			return p.players[seat].Form
		}
		return ""
	}
	switch {
	case me < 0 && g.multi(): // one text on the projector for several couples
		return "", ""
	case g.subj >= 0: // the question is about one player, for everyone watching
		return form(g.subj), form(1 - g.subj)
	case me >= 0: // each phone reads it addressed to its owner
		return form(me), form(1 - me)
	case form(0) == form(1): // the projector can only pick a spelling that fits both
		return form(0), form(0)
	}
	return "", ""
}
