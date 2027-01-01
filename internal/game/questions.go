package game

import (
	"crypto/sha256"
	"duet/questions"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sync"
)

// question fields are used per mode:
//   - wolisz: a, b (the two choices)
//   - kto:    q ("Kto prędzej…?"; the choices are the two players)
//   - znasz:  q + 2-4 options (asked about one player, in second person)
//   - skala:  q, optionally a and b as labels for 0 and 100
//   - szacowanie: q (a number about one player, in second person) + max (top of the range, 1-1000),
//     optionally a and b as labels for 0 and max
//   - nigdy:  q ("Zdarzyło ci się…?")
//   - telepatia: q (the word to associate with)
//   - tak:    q (an idea both can say yes or no to)
//   - rozmowy: q + level 1-3 (depth)
//   - wyzwania: q + kind "prawda" (a question to answer honestly), "wyzwanie" (a task), "final" (the last
//     round of a hot evening, for both), "kara" (a penalty for skipping or passing, in any mode) or "stawka"
//     (an idea for the stake); a dare may have secs (a timer started on the phones) and secret (only the one
//     doing it reads it until it is judged)
//   - blef:   q: a question about oneself (one true answer and two made up), or with kind "zdanie" the
//     beginning of a sentence one finishes with the truth or a bluff
//   - pojedynek: kind "wymien" + q (what to name three of, aloud), or kind "quiz" + q and four options, the
//     right one first
//   - rysowanie: q (the word to draw; one word, it is compared with what the partner types),
//     optionally alt: other words that count as a correct guess
//
// znasz, skala, szacowanie, wyzwania and blef may also have who and to (see fits).
type question struct {
	Tone    string   `json:"tone"`
	Q       string   `json:"q,omitempty"`
	A       string   `json:"a,omitempty"`
	B       string   `json:"b,omitempty"`
	Options []string `json:"options,omitempty"`
	Level   int      `json:"level,omitempty"`
	Kind    string   `json:"kind,omitempty"`
	Alt     []string `json:"alt,omitempty"`
	Max     int      `json:"max,omitempty"`
	Prev    []string `json:"prev,omitempty"`  // ids the question had before its text was corrected (see migrate)
	Topic   string   `json:"topic,omitempty"` // for the couple's profile; not part of the id, so tagging keeps bans and history
	Who     string   `json:"who,omitempty"`   // "m" or "f": written for the one in the spotlight of that form; not part of the id either
	To      string   `json:"to,omitempty"`    // "m" or "f": written for their partner of that form
	Secs    int      `json:"secs,omitempty"`
	Secret  bool     `json:"secret,omitempty"`
	Need    []string `json:"need,omitempty"`   // gear the card needs (see gear); dealt only when the couple has it
	Guests  bool     `json:"guests,omitempty"` // "pikantnie": may be read aloud among friends; the others are for one couple alone
	key     string   // the id in its pack's mode, worked out once when the pack is read
}

// valid reports whether the question has what its mode needs, so a broken hand-written pack cannot crash a game.
func (q question) valid(mode string) bool {
	m, ok := modeByID[mode]
	return ok && m.valid(q)
}

// id is derived from the text, so hand-written packs need no ids.
func (q question) id(mode string) string {
	if q.key != "" {
		return q.key
	}
	sum := sha256.Sum256([]byte(mode + "\x00" + q.Q + "\x00" + q.A + "\x00" + q.B))
	return hex.EncodeToString(sum[:8])
}

// builtin is the packs that come with the game, read once: they cannot change while it runs.
var builtin = sync.OnceValue(func() map[string][]question { return readPacks(questions.FS) })

// loadQuestions returns the built-in packs plus any in <dir>/questions/*.json, read anew each time.
func loadQuestions(dir string) map[string][]question {
	out := map[string][]question{}
	for mode, qs := range builtin() {
		out[mode] = slices.Clip(qs) // adding the own packs below must not write into the shared ones
	}
	for mode, qs := range readPacks(os.DirFS(filepath.Join(dir, "questions"))) {
		out[mode] = append(out[mode], qs...)
	}
	return out
}

// readPacks reads every pack in fsys.
// File format: {"mode":"wolisz","items":[{"tone":"lekko","a":"...","b":"..."}]}; fields per mode: see question.
func readPacks(fsys fs.FS) map[string][]question {
	out := map[string][]question{}
	names, _ := fs.Glob(fsys, "*.json")
	for _, n := range names {
		var p struct {
			Mode  string
			Items []question
		}
		b, err := fs.ReadFile(fsys, n)
		if err == nil {
			err = json.Unmarshal(b, &p)
		}
		if err != nil {
			log.Printf("pomijam paczkę pytań %s: %v", n, err)
			continue
		}
		for i := range p.Items {
			p.Items[i].key = p.Items[i].id(p.Mode)
		}
		out[p.Mode] = append(out[p.Mode], p.Items...)
	}
	return out
}
