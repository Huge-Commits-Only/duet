package game

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// Own packs are read anew for every game and never stick to the built-in ones, which are read once.
func TestOwnPacks(t *testing.T) {
	own := func(text string) string {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, "questions"), 0o755); err != nil {
			t.Fatal(err)
		}
		pack := `{"mode": "wolisz", "items": [{"tone": "lekko", "a": "` + text + `", "b": "b"}]}`
		if err := os.WriteFile(filepath.Join(dir, "questions", "moje.json"), []byte(pack), 0o644); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	n := len(loadQuestions(t.TempDir())["wolisz"])
	a, b := loadQuestions(own("pierwsza"))["wolisz"], loadQuestions(own("druga"))["wolisz"]
	if len(a) != n+1 || a[n].A != "pierwsza" || b[n].A != "druga" || len(loadQuestions(t.TempDir())["wolisz"]) != n {
		t.Fatal("each game must get its own packs on top of the built-in ones, and only its own")
	}
	if a[n].key == "" || a[n].key != (question{A: "pierwsza", B: "b"}).id("wolisz") {
		t.Fatal("the id is worked out once, in the pack's mode")
	}
}

// packMin is the least number of questions per mode and tone; "rozmowy" counts per level, "wyzwania" per kind.
var packMin = map[string]int{
	"wolisz": 230, "kto": 230, "nigdy": 230, "znasz": 230, "skala": 230, "szacowanie": 230, "telepatia": 230, "tak": 230,
	"rozmowy": 38, "wyzwania": 90, "blef": 60, "rysowanie": 120, "pojedynek": 100,
}

// guestMin is the least number of "pikantnie" cards fit for an evening with friends, per mode ("wyzwania", "blef" and "pojedynek": per kind).
var guestMin = map[string]int{
	"wolisz": 72, "kto": 72, "nigdy": 72, "znasz": 72, "skala": 72, "szacowanie": 72, "telepatia": 72, "tak": 72,
	"wyzwania": 60, "blef": 30, "rysowanie": 60, "pojedynek": 40,
}

// cardKinds are the kinds of cards a mode has; the others have none.
var cardKinds = map[string][]string{"wyzwania": {"prawda", "wyzwanie", "final", "kara", "stawka"}, "blef": {"", "zdanie"}, "pojedynek": {"wymien", "quiz"}}

// withTopic lists the modes in which both answer the same question: their topic sorts the round into the couple's profile.
var withTopic = map[string]bool{"wolisz": true, "kto": true, "nigdy": true, "znasz": true, "skala": true, "szacowanie": true, "tak": true}

// lookalike lists the words to draw or guess that the loose comparison takes for one word, but no drawing would
// mix up.
var lookalike = map[string]bool{"Lody Statek": true, "Słoń Słońce": true}

var (
	// forms the engine turns into the other gender (see gender), cut out before looking for the ones it cannot
	genderPairs = strings.NewReplacer("łeś/aś", "", "łem/am", "", "ł(a)", "", "mógłbyś/mogłabyś", "", "powinieneś/powinnaś", "", "nastolatek/ka", "")
	reOneGender = regexp.MustCompile(`(łeś|łaś|łbyś|łabyś|powinieneś|powinnaś|nastolatek|nastolatka)($|[^\p{L}])`)
	// a gender mark is turned only in the forms of gender (forms.go); any other shows as written ("sam/a"),
	// and "ł(a)" works only before "by…" or at the end of a word: "weszł(a)ś" would read "weszłś"
	reMark   = regexp.MustCompile(`\p{L}*\(a\)\p{L}*|\p{L}+/\p{L}+`)
	reMarkOK = regexp.MustCompile(`^(\p{L}*(ł|sam)\(a\)(by\p{L}*)?|\p{L}*(łeś/aś|łem/am|y/a|ym/ą)|mógłbyś/mogłabyś|powinieneś/powinnaś|nastolatek/ka|powinienem/powinnam)$`)
	// a question that does not fit "wcale … bardzo" under the scale
	reScaleEnds = regexp.MustCompile(`^(Jak często|Jak szybko|Jak długo|Jak wcześnie|Jak późno|Ile|Czy|Kiedy)\b`)
	reTime      = regexp.MustCompile(`(?i)sekund|minut`)
	reWord      = regexp.MustCompile(`\p{L}+`)
	unmark      = strings.NewReplacer("/aś", "", "(a)", "", "y/a", "y", "ym/ą", "ym", "/mogłabyś", "", "/powinnaś", "", "/powinnam", "", "/ka", "")
	// "partner" is turned into "partnerka" for a woman; a pronoun about him would stay masculine
	partnerPronoun = map[string]bool{"go": true, "mu": true, "niego": true, "niemu": true, "nim": true, "jego": true, "jemu": true, "on": true}
	// what stays masculine for a partnerka: a past form ("żeby partner słuchał"), "który", an adjective before the word
	// ("związanemu partnerowi", "twój partner"; "nagiego" is turned) or after it ("partner masujący", "partnera całego"),
	// and "powinien", "jest smutny", "być głośny" anywhere in a text about them
	rePartnerMasculine = regexp.MustCompile(`(?i)partner(?: [^,.?!;:]*?(\p{L}+ł)(?:$|[^\p{L}(])|, któr| sam(?:$|[^\p{L}])| \p{L}+[ao]ny\b|\p{L}* (?:całego|\p{L}+(?:ący|(?:ąc|[ao]n)(?:ego|emu)))\b)|(?:nagim|(?:mo|two|swo)im|(?:mó|twó|swó)j|\p{L}+(?:n|ł|ąc|oj)(?:ego|emu|ym)) partner`)
	reMasculine        = regexp.MustCompile(`powinien(?:$|[^\p{L}])|(?:jest|być) (\p{L}+y)(?:$|[^\p{L}/])`)
	notVerb            = map[string]bool{"pół": true, "dół": true, "tytuł": true, "materiał": true, "finał": true, "stół": true}
	notAdjective       = map[string]bool{"przy": true, "trzy": true, "czy": true, "gdy": true}
	// words before an accusative "partnera" ("pocałuj partnera"); a word missing here and in genitiveBefore
	// (forms.go) would give a partnerka the wrong case
	accusativeBefore = map[string]bool{"": true,
		"prosisz": true, "zakneblujesz": true, "zobaczysz": true, "zdominować": true, "poprosisz": true, "doprowadzać": true, "zostawisz": true, "zabierzesz": true, "ukarzesz": true, "zaskoczysz": true, "pokazuje": true, "nagrasz": true,
		"doprowadzaj": true, "dosiądź": true, "drażnij": true, "klep": true, "o": true, "obudź": true, "prowadź": true, "przykuj": true, "przytrzymaj": true, "skuj": true, "ucisz": true, "ujeżdżaj": true, "ujeżdżasz": true, "weź": true, "zaskocz": true, "zatrzymuj": true, "gryź": true, "doprowadzisz": true, "ujeżdżać": true, "aś": true, "byś": true, "zabrać": true, "wylizać": true, "używać": true, "ukąsić": true, "przytrzymywać": true, "przypiąć": true, "prowokować": true, "mieć": true, "związać": true, "zastać": true, "zaskoczyć": true, "zamknąć": true, "wyzywać": true, "wyśmiać": true, "rzucić": true, "przytrzymać": true, "przyłapać": true, "przyjąć": true, "przygnieść": true, "nakryć": true, "golić": true, "dosiadać": true, "brać": true, "pytaj": true, "zwiąż": true, "przyduś": true, "głaszcz": true, "posadź": true, "uwieść": true, "przyciągnij": true,
		"na": true, "przez": true, "po": true, "w": true, "licząc": true, "trzymając": true,
		"pocałuj": true, "pocałować": true, "całuj": true, "ucałuj": true, "przytul": true, "obejmij": true, "otul": true, "pieść": true, "pogłaszcz": true, "poklep": true, "ugryź": true, "złap": true, "chwyć": true, "poderwij": true, "poliż": true, "liż": true, "lizać": true,
		"rozbierz": true, "rozbierać": true, "rozbierasz": true, "nakarm": true, "narysuj": true, "naśladuj": true, "opisz": true, "poucz": true, "poproś": true, "spytaj": true, "zaproś": true, "rozśmiesz": true, "przyciśnij": true, "dociśnij": true,
		"połóż": true, "ściśnij": true, "muskaj": true, "skubnij": true, "przełóż": true, "przywiąż": true, "przywiązać": true, "przeszukaj": true, "doprowadź": true, "doprowadzić": true, "zepchnij": true, "trzymać": true, "trzymasz": true,
		"pieprzy": true, "przytulasz": true, "tulisz": true, "chwalisz": true, "przepraszasz": true, "wołasz": true, "zaskakujesz": true, "masturbować": true, "drażnić": true, "ruchać": true, "nauczyć": true, "obudzić": true, "namydlać": true,
		"kochasz": true, "ranić": true,
	}
	// the packs speak to "ty" in lower case, as in a chat
	capitalPronoun = map[string]bool{"Ci": true, "Cię": true, "Ciebie": true, "Ty": true, "Tobie": true, "Tobą": true, "Twój": true, "Twoja": true,
		"Twoje": true, "Twojego": true, "Twojej": true, "Twojemu": true, "Twoim": true, "Twoją": true, "Twoich": true, "Twoimi": true}
)

// plain is a text without case, Polish letters, punctuation and gender marks, to find the same question written twice.
func plain(s string) string {
	return strings.Join(strings.FieldsFunc(foldWord(unmark.Replace(s)), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }), " ")
}

// TestBuiltinPacks keeps the packs every couple sees clean, so thousands of questions can be added without
// duplicates, broken forms or texts that do not fit the screen. Questions that only mean the same
// thing in other words are for the review to catch: no rule tells them apart reliably.
func TestBuiltinPacks(t *testing.T) {
	asked := map[string]string{} // question → mode: the mix deals from all modes
	for mode, qs := range builtin() {
		bad := func(q question, format string, args ...any) {
			t.Helper()
			t.Errorf("%s/%s %q: %s", mode, q.Tone, strings.Trim(q.Q+" "+q.A+" / "+q.B, " /"), fmt.Sprintf(format, args...))
		}
		ids, texts, kinds := map[string]bool{}, map[string]bool{}, cardKinds[mode]
		if kinds == nil {
			kinds = []string{""}
		}
		count, guests, perTone, starts := map[string]int{}, map[string]int{}, map[string]int{}, map[string]map[string]int{}
		for _, q := range qs {
			if !q.valid(mode) {
				bad(q, "missing what the mode needs")
			}
			if want := withTopic[mode]; want && !slices.ContainsFunc(topics, func(o opt) bool { return o.ID == q.Topic }) || !want && q.Topic != "" {
				bad(q, "topic %q: one of the profile's topics in %s, none in the other modes", q.Topic, mode)
			}
			// a card for a gender needs someone in the spotlight: where both answer, each card must suit both
			forms, gendered := map[string]bool{"": true, "m": true, "f": true}, q.Who != "" || q.To != ""
			if !forms[q.Who] || !forms[q.To] || gendered && !slices.Contains([]string{"znasz", "skala", "szacowanie", "wyzwania", "blef"}, mode) {
				bad(q, "who %q, to %q: m or f, and only where someone is in the spotlight", q.Who, q.To)
			}
			// a clock, a secret, gear and the kinds of cards only where the game handles them (see timed, viewQ, hasGear, punish)
			gear := func(n string) bool { return !slices.ContainsFunc(menu["gear"], func(o opt) bool { return o.ID == n }) }
			if q.Secs != 0 && (q.Secs < 10 || q.Secs > 900 || q.Kind != "wyzwanie") || q.Secret && q.Kind != "wyzwanie" ||
				slices.ContainsFunc(q.Need, gear) || !slices.Contains(kinds, q.Kind) {
				bad(q, "secs %d: 10-900 on a dare; secret only on a dare; need %v: from menu[\"gear\"]; kind %q: one of %q", q.Secs, q.Need, q.Kind, kinds)
			}
			if q.Kind == "wyzwanie" && reTime.MatchString(q.Q) != (q.Secs > 0) {
				bad(q, "secs %d: a dare has a clock when its text gives a time, and only then", q.Secs)
			}
			if q.Guests && (q.Tone != "pikantnie" || mode == "rozmowy" || q.Who+q.To != "" || q.Need != nil) {
				bad(q, "guests marks a pikantnie card fit for friends: none in other tones, for a gender or with gear")
			}
			// the same question twice, also in two tones: the mixed tone deals from all of them
			key := plain(q.Q)
			if mode == "wolisz" {
				ab := []string{plain(q.A), plain(q.B)}
				slices.Sort(ab)
				key = strings.Join(ab, " | ")
			}
			if id := q.id(mode); ids[id] || texts[key] {
				bad(q, "duplicate")
			} else {
				ids[id], texts[key] = true, true
			}
			if other := asked[plain(q.Q)]; mode == "telepatia" || mode == "rysowanie" || q.Q == "" {
				// one word to guess may also be a topic elsewhere
			} else if other != "" && other != mode {
				bad(q, "the same question as in %s: ask it from another side", other)
			} else {
				asked[plain(q.Q)] = mode
			}
			kind := q.Tone
			switch mode {
			case "rozmowy":
				kind += fmt.Sprint(" ", q.Level)
			case "wyzwania", "blef", "pojedynek":
				kind += " " + q.Kind
			}
			if q.Kind != "final" && q.Kind != "kara" && q.Kind != "stawka" { // a game takes one finale and few penalties: no minimum
				count[kind]++
				if q.Guests {
					guests[q.Kind]++
				}
			}
			perTone[q.Tone]++
			if w := reWord.FindAllString(foldWord(q.Q), 2); len(w) == 2 && mode != "nigdy" { // there every card starts with „Zdarzyło ci się”
				if starts[q.Tone] == nil {
					starts[q.Tone] = map[string]int{}
				}
				starts[q.Tone][w[0]+" "+w[1]]++
			}

			all := append(append([]string{q.Q, q.A, q.B}, q.Options...), q.Alt...)
			for _, s := range all {
				if s == "" {
					continue
				}
				if s != strings.TrimSpace(s) || strings.Contains(s, "  ") || strings.ContainsAny(s, "—\"") {
					bad(q, "spaces, a long dash or straight quotes in %q", s)
				}
				for i, r := range []rune(s) {
					if r == '–' && (i == 0 || i == len([]rune(s))-1 || !unicode.IsDigit([]rune(s)[i-1]) || !unicode.IsDigit([]rune(s)[i+1])) {
						bad(q, "a dash between words in %q: only ranges like 2–3 take one", s)
					}
				}
				if m := reMark.FindString(s); gendered && m != "" {
					bad(q, "%q: a card for a gender is written in its form, with no marks", m)
				}
				if m := reOneGender.FindStringSubmatch(genderPairs.Replace(s)); q.Who == "" && m != nil {
					bad(q, "%q has a form for one gender only: write łeś/aś, ł(a)byś", m[1])
				}
				for _, m := range reMark.FindAllString(s, -1) {
					if !reMarkOK.MatchString(m) {
						bad(q, "%q: the game cannot turn this form, write łeś/aś, ł(a)byś, sam(a), y/a or ym/ą", m)
					}
				}
				if m := reMark.FindString(s); mode == "kto" && m != "" { // the phones would turn it by their owner, who may not be meant
					bad(q, "%q: „kto” takes the masculine („Kto pierwszy powiedział…?”), with no gender forms", m)
				}
				lower := strings.ToLower(s)
				if n := len(rePartner.FindAllString(s, -1)); n > 1 { // „całuj partnera… partnera” reads stiff
					bad(q, "„partner” %d times: Polish leaves the repeat out („Zawiąż partnerowi oczy i całuj po całym ciele”) or rephrase", n)
				}
				if g := rePartnerMasculine.FindStringSubmatch(s); q.To != "m" && g != nil && !notVerb[g[1]] {
					bad(q, "%q stays masculine for a partnerka: use the present tense or rephrase", g[0])
				}
				if m := reMasculine.FindStringSubmatch(s); q.To != "m" && strings.Contains(lower, "partner") && m != nil && !notAdjective[m[1]] {
					bad(q, "%q about the partner stays masculine when she is a woman: rephrase", m[0])
				}
				if q.To != "f" && (strings.Contains(lower, "partnerk") || strings.Contains(lower, "partnerc")) {
					bad(q, "„partnerka” needs \"to\": \"f\"; for either write „partner”")
				}
				for _, g := range rePartner.FindAllStringSubmatch(s, -1) {
					if w := strings.ToLower(g[1]); g[4] == "a" && g[2] == "" && !genitiveBefore[w] && !accusativeBefore[w] {
						bad(q, "%q before „partnera”: add it to genitiveBefore (forms.go) or accusativeBefore", w)
					}
				}
				for _, w := range reWord.FindAllStringIndex(s, -1) {
					word := s[w[0]:w[1]]
					if q.To != "m" && strings.Contains(lower, "partner") && partnerPronoun[strings.ToLower(word)] {
						bad(q, "%q about the partner stays masculine when she is a woman: leave it out or rephrase", word)
					}
					if before := strings.TrimSpace(s[:w[0]]); capitalPronoun[word] && before != "" && !strings.ContainsAny(before[len(before)-1:], ".?!:") {
						bad(q, "%q: the packs write ty, ci, twój in lower case", word)
					}
				}
			}

			// how each mode reads on the screen
			ends := func(s, endings string) bool { return s != "" && strings.ContainsAny(s[len(s)-1:], endings) }
			switch mode {
			case "kto", "skala", "szacowanie", "rozmowy":
				if !strings.HasSuffix(q.Q, "?") {
					bad(q, "a question ends with a question mark")
				}
			case "nigdy":
				if !strings.HasPrefix(q.Q, "Zdarzyło ci się ") || !strings.HasSuffix(q.Q, "?") {
					bad(q, "a card reads „Zdarzyło ci się …?”, with an infinitive: it fits everyone")
				}
			case "blef":
				if end := map[string]string{"": "?", "zdanie": "…"}[q.Kind]; !strings.HasSuffix(q.Q, end) {
					bad(q, "kind %q ends with %q", q.Kind, end)
				}
			case "pojedynek":
				if q.Kind == "quiz" && (!strings.HasSuffix(q.Q, "?") || len(q.Options) != 4) || q.Kind == "wymien" && ends(q.Q, ".,;?") {
					bad(q, "a quiz question ends with a question mark and has four answers; „wymien” is what comes after „Wymień 3”")
				}
			case "znasz":
				if !strings.HasSuffix(q.Q, "?") && !strings.HasSuffix(q.Q, "…") {
					bad(q, "a question ends with a question mark, or … when the options finish it")
				}
			case "wyzwania":
				if q.Kind == "stawka" {
					if ends(q.Q, ".,;") {
						bad(q, "an idea for the stake is a phrase: no full stop")
					}
				} else if q.Kind != "prawda" && !strings.HasSuffix(q.Q, ".") || q.Kind == "prawda" && !ends(q.Q, "?.") {
					bad(q, "a dare ends with a full stop, a truth with a question mark")
				}
			default: // phrases, words, themes
				if ends(q.Q, ".,;") {
					bad(q, "a phrase takes no full stop")
				}
			}
			for _, s := range append(append([]string{q.A, q.B}, q.Options...), q.Alt...) {
				if ends(s, ".,;") {
					bad(q, "an answer takes no full stop: %q", s)
				}
			}
			qMax := map[string]int{"telepatia": 20, "rysowanie": 14, "blef": 70, "nigdy": 76, "tak": 60, "wyzwania": 100, "pojedynek": 80}[mode]
			if q.Kind == "wymien" || q.Kind == "stawka" {
				qMax = 60
			}
			if qMax == 0 {
				qMax = 90
			}
			if n := utf8.RuneCountInString(q.Q); n > qMax {
				bad(q, "%d characters, at most %d fit", n, qMax)
			}
			abMax := map[string]int{"wolisz": 48, "skala": 16, "szacowanie": 16}[mode]
			for _, s := range []string{q.A, q.B} {
				if n := utf8.RuneCountInString(s); n > abMax {
					bad(q, "%q: %d characters, at most %d fit", s, n, abMax)
				}
			}
			options := map[string]bool{}
			for _, o := range q.Options {
				if n := utf8.RuneCountInString(o); n > 36 || options[plain(o)] {
					bad(q, "option %q is too long (%d, at most 36) or there twice", o, n)
				}
				options[plain(o)] = true
			}
			switch {
			case mode == "skala" && reScaleEnds.MatchString(q.Q) && (q.A == "" || q.B == ""):
				bad(q, "needs a and b: the scale's ends are not „wcale” and „bardzo”")
			case mode == "wolisz" && plain(q.A) == plain(q.B):
				bad(q, "the two choices are the same")
			case mode == "rysowanie" && strings.ContainsAny(q.Q, " "):
				bad(q, "one word to draw: the partner types the guess")
			}
			for _, a := range q.Alt {
				if n := utf8.RuneCountInString(a); n > 16 || sameWord(a, q.Q) {
					bad(q, "alt %q is too long or the same word as the answer", a)
				}
			}
		}

		for _, q := range qs { // an old id leads to one card, or what the couple did with that card moves to another
			for _, old := range q.Prev {
				if ids[old] {
					bad(q, "prev %s is also another card", old)
				}
				ids[old] = true
			}
		}

		// one word must not be two questions: the guesses and associations are compared loosely (see sameWord)
		if mode == "telepatia" || mode == "rysowanie" {
			for i, x := range qs {
				for _, y := range qs[i+1:] {
					if slices.ContainsFunc(append([]string{x.Q}, x.Alt...), func(a string) bool {
						return slices.ContainsFunc(append([]string{y.Q}, y.Alt...), func(b string) bool { return sameWord(a, b) })
					}) && !lookalike[x.Q+" "+y.Q] && !lookalike[y.Q+" "+x.Q] {
						bad(x, "the same word as %q (%s)", y.Q, y.Tone)
					}
				}
			}
		}
		for _, kind := range kinds {
			if n, want := guests[kind], guestMin[mode]; n < want && !slices.Contains([]string{"final", "kara", "stawka", "quiz"}, kind) {
				t.Errorf("%s %s: %d pikantnie cards for guests, need at least %d", mode, kind, n, want)
			}
		}
		for kind, n := range count {
			if n < packMin[mode] {
				t.Errorf("%s/%s: %d questions, need at least %d", mode, kind, n, packMin[mode])
			}
		}
		for _, tone := range []string{"lekko", "romantycznie", "pikantnie"} {
			switch mode {
			case "rozmowy": // the deck takes a third from each level
				n := []int{count[tone+" 1"], count[tone+" 2"], count[tone+" 3"]}
				if slices.Max(n)-slices.Min(n) > 2 {
					t.Errorf("rozmowy/%s: levels %v must be even", tone, n)
				}
			case "wyzwania": // every round offers one truth and one dare
				if p, d := count[tone+" prawda"], count[tone+" wyzwanie"]; max(p-d, d-p) > max(2, (p+d)/20) {
					t.Errorf("wyzwania/%s: %d truths and %d dares must be even", tone, p, d)
				}
			}
			most := 25 // percent; a question about how much is simply „Jak bardzo…?”
			if mode == "skala" {
				most = 50
			}
			for start, n := range starts[tone] {
				if total := perTone[tone]; n*100 > most*total && total >= 20 {
					t.Errorf("%s/%s: %d of %d start with %q, at most %d%% may", mode, tone, n, total, start, most)
				}
			}
		}
	}
}
