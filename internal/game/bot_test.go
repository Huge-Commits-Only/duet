package game

import (
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// A bot's id is as secret as a phone's: anyone who could guess it would act as the bot without the join
// code, and as a bot of couple 1 take the household's backup.
func TestBotIDCannotBeGuessed(t *testing.T) {
	g := New(t.TempDir())
	g.Subscribe("a")
	g.join("a", "Natalia", "#ff00aa")
	g.Act("a", "bot", "", "")
	g.Act("a", "botpair", "", "")
	for _, id := range []string{"bot:0:1", "bot:1:0", "bot:1:1"} {
		if _, err := g.Backup(id); err == nil || g.Act(id, "start", "", "") == nil || g.phase != "lobby" {
			t.Fatalf("%s acts as a bot", id)
		}
	}
	if a, b := g.pairs[0].players[1].ID, g.pairs[1].players[0].ID; a == b || !strings.HasPrefix(a, "bot:") {
		t.Fatalf("bot ids: %q %q", a, b)
	}
}

// quick makes the bots and the clocks of a duel run a thousand times faster.
func quick(t *testing.T) {
	bot, pace := botDelay, duelPace
	botDelay, duelPace = time.Millisecond, time.Millisecond
	t.Cleanup(func() { botDelay, duelPace = bot, pace })
}

func TestPlayingAloneWithBots(t *testing.T) {
	quick(t)
	g := New(t.TempDir())
	g.Subscribe("a")
	g.join("a", "Natalia", "#ff00aa")
	// wait until the bots' timers brought the game to the wanted state
	until := func(what string, ok func() bool) {
		t.Helper()
		for range 400 {
			g.mu.Lock()
			done := ok()
			g.mu.Unlock()
			if done {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("bots never got to: %s (mode=%s phase=%s round=%d)", what, g.mode, g.phase, g.round)
	}
	if g.Act("a", "start", "", "") == nil || g.Act("a", "bot", "", "") != nil || !g.players[1].Bot {
		t.Fatal("alone you cannot start; a bot partner fills the seat")
	}
	if !strings.Contains(string(g.view("")), `"online":true,"bot":true`) {
		t.Fatal("a bot counts as present")
	}

	// every mode can be played through alone
	for _, mode := range menu["mode"] {
		if mode.ID == "rocznica" {
			continue // the couple's own history: never with a bot (see TestAnniversary)
		}
		if err := g.Act("a", "config", "mode", mode.ID); err != nil {
			t.Fatal(err)
		}
		if err := begin(g, "a"); err != nil {
			t.Fatal(mode.ID, err)
		}
		for round := 1; g.phase != "end"; {
			until(mode.ID+": my turn or a result", func() bool {
				switch {
				case g.phase != "question" || g.round != round:
					return true // revealed, or the round ended without a reveal
				case g.mode == "rozmowy":
					return true
				case g.mode == "wyzwania":
					return g.pending != nil && g.subj == 0 || g.pending == nil && g.subj == 1
				case g.mode == "blef":
					return g.subj == 0 || g.stmts != nil
				case g.mode == "rysowanie":
					return g.subj == 0 || len(g.strokes) > 0
				}
				return true
			})
			g.mu.Lock()
			phase, m, subj, pending, now := g.phase, g.mode, g.subj, g.pending != nil, g.round
			g.mu.Unlock()
			switch {
			case now != round:
				round = now
				continue
			case phase == "reveal":
				all(g, "next")
			case phase == "end":
			case m == "rozmowy":
				all(g, "next")
			case m == "wyzwania" && pending:
				g.Act("a", "answer", "", "1")
			case m == "wyzwania" && subj == 1:
				g.Act("a", "answer", "", "0")
			case m == "wyzwania": // my dare: the bot judges
				until("bot judges", func() bool { return g.round != round || g.phase != "question" })
			case m == "blef" && subj == 0 && g.stmts == nil:
				g.Act("a", "answer", "0", bluffing(g))
				until("bot guesses", func() bool { return g.phase != "question" })
			case m == "rysowanie" && subj == 1:
				g.Act("a", "giveup", "", "")
			case m == "rysowanie": // I draw: the bot guesses after a while
				until("bot guesses the drawing", func() bool { return g.phase != "question" })
			case m == "telepatia":
				g.Act("a", "answer", "", "morze")
				until("bot answers", func() bool { return g.phase != "question" })
			case m == "pojedynek": // the person only watches: the bot gets to the finish by itself
				until("bot wins the race", func() bool { return g.phase != "question" })
			default:
				g.Act("a", "answer", "", "0")
				until("bot answers", func() bool { return g.phase != "question" || g.round != round })
			}
			g.mu.Lock()
			round = g.round
			g.mu.Unlock()
		}
		all(g, "quit")
	}
	if len(g.store.history) != 0 {
		t.Fatal("try-outs with a bot must not count in the statistics")
	}

	// a couple of bots to try the ranking alone; a real partner replaces the bot
	if g.Act("a", "botpair", "", "") != nil || len(g.seated()) != 2 || !g.multi() {
		t.Fatal("bot couple")
	}
	g.Act("a", "config", "mode", "wolisz")
	g.Act("a", "start", "", "")
	g.Act("a", "answer", "", "0")
	until("everyone answered", func() bool { return g.phase == "reveal" })
	all(g, "quit")
	if g.Act("a", "botpair", "", "") != nil || len(g.seated()) != 1 {
		t.Fatal("removing the bot couple")
	}
	g.Subscribe("b")
	if g.join("b", "Jan", "#00ffaa") != nil || g.players[1].Bot || g.players[1].Name != "Jan" {
		t.Fatal("a real partner takes the bot's seat")
	}
}

// Three couples, each a person with a bot partner, play a whole evening: the people tap from their own
// goroutines while the bots' timers run, so -race sees the real interleaving, and the game must not hang.
func TestThreeCouplesWithBots(t *testing.T) {
	quick(t)
	for _, mode := range []string{"mix", "wyzwania"} {
		g := New(t.TempDir())
		g.Subscribe("") // the projector renders every update too
		people := []string{"a", "c", "e"}
		for n, id := range people {
			g.Subscribe(id)
			if err := g.JoinAs(id, strings.ToUpper(id), "#00000"+id, "", g.key, n); err != nil {
				t.Fatal(err)
			}
			if err := g.Act(id, "bot", "", ""); err != nil {
				t.Fatal(err)
			}
		}
		g.Act("a", "config", "mode", mode)
		g.Act("a", "config", "length", "srednia")
		if err := g.Act("a", "start", "", ""); err != nil || len(g.playing) != 3 {
			t.Fatalf("%s: start: %v", mode, err)
		}
		spot := map[[2]int]int{} // turn rounds per couple and seat in the spotlight
		seen := map[int]bool{}
		done := make(chan struct{})
		var wg sync.WaitGroup
		for _, id := range people {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for {
					select {
					case <-done:
						return
					default:
					}
					g.mu.Lock()
					p, me := g.find(id)
					step, act, key, value := g.step(), "", "", ""
					if g.phase == "question" && turnModes[g.mode] && p == g.pair && !seen[g.round] {
						seen[g.round] = true
						spot[[2]int{slices.Index(g.pairs[:], p), g.subj}]++
					}
					switch {
					case g.phase == "reveal" && !g.ready[id]:
						act = "next"
					case g.phase != "question" || turnModes[g.mode] && p != g.pair:
					case g.mode == "wyzwania" && g.pending != nil && me == g.subj:
						act, value = "answer", "1"
					case g.mode == "wyzwania" && g.pending == nil && me != g.subj:
						act, value = "answer", "0"
					case g.mode == "blef" && g.stmts == nil && me == g.subj:
						act, key, value = "answer", "0", bluffing(g)
					case g.mode == "blef" && g.stmts != nil && me != g.subj && p.answers[me] < 0:
						act, value = "answer", "0"
					case g.mode == "rysowanie" && me != g.subj:
						act = "giveup"
					case g.mode == "rysowanie" && len(g.strokes) == 0:
						act, key, value = "draw", "new", "1,1,2,2"
					case g.mode == "telepatia" && p.answers[me] < 0:
						act, value = "answer", "morze"
					case g.mode != "wyzwania" && g.mode != "blef" && g.mode != "rysowanie" && p.answers[me] < 0:
						act, value = "answer", "0"
					}
					g.mu.Unlock()
					if act != "" {
						g.ActAt(step, id, act, key, value)
					}
					time.Sleep(time.Millisecond)
				}
			}()
		}
		for i := 0; ; i++ {
			g.mu.Lock()
			phase, round, rounds, m := g.phase, g.round, g.rounds, g.mode
			g.mu.Unlock()
			if phase == "end" {
				break
			}
			if i == 3000 {
				close(done)
				wg.Wait()
				t.Fatalf("%s: the game hung in round %d/%d (%s, %s)", mode, round, rounds, m, phase)
			}
			time.Sleep(5 * time.Millisecond)
		}
		close(done)
		wg.Wait()
		// everyone is in the spotlight equally often in the rounds couples take turns
		g.mu.Lock()
		for _, n := range spot {
			if n != spot[[2]int{0, 0}] || len(spot) != 6 {
				t.Errorf("%s: spotlight per couple and seat: %v", mode, spot)
				break
			}
		}
		g.mu.Unlock()
	}
}
