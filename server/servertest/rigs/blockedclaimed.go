package rigs

import (
	"context"
	"encoding/json"
	"github.com/elentok/gx/server/servertest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/testutil"
)

// MarkStarted gives the staged run a start time, which makes the ticket active.
func MarkStarted(t *testing.T, h *servertest.Harness) {
	t.Helper()
	setRunField(t, h, "started_at", time.Now())
}

// setRunField rewrites one field of the staged handle.
func setRunField(t *testing.T, h *servertest.Harness, key string, value any) {
	t.Helper()
	path := filepath.Join(h.StateDir, "runs.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var runs []map[string]any
	if err := json.Unmarshal(data, &runs); err != nil {
		t.Fatal(err)
	}
	runs[0][key] = value
	if data, err = json.Marshal(runs); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// StartBlockedClaimed starts a claimed ticket whose live agent is blocked on p.
func StartBlockedClaimed(t *testing.T, p *agentrunner.Pending) (*servertest.Harness, *servertest.HeadlessFake) {
	t.Helper()
	return StartBlockedClaimedAs(t, "claude", p)
}

// StartBlockedClaimedAs is StartBlockedClaimed with the run's harness.
func StartBlockedClaimedAs(t *testing.T, harness string, p *agentrunner.Pending) (*servertest.Harness, *servertest.HeadlessFake) {
	t.Helper()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.SetProjectRepo(t, store, "proj", repo)
	fake := servertest.NewHeadlessFake(nativerunner.VerdictLive)
	// The scaled-down dwell would pause the blocked ticket within a loaded
	// machine's lag, before the test reads the card.
	hold, release := servertest.GateDwell()
	t.Cleanup(release)
	h := servertest.StartWithStore(t, store, servertest.WithRunner(fake), hold, func(c *server.Config) {
		c.BudgetPollInterval = time.Hour
		c.WebAddr = "127.0.0.1:0"
	})
	wtPath, _ := servertest.LeaveIteration(t, h, store, repo, "herdr")
	if _, err := fake.Start(agentrunner.StartOptions{Label: "epic-a-iter-01", Cwd: wtPath}); err != nil {
		t.Fatal(err)
	}
	// A new fake session is idle, which the restarted server reads as a finished
	// agent: it merges the ticket and stops the session before SetPending. A
	// restart also closes an idle (still launching) agent and reopens its claim,
	// so the agent must already be mid-turn when the server comes back.
	fake.SetState("epic-a-iter-01", agentrunner.StateWorking, "")
	servertest.AsHeadlessRun(t, h)
	MarkStarted(t, h)
	setRunField(t, h, "agent", harness)
	h.Restart(t)
	servertest.Await(t, func() bool { return len(h.Server.Runs()) == 1 })
	if res, err := h.Client.Queue.Add(context.Background(), servertest.AnswerAddr, harness); err != nil || res.Refused {
		t.Fatalf("queue add = %+v, %v", res, err)
	}
	// A block raised while the launch still waits for the session to be ready fails
	// the launch instead of showing the card.
	servertest.WaitFor(t, time.Minute, "the launch finishes", func() bool {
		// Not Budget().LaunchingRuns: it counts a Codex run as launching for ever.
		list := h.Server.Registry().List()
		return len(list) == 1 && list[0].State != runs.Launching
	})
	fake.SetPending("epic-a-iter-01", p)
	return h, fake
}
