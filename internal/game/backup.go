package game

import (
	"encoding/json"
	"errors"
)

// backup is everything Duet remembers between evenings, as one file to keep somewhere safe.
type backup struct {
	Asked   json.RawMessage `json:"asked"`   // questions already asked (see askedFrom); a plain list in older backups
	Yes     []yesItem       `json:"yes"`     // the saved list of mutual yeses
	History []record        `json:"history"` // finished games
	Banned  []string        `json:"banned"`  // questions never to show again; missing in older backups
	Rounds  []roundRec      `json:"rounds"`  // answered rounds for the profile; missing in older backups
	Letters []letter        `json:"letters"` // the time capsule; missing in older backups
}

var errNotBackup = errors.New("to nie jest plik kopii zapasowej Duet")

// Backup returns the saved data as JSON. Only a seated player may take it, and only with no guests.
func (g *Game) Backup(id string) ([]byte, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if p, _ := g.find(id); p != g.pairs[0] || !g.home() { // household data, not for guests
		return nil, ErrBad
	}
	asked, _ := json.Marshal(g.store.asked) // a map of strings to ints always marshals
	b := backup{Asked: asked, Yes: g.store.yes, History: g.store.history, Banned: sorted(g.store.banned), Rounds: g.store.rounds, Letters: g.store.letters}
	return json.MarshalIndent(b, "", "  ")
}

// Restore replaces the saved data with a backup. Only from the menu, by a seated player, with no guests.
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
	s := g.store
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
