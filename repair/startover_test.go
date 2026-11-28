package repair_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/repair"
	"github.com/elentok/gx/testutil/runnerfake"
	"github.com/elentok/gx/tickets/ticketlog"
)

// startOverFixture is a claimed ticket 01 of epic-a whose agent is live in
// runner, with no iteration branch or worktree to clear.
func startOverFixture(t *testing.T, state agentrunner.State) (repair.StartOverInput, deps.Deps, *runnerfake.Runner, string) {
	t.Helper()
	epicPath := filepath.Join(t.TempDir(), "epic-a")
	if err := os.MkdirAll(filepath.Join(epicPath, "issues"), 0o755); err != nil {
		t.Fatal(err)
	}
	ticket := "---\nid: \"01\"\nstatus: claimed\ntype: implement\n---\n\n# 01 — first\n"
	if err := os.WriteFile(filepath.Join(epicPath, "issues", "01-first.md"), []byte(ticket), 0o644); err != nil {
		t.Fatal(err)
	}
	runner := runnerfake.NewRunner()
	label, _, _ := worktree.IterationIdentity("epic-a", "01", "")
	if _, err := runner.Start(agentrunner.StartOptions{Label: label, Epic: "epic-a"}); err != nil {
		t.Fatal(err)
	}
	runner.SetState(label, state, "")
	d := deps.Deps{
		Runner:         runner,
		WorktreeDir:    func(string) (string, error) { return t.TempDir(), nil },
		RevParse:       func(string, string) (string, error) { return "", git.ErrRefNotFound },
		WorktreeExists: func(string) (bool, error) { return false, nil },
	}
	in := repair.StartOverInput{EpicPath: epicPath, ID: "01", Reason: "stuck", Now: time.Now()}
	return in, d, runner, label
}

func TestStartOver_ClearsADeadAgentInsteadOfRefusing(t *testing.T) {
	in, d, runner, label := startOverFixture(t, agentrunner.StateIdle)
	runner.DieAfterPrompt(label, agentrunner.SessionDied("holder failed: dial"))
	s, _, _ := runner.Find(label)
	if err := runner.Prompt(s, "go"); err != nil {
		t.Fatal(err)
	}
	if _, err := repair.StartOver(in, d); err != nil {
		t.Fatalf("StartOver: %v", err)
	}
	if _, ok, _ := runner.Find(label); ok {
		t.Error("the dead agent's record is still there")
	}
}

func TestStartOver_ClosesAnIdleOrDoneAgentAndStartsOver(t *testing.T) {
	for _, state := range []agentrunner.State{agentrunner.StateIdle, agentrunner.StateDone} {
		t.Run(string(state), func(t *testing.T) {
			in, d, runner, label := startOverFixture(t, state)
			res, err := repair.StartOver(in, d)
			if err != nil {
				t.Fatalf("StartOver: %v", err)
			}
			if res.Status != "open" {
				t.Errorf("status = %q, want open", res.Status)
			}
			if _, ok, _ := runner.Find(label); ok {
				t.Error("the agent's pane is still open")
			}
		})
	}
}

func TestStartOver_ClosesAFinishedAgentWithALeftoverBackgroundTask(t *testing.T) {
	in, d, runner, label := startOverFixture(t, agentrunner.StateIdle)
	runner.SetBackgroundTask(label, true)
	if _, err := repair.StartOver(in, d); err != nil {
		t.Fatalf("StartOver: %v", err)
	}
	if _, ok, _ := runner.Find(label); ok {
		t.Error("the agent's pane is still open")
	}
}

func TestStartOver_EndsTheOpenRoundWithTheRequestsSource(t *testing.T) {
	in, d, _, _ := startOverFixture(t, agentrunner.StateIdle)
	in.Source = ticketlog.SourceWeb
	path := filepath.Join(in.EpicPath, "issues", "01-first.md")
	if _, err := ticketlog.AppendLog(path, ticketlog.LogEvent{Type: ticketlog.EventPauseRepair, Summary: "stuck"}); err != nil {
		t.Fatal(err)
	}

	if _, err := repair.StartOver(in, d); err != nil {
		t.Fatalf("StartOver: %v", err)
	}
	evs, err := ticketlog.ReadLog(path)
	if err != nil {
		t.Fatal(err)
	}
	rounds := ticketlog.AllRounds(evs)
	if len(rounds) != 1 || rounds[0].End == nil || rounds[0].End.How != ticketlog.HowStartOver || rounds[0].End.Source != ticketlog.SourceWeb {
		t.Errorf("rounds = %+v; want one ended by a web start-over", rounds)
	}
}

func TestStartOver_ForkChildren(t *testing.T) {
	cases := []struct {
		name, status, typ string
		refused           bool
	}{
		{"done child is ignored", "done", "implement", false},
		{"open investigate child is ignored", "open", "investigate", false},
		{"open implement child refuses", "open", "implement", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in, d, _, _ := startOverFixture(t, agentrunner.StateIdle)
			child := "---\nid: \"01a\"\nparent: \"01\"\nstatus: " + c.status + "\ntype: " + c.typ + "\n---\n\n# 01a — child\n"
			if err := os.WriteFile(filepath.Join(in.EpicPath, "issues", "01a-child.md"), []byte(child), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := repair.StartOver(in, d)
			var r *repair.RefusalError
			if c.refused {
				if !errors.As(err, &r) || r.Reason != repair.ReasonForkChildren {
					t.Fatalf("err = %v, want a %s refusal", err, repair.ReasonForkChildren)
				}
				return
			}
			if err != nil {
				t.Fatalf("StartOver: %v", err)
			}
		})
	}
}

func TestStartOver_RefusesAWorkingAgent(t *testing.T) {
	for _, state := range []agentrunner.State{agentrunner.StateWorking, agentrunner.StateBlocked} {
		t.Run(string(state), func(t *testing.T) {
			in, d, runner, label := startOverFixture(t, state)
			_, err := repair.StartOver(in, d)
			var r *repair.RefusalError
			if !errors.As(err, &r) || r.Reason != repair.ReasonLiveAgentOnTab {
				t.Fatalf("err = %v, want a %s refusal", err, repair.ReasonLiveAgentOnTab)
			}
			if _, ok, _ := runner.Find(label); !ok {
				t.Error("the working agent was stopped")
			}
		})
	}
}
