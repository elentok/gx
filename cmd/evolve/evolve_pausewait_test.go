package evolve

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/tickets/ticketlog"
)

func TestEvolveInputs_PauseWaitLeavesTheSlowFlag(t *testing.T) {
	t.Parallel()
	f := inputsFixture(t)
	root := t.TempDir()
	base := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	at := func(sec int) time.Time { return base.Add(time.Duration(sec) * time.Second) }

	type round struct {
		ask, prompt, answer int // seconds from base; 0 prompt = none, -1 answer = none
	}
	cases := []struct {
		id         string
		transcript bool
		round      round
		wantSlow   bool
		wantWait   int
	}{
		// The wait covers the excess: not slow.
		{"09", true, round{0, 0, 4900}, false, 4900},
		// Still over twice the median after the subtraction.
		{"10", true, round{0, 0, 1000}, true, 1000},
		// The wait lies after the session ended: nothing subtracted.
		{"11", true, round{6000, 0, 9000}, true, 0},
		// A prompt to the live agent ends the wait, the answer comes later.
		{"12", true, round{0, 100, 4900}, true, 100},
		// No transcript: nothing subtracted.
		{"13", false, round{0, 0, 4900}, true, 0},
		// A round nobody ended counts nothing.
		{"14", true, round{0, 0, -1}, true, 0},
	}
	for _, c := range cases {
		path := filepath.Join(f.epic, "issues", c.id+"-w.md")
		body := "---\nid: \"" + c.id + "\"\nstatus: done\ntype: implement\nactual_context_window: 1\nelapsed_time: 5000\nactual_cost: 1\nsession_ids: [s" + c.id + "]\n---\nBody.\n"
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if c.transcript {
			lines := `{"type":"user","timestamp":"` + at(0).Format(time.RFC3339) + `"}` + "\n" +
				`{"type":"user","timestamp":"` + at(5000).Format(time.RFC3339) + `"}` + "\n"
			p := filepath.Join(root, ".claude/projects/p/s"+c.id+".jsonl")
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(lines), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		q, err := ticketlog.AppendLog(path, ticketlog.LogEvent{Type: ticketlog.EventPauseQuestion, TS: at(c.round.ask)})
		if err != nil {
			t.Fatal(err)
		}
		if c.round.prompt > 0 {
			if _, err := ticketlog.AppendLog(path, ticketlog.LogEvent{Type: ticketlog.EventPausePrompted, Question: q.Seq, TS: at(c.round.prompt)}); err != nil {
				t.Fatal(err)
			}
		}
		if c.round.answer >= 0 {
			if _, err := ticketlog.AppendLog(path, ticketlog.LogEvent{Type: ticketlog.EventPauseAnswer, Question: q.Seq, TS: at(c.round.answer)}); err != nil {
				t.Fatal(err)
			}
		}
	}

	env := f.env
	env.homeDir = root
	var out bytes.Buffer
	if err := runEvolveInputs(env, &out, "proj:epic", true); err != nil {
		t.Fatal(err)
	}
	var table InputsTable
	if err := json.Unmarshal(out.Bytes(), &table); err != nil {
		t.Fatal(err)
	}
	// Raw values would give a median of 2950.
	if table.MedianElapsedSeconds != 500 {
		t.Errorf("median = %d, want 500", table.MedianElapsedSeconds)
	}
	for _, c := range cases {
		for _, r := range table.Rows {
			if r.ID != c.id {
				continue
			}
			if got := slices.Contains(r.Flags, "slow"); got != c.wantSlow {
				t.Errorf("ticket %s slow = %v, want %v", c.id, got, c.wantSlow)
			}
			if r.PauseWaitSeconds != c.wantWait || r.ElapsedSeconds != 5000 {
				t.Errorf("ticket %s wait/elapsed = %d/%d, want %d/5000", c.id, r.PauseWaitSeconds, r.ElapsedSeconds, c.wantWait)
			}
		}
	}
}
