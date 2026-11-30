package ticketops_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

const landingAgent = "epic-a-iter-01"

type pausedAgent struct {
	h          *servertest.Harness
	fake       *servertest.HeadlessFake
	ticketPath string
	feature    string
}

// pauseWithIdleAgent leaves ticket 01 zero-commit paused with a committed
// iteration branch and its agent idle on the server's runner.
func pauseWithIdleAgent(t *testing.T) pausedAgent {
	t.Helper()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.SetProjectRepo(t, store, "proj", repo)
	fake := servertest.NewHeadlessFake(nativerunner.VerdictLive)
	h := servertest.StartWithStore(t, store, servertest.WithRunner(fake))
	wt, ticketPath := servertest.LeaveIteration(t, h, store, repo, "herdr")
	if err := os.Remove(filepath.Join(h.StateDir, "runs.json")); err != nil {
		t.Fatal(err)
	}
	if err := schema.UpdateTicket(ticketPath, func(tk *schema.Ticket) {
		tk.Status, tk.PauseReason = schema.StatusPaused, schema.PauseReason(events.ZeroCommit)
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := fake.Start(agentrunner.StartOptions{Label: landingAgent, Cwd: wt}); err != nil {
		t.Fatal(err)
	}
	fake.SetState(landingAgent, agentrunner.StateIdle, "")
	return pausedAgent{h: h, fake: fake, ticketPath: ticketPath, feature: filepath.Join(filepath.Dir(wt), "epic-a")}
}

// mergeData reads the merge payload by its JSON names, which the CLI's callers
// branch on.
type mergeData struct {
	Outcome string `json:"outcome"`
	SHA     string `json:"sha"`
	Warning string `json:"warning"`
}

func (p pausedAgent) merge(t *testing.T, resume bool) mergeData {
	t.Helper()
	res, err := p.h.Client.Admin.Repair(context.Background(), "merge", wire.RepairRequest{Address: "proj:epic-a/01", Cwd: t.TempDir(), Continue: resume})
	if err != nil || res.Refused {
		t.Fatalf("merge = %+v, %v; want accepted", res, err)
	}
	var out mergeData
	if err := json.Unmarshal(res.Data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func (p pausedAgent) assertAgent(t *testing.T, want bool) {
	t.Helper()
	_, live, err := p.fake.Find(landingAgent)
	if err != nil || live != want {
		t.Errorf("agent live = %v, %v; want %v", live, err, want)
	}
}

func TestRepair_MergeClosesTheIdleAgentAfterARealLanding(t *testing.T) {
	t.Parallel()
	p := pauseWithIdleAgent(t)

	out := p.merge(t, false)
	if out.SHA == "" || out.Warning != "" {
		t.Errorf("merge = %+v; want a landed commit and no warning", out)
	}
	if tk, err := schema.ParseTicket(p.ticketPath); err != nil || tk.Status != schema.StatusDone {
		t.Errorf("status=%q err=%v, want done", tk.Status, err)
	}
	p.assertAgent(t, false)
}

func TestRepair_MergeConflictKeepsTheAgentUntilContinueLands(t *testing.T) {
	t.Parallel()
	for name, asked := range map[string]bool{"idle": false, "open question": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := pauseWithIdleAgent(t)
			testutil.WriteFile(t, p.feature, "agent.txt", "theirs")
			testutil.CommitAll(t, p.feature, "conflicting")

			if out := p.merge(t, false); out.Outcome != "conflicted" {
				t.Fatalf("merge = %+v; want conflicted", out)
			}
			p.assertAgent(t, true)

			if asked {
				if _, err := ticketlog.AppendLog(p.ticketPath, ticketlog.LogEvent{Type: ticketlog.EventPauseQuestion, By: "agent", Summary: "which?", Handoff: "h"}); err != nil {
					t.Fatal(err)
				}
			}
			testutil.WriteFile(t, p.feature, "agent.txt", "resolved")
			servertest.RunGitIn(t, p.feature, "add", "agent.txt")
			servertest.RunGitIn(t, p.feature, "-c", "core.editor=true", "cherry-pick", "--continue")

			out := p.merge(t, true)
			if got := strings.Contains(out.Warning, "waiting for an answer"); got != asked || (!asked && out.Warning != "") {
				t.Errorf("warning = %q; open question = %v", out.Warning, asked)
			}
			p.assertAgent(t, asked)
		})
	}
}
