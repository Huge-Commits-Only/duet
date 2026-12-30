package game

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"time"
)

// store is what survives between evenings, as JSON files in dir:
// asked.json (questions already asked) and yes.json (ideas both said yes to).
type store struct {
	dir     string
	asked   map[string]int // question id → when it was last asked: 1, 2, 3… the higher, the more recently
	yes     []yesItem
	history []record         // finished games, oldest first (history.json)
	banned  map[string]bool  // ids of questions the couple never wants to see again (banned.json)
	rounds  []roundRec       // answered rounds of the household, oldest first, for the profile (rounds.json)
	letters []letter         // the time capsule (letters.json)
	meta    meta             // small flags (meta.json)
	errs    map[string]error // files whose last save failed
	waiting map[string]any   // files to write and what goes into them, see write
	flush   func()           // Game.Flush
}

// yesItem is one idea from "Wspólne TAK" on the couple's saved list.
type yesItem struct {
	Text string `json:"text"`
	Done bool   `json:"done"`
}

func openStore(dir string) *store {
	s := &store{dir: dir, banned: map[string]bool{}, errs: map[string]error{}, waiting: map[string]any{}}
	// So own packs can be dropped in with `docker cp` (the scratch image has no shell to mkdir).
	if err := os.MkdirAll(filepath.Join(dir, "questions"), 0o755); err != nil {
		log.Printf("katalog danych %s jest niedostępny: %v", dir, err)
	}
	var asked json.RawMessage
	s.read("asked.json", &asked)
	s.asked = askedFrom(asked)
	s.read("history.json", &s.history)
	s.read("rounds.json", &s.rounds)
	s.read("letters.json", &s.letters)
	// values the menu cannot show (a hand-edited file) would make it panic: checked as a restored backup is
	if err := (backup{History: s.history}).check(); err != nil {
		s.history = nil
		s.reject("history.json", err)
	}
	if err := (backup{Rounds: s.rounds}).check(); err != nil {
		s.rounds = nil
		s.reject("rounds.json", err)
	}
	if err := (backup{Letters: s.letters}).check(); err != nil {
		s.letters = nil
		s.reject("letters.json", err)
	}
	s.read("meta.json", &s.meta)
	var ids []string
	s.read("banned.json", &ids)
	for _, id := range ids {
		s.banned[id] = true
	}
	// yes.json used to be a plain list of texts
	var raw []json.RawMessage
	s.read("yes.json", &raw)
	for _, r := range raw {
		var it yesItem
		if json.Unmarshal(r, &it.Text) == nil || json.Unmarshal(r, &it) == nil {
			s.yes = append(s.yes, it)
		}
	}
	return s
}

// askedFrom reads asked.json or a backup's "asked": the question ids with when each was last asked,
// or the plain list of ids written before that, which counts as asked before anything numbered.
func askedFrom(raw json.RawMessage) map[string]int {
	var asked map[string]int
	if json.Unmarshal(raw, &asked) == nil && asked != nil {
		return asked
	}
	asked = map[string]int{}
	var ids []string
	_ = json.Unmarshal(raw, &ids) // neither: nothing was asked yet
	for _, id := range ids {
		asked[id] = 1
	}
	return asked
}

// mark notes a question as asked just now. A counter, not the time: a Pi without a clock
// may start up in the past.
func (s *store) mark(id string) {
	last := 0
	for _, n := range s.asked {
		last = max(last, n)
	}
	if n := s.asked[id]; n > 0 && n == last { // a round marks its question when settled and again when it moves on
		return
	}
	s.asked[id] = last + 1
	s.saveAsked()
}

func (s *store) yesIndex(text string) int {
	return slices.IndexFunc(s.yes, func(it yesItem) bool { return it.Text == text })
}

func (s *store) addYes(text string) {
	if s.yesIndex(text) < 0 {
		s.yes = append(s.yes, yesItem{Text: text})
		s.write("yes.json", s.yes)
	}
}

// toggleYes ticks an idea off as done (or back); removeYes drops it. Both report whether it was on the list.
func (s *store) toggleYes(text string) bool {
	i := s.yesIndex(text)
	if i >= 0 {
		s.yes[i].Done = !s.yes[i].Done
		s.write("yes.json", s.yes)
	}
	return i >= 0
}

func (s *store) removeYes(text string) bool {
	i := s.yesIndex(text)
	if i >= 0 {
		s.yes = slices.Delete(s.yes, i, i+1)
		s.write("yes.json", s.yes)
	}
	return i >= 0
}

// meta holds what does not fit elsewhere.
type meta struct {
	MonthShown string   `json:"monthShown,omitempty"` // the month whose summary was already seen
	Gear       []string `json:"gear,omitempty"`       // gear the couple has, ticked in the lobby (see menu)
}

// toggleGear ticks a piece of gear on or off.
func (s *store) toggleGear(id string) {
	if i := slices.Index(s.meta.Gear, id); i >= 0 {
		s.meta.Gear = slices.Delete(s.meta.Gear, i, i+1)
	} else {
		s.meta.Gear = append(s.meta.Gear, id)
	}
	s.write("meta.json", s.meta)
}

func (s *store) markMonth(key string) {
	s.meta.MonthShown = key
	s.write("meta.json", s.meta)
}

func (s *store) saveAsked() { s.write("asked.json", s.asked) }

// ban drops a question from every future game.
func (s *store) ban(id string) {
	s.banned[id] = true
	s.write("banned.json", sorted(s.banned))
}

func sorted(set map[string]bool) []string {
	ids := make([]string, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

func (s *store) read(name string, v any) {
	path := filepath.Join(s.dir, name)
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	// a wrong type deep inside would leave v half filled: a blank copy is tried first
	if err == nil {
		if err = json.Unmarshal(b, reflect.New(reflect.TypeOf(v).Elem()).Interface()); err == nil {
			_ = json.Unmarshal(b, v)
			return
		}
	}
	s.reject(name, err)
}

// reject starts file name from empty. The next save would overwrite it: a damaged or unreadable file
// (say, root's after a docker cp) is kept aside for repair.
func (s *store) reject(name string, err error) {
	path := filepath.Join(s.dir, name)
	bad := path + ".corrupt-" + clock().Format("20060102-150405")
	log.Printf("nie odczytano pliku %s (%v), zaczynam od pustego, stary zostaje jako %s", name, err, bad)
	if err := os.Rename(path, bad); err != nil {
		log.Printf("nie odłożono %s: %v", name, err)
	}
}

// write leaves file name to Flush, within saveDelay. v may be a list or map of the store itself: it is
// read when the file is written, and whoever changes it calls write again.
func (s *store) write(name string, v any) {
	if len(s.waiting) == 0 {
		time.AfterFunc(saveDelay, s.flush)
	}
	s.waiting[name] = v
}

// noted keeps the outcome of saving file name, for failed.
func (s *store) noted(name string, err error) {
	if err == nil {
		delete(s.errs, name)
		return
	}
	if s.errs[name] == nil { // it is tried again and again: said once
		log.Printf("nie zapisano %s (gra działa dalej): %v", name, err)
	}
	s.errs[name] = err
}

// failed returns one save that failed and has not succeeded since, or nil.
func (s *store) failed() error {
	for name, err := range s.errs {
		return fmt.Errorf("nie zapisano %s: %w", name, err)
	}
	return nil
}

// writeFile replaces a file atomically, never leaving it half-written, and makes sure the data
// reached the card: a Pi pulled from the socket keeps the last save.
func writeFile(path string, b []byte) error {
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		_ = os.Remove(tmp) // on a full card half a file would take the room the other files need
	}
	if err == nil { // the rename itself reaches the card only with its folder
		if d, derr := os.Open(filepath.Dir(path)); derr == nil {
			_ = d.Sync() // not every system can sync a folder; the file is safe either way
			_ = d.Close()
		}
	}
	return err
}
