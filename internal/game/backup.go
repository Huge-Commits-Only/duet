package game

import (
	"encoding/json"
	"errors"
	"slices"
	"unicode/utf8"
)

// backupVersion is the format of the backup file; a game refuses a file from a newer one.
const backupVersion = 1

// backup is everything Duet remembers between evenings, as one file to keep somewhere safe.
type backup struct {
	Version int             `json:"version"` // see backupVersion; 0 in backups made before it existed
	Asked   json.RawMessage `json:"asked"`   // questions already asked (see askedFrom); a plain list in older backups
	Yes     []yesItem       `json:"yes"`     // the saved list of mutual yeses
	History []record        `json:"history"` // finished games
	Banned  []string        `json:"banned"`  // questions never to show again; missing in older backups
	Rounds  []roundRec      `json:"rounds"`  // answered rounds for the profile; missing in older backups
	Letters []letter        `json:"letters"` // the time capsule; missing in older backups
}

var (
	errNotBackup   = errors.New("to nie jest plik kopii zapasowej Duet")
	errNewerBackup = errors.New("ta kopia pochodzi z nowszej wersji Duet, najpierw zaktualizuj grę")
)

func (s *store) backup() ([]byte, error) {
	asked, _ := json.Marshal(s.asked) // a map of strings to ints always marshals
	b := backup{Version: backupVersion, Asked: asked, Yes: s.yes, History: s.history, Banned: sorted(s.banned), Rounds: s.rounds, Letters: s.letters}
	return json.MarshalIndent(b, "", "  ")
}

// check refuses what the game could not show later: a hand-edited or damaged file must not break the menu.
func (b backup) check() error {
	switch {
	case b.Version > backupVersion:
		return errNewerBackup
	case slices.ContainsFunc(b.History, func(r record) bool {
		return slices.ContainsFunc(r.Pairs, func(p recordPair) bool { return len(p.Names) != 2 })
	}),
		slices.ContainsFunc(b.Rounds, func(r roundRec) bool { return (r.WasSaid == nil) != (r.WasWhen == nil) || r.Subj < -1 || r.Subj > 1 }),
		slices.ContainsFunc(b.Yes, func(y yesItem) bool { return y.Text == "" || utf8.RuneCountInString(y.Text) > 200 }),
		slices.ContainsFunc(b.Letters, func(l letter) bool { return utf8.RuneCountInString(l.Text) > maxLetter }):
		return errNotBackup
	}
	return nil
}

// Backup returns the saved data as JSON. Only a seated player may take it, and only with no guests.
func (g *Game) Backup(id string) ([]byte, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if p, _ := g.find(id); p != g.pairs[0] || !g.home() { // household data, not for guests
		return nil, ErrBad
	}
	return g.store.backup()
}

// Restore replaces the saved data with a backup. Only from the menu, by a seated player, with no guests.
// What was there before goes to restore-prev.json, so a wrong file can be undone by restoring that one.
func (g *Game) Restore(id string, data []byte) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if p, _ := g.find(id); p != g.pairs[0] || !g.home() || g.phase != "lobby" {
		return ErrBad
	}
	var raw map[string]json.RawMessage
	var b backup
	// all three lists must be there: an unrelated JSON file must not wipe everything
	if json.Unmarshal(data, &raw) != nil || raw["asked"] == nil || raw["yes"] == nil || raw["history"] == nil || json.Unmarshal(data, &b) != nil {
		return errNotBackup
	}
	if err := b.check(); err != nil {
		return err
	}
	s := g.store
	if prev, err := s.backup(); err == nil {
		s.write("restore-prev.json", json.RawMessage(prev))
	}
	s.asked = askedFrom(b.Asked)
	s.yes, s.history = b.Yes, b.History
	if raw["banned"] != nil { // an older backup keeps today's bans
		s.banned = map[string]bool{}
		for _, q := range b.Banned {
			s.banned[q] = true
		}
		s.write("banned.json", sorted(s.banned))
	}
	if raw["letters"] != nil {
		s.letters = b.Letters
		s.write("letters.json", s.letters)
	}
	if raw["rounds"] != nil { // an older backup keeps today's profile
		s.rounds = b.Rounds
		s.write("rounds.json", s.rounds)
	}
	s.saveAsked()
	s.write("yes.json", s.yes)
	s.write("history.json", s.history)
	g.broadcast()
	return nil
}
