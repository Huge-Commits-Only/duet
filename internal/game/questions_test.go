package game

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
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

func TestBuiltinPacks(t *testing.T) {
	packs := loadQuestions(t.TempDir())
	// the same question twice in one mode and tone would come up twice in an evening
	for mode, qs := range packs {
		seen := map[string]bool{}
		for _, q := range qs {
			if key := q.Tone + "\x00" + q.id(mode); seen[key] {
				t.Errorf("%s/%s: duplicate question %q", mode, q.Tone, q.Q+q.A)
			} else {
				seen[key] = true
			}
		}
	}
	for _, mode := range menu["mode"] {
		if mode.ID == "mix" || mode.ID == "rocznica" {
			continue // draws from the other modes' packs
		}
		for _, tone := range menu["tone"] {
			if tone.ID == "mieszany" {
				continue // draws from the other tones
			}
			n := 0
			for _, q := range packs[mode.ID] {
				if q.Tone == tone.ID && q.valid(mode.ID) {
					n++
				}
			}
			if n < roundsFor["krotka"] {
				t.Errorf("%s/%s: %d valid questions, need at least %d", mode.ID, tone.ID, n, roundsFor["krotka"])
			}
			for level := 1; mode.ID == "rozmowy" && level <= 3; level++ {
				if !slices.ContainsFunc(packs[mode.ID], func(q question) bool { return q.Tone == tone.ID && q.Level == level }) {
					t.Errorf("rozmowy/%s: no card on level %d", tone.ID, level)
				}
			}
		}
	}
}
