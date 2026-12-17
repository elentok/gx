package recovery

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/recovery"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/tickets"
)

func writeRollout(t *testing.T, home, text string) {
	t.Helper()
	rollout := `{"type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"` + text + `"}]}}` + "\n"
	dir := filepath.Join(home, "sessions", "2026", "08")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rollout-c1.jsonl"), []byte(rollout), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestJudgeRecoveryText_CodexReadsItsHome(t *testing.T) {
	t.Parallel()
	personHome, judgeHome := t.TempDir(), t.TempDir()
	writeRollout(t, judgeHome, "judge says hi")
	log := slog.New(slog.DiscardHandler)
	env := projects.Env{Env: []string{"CODEX_HOME=" + personHome}}
	reg := projects.NewRegistry(func() projects.Env { return env }, log, nil, nil, nil, nil, nil)
	reg.SetSavedCodexHome(func(a tickets.Address) (string, error) {
		if a == (tickets.Address{Project: "p", Epic: "e", ID: "01"}) {
			return judgeHome, nil
		}
		return "", nil
	})
	s := New(Deps{Log: log, Projects: reg})
	logged := []runlog.Event{{Type: string(events.Paused), Agent: agent.AgentCodex, Cwd: "/w", AgentSession: "c1"}}

	seq := s.failureSequence(logged, recovery.Failure{Address: "p:e/01", Type: events.Paused})

	if got := seq[len(seq)-1].Text; got != "judge says hi" {
		t.Errorf("text = %q, want the judge's", got)
	}
}

func TestLastLoggedAssistantText_Codex(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	writeRollout(t, home, "all done here")
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	env := projects.Env{Env: []string{"CODEX_HOME=" + home}}
	s := New(Deps{Log: log, Projects: projects.NewRegistry(func() projects.Env { return env }, log, nil, nil, nil, nil, nil)})

	for _, tc := range []struct{ name, session, want string }{
		{"rollout", "c1", "all done here"},
		{"died before the first prompt", "c2", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := s.lastLoggedAssistantText(tickets.Address{}, runlog.Event{Agent: agent.AgentCodex, Cwd: "/w", AgentSession: tc.session})
			if got != tc.want {
				t.Errorf("text = %q, want %q", got, tc.want)
			}
		})
	}
	if logs.Len() != 0 {
		t.Errorf("logged %q, want nothing", logs.String())
	}
}
