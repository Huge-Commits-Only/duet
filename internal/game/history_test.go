package game

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestHistoryAndStats(t *testing.T) {
	g := started(t, "skala")
	all(g, "quit")
	if len(g.store.history) != 0 {
		t.Fatal("an abandoned game is not recorded")
	}
	for range 2 { // two finished games: b guesses seat 0's number exactly in round 1, and the rest is as far off as can be
		all(g, "quit") // back to the menu after the previous game
		begin(g, "a")
		playThrough(g, func(round int) (string, string) { return "0", map[bool]string{true: "0", false: "100"}[round == 1] })
	}
	st := disk(g).stats() // what the next evening will see
	if st.Games != 2 || st.Evenings != 1 || len(st.Series) != 2 || st.Series[0] != 12 || st.Compat != 12 ||
		len(st.Wins) != 1 || st.Wins[0] != (statLine{Name: "Jan", Value: 2}) || st.Modes[0].Name != "Skala" || len(st.Recent) != 2 {
		t.Fatalf("stats: %+v", st)
	}
	// ten games beat nine; equal counts by name
	s := &store{history: []record{{Mode: "kto"}}}
	for range 9 {
		s.history = append(s.history, record{Mode: "kto"}, record{Mode: "tak"}, record{Mode: "wolisz"})
	}
	if m := s.stats().Modes; m[0].Name != "Kto prędzej…" || m[1].Name != "Co wolisz" || m[2].Name != "Wspólne TAK" {
		t.Fatalf("modes by count: %+v", m)
	}
	all(g, "quit")
	if strings.Contains(string(g.view("")), `"stats"`) || g.Act("b", "stats", "", "") != nil || !strings.Contains(string(g.view("")), `"stats"`) {
		t.Fatal("stats are sent only while a phone asked to show them")
	}
	g.Act("a", "list", "", "")
	if g.showStats {
		t.Fatal("the list and the stats replace each other on the projector")
	}
}

func TestStatsListsAreNeverNull(t *testing.T) {
	for _, n := range []int{0, 1} { // no game yet, and one without a winner: Wins stays empty
		s := &store{history: make([]record, n)}
		b, _ := json.Marshal(s.stats())
		if strings.Contains(string(b), "null") {
			t.Fatalf("%d games: %s", n, b)
		}
	}
}
