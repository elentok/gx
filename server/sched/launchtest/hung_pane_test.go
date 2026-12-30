package launchtest_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/tickets/schema"
)

var hungHarnesses = []string{"claude", "codex"}

// hungWording is the reason text a hung launch carries. Claude's launch types
// through the draft wait, which sees the frozen pane. Codex's launch is one send
// and a transcript proof (spec: no resend on a missing record), so it reports the
// proof's timeout.
func hungWording(harness string) (once, twice string) {
	if harness == "codex" {
		return "no user record", "no user record"
	}
	return "pane hung", "pane stopped taking keys, twice"
}

// assertScreenOnlyInField wants claude's pane in the event's screen, out of its
// reason. Codex's proof error names the prompt and carries no screen.
func assertScreenOnlyInField(t *testing.T, harness string, ev runlog.Event) {
	t.Helper()
	if harness != "claude" {
		return
	}
	if !strings.Contains(ev.Screen, "gx-implement") {
		t.Errorf("screen = %q, want the pane's lines", ev.Screen)
	}
	if strings.Contains(ev.Reason, "\n") || strings.Contains(ev.Reason, "gx-implement") {
		t.Errorf("reason = %q, want one line with no screen text", ev.Reason)
	}
}

// hungLaunch queues proj:epic-a/01 on the real PTY runner over the fake claude
// or codex whose first hangs launches stop taking keys.
func hungLaunch(t *testing.T, harness string, hangs int) (*servertest.Harness, string, <-chan wire.Event) {
	t.Helper()
	counter := filepath.Join(t.TempDir(), "launches")
	env := []string{fmt.Sprintf("%s=%d:%s", agentfake.TUIHangLaunchesEnv, hangs, counter)}
	return launchWithEnv(t, harness, env)
}

// launchWithEnv queues proj:epic-a/01 on the real PTY runner over the fake claude or
// codex, which reads env's knobs, with the launch proof's grace cut to seconds.
func launchWithEnv(t *testing.T, harness string, env []string, opts ...func(*server.Config)) (*servertest.Harness, string, <-chan wire.Event) {
	t.Helper()
	return launchIn(t, testutil.TempRepo(t), harness, env, opts...)
}

// launchIn is launchWithEnv over a repo the caller prepared.
func launchIn(t *testing.T, repo, harness string, env []string, opts ...func(*server.Config)) (*servertest.Harness, string, <-chan wire.Event) {
	t.Helper()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.SetProjectRepo(t, store, "proj", repo)
	if harness == "codex" {
		env = append(env, "PATH="+servertest.FakeCodexDir(t)+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	h := servertest.StartWithStore(t, store,
		append([]func(*server.Config){servertest.WithEnv(env...), servertest.WithLaunchGrace(3 * time.Second)}, opts...)...)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	snap, err := h.Client.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	evs, err := h.Client.Events(ctx, snap.Seq)
	if err != nil {
		t.Fatal(err)
	}
	if res, err := h.Client.Queue.Add(ctx, "proj:epic-a/01", harness); err != nil || res.Refused {
		t.Fatalf("add: %+v, %v", res, err)
	}
	return h, filepath.Join(store, "proj", "epic-a", "issues", "01-first.md"), evs
}

// Large: a frozen pane could leave the launch stuck or relaunch it more than once, which needs a real PTY pane that stops taking keys.
func TestLaunch_HungPaneOnceIsStoppedAndRelaunchedOnce(t *testing.T) {
	for _, harness := range hungHarnesses {
		t.Run(harness, func(t *testing.T) {
			t.Parallel()
			hungOnce(t, harness)
		})
	}
}

func hungOnce(t *testing.T, harness string) {
	h, ticketPath, _ := hungLaunch(t, harness, 1)
	// The iteration-started event is not the signal: the hung attempt announces a
	// start too.
	servertest.WaitState(t, 40*time.Second, "the hung attempt logged and one live agent", func() (bool, string) {
		log, runs := runLog(t, h), h.Server.Runs()
		ticket, err := os.ReadFile(ticketPath)
		read := fmt.Sprintf("ticket file (error %v):\n%s\nrun log: %+v\nlive runs: %+v", err, ticket, log, runs)
		return len(ofType(log, events.LaunchFailed)) > 0 && len(runs) == 1, read
	})

	logged := runLog(t, h)
	failed := ofType(logged, events.LaunchFailed)
	if len(failed) != 1 || failed[0].Kind != string(events.AgentPromptStalled) || failed[0].Attempt != 1 {
		t.Fatalf("launch-failed events = %+v, want one agent_prompt_stalled for attempt 1", failed)
	}
	once, _ := hungWording(harness)
	if !strings.Contains(failed[0].Reason, once) {
		t.Errorf("launch-failed reason = %q, want %q", failed[0].Reason, once)
	}
	assertScreenOnlyInField(t, harness, failed[0])
	if runs := h.Server.Runs(); len(runs) != 1 {
		t.Errorf("runs = %+v, want one live agent", runs)
	}
}

// Large: a pane hung twice could keep relaunching or pause with the wrong reason, which needs a real PTY pane that freezes on two launches.
func TestLaunch_HungPaneTwicePausesPromptStalledWithTheTwiceWording(t *testing.T) {
	for _, harness := range hungHarnesses {
		t.Run(harness, func(t *testing.T) {
			t.Parallel()
			hungTwice(t, harness)
		})
	}
}

func hungTwice(t *testing.T, harness string) {
	h, ticketPath, _ := hungLaunch(t, harness, 2)
	servertest.WaitStatus(t, ticketPath, schema.StatusPaused)

	tk, err := schema.ParseTicket(ticketPath)
	if err != nil || string(tk.PauseReason) != string(events.AgentPromptStalled) {
		t.Fatalf("pause reason = %q (%v), want agent_prompt_stalled", tk.PauseReason, err)
	}
	// The pause is written to the ticket before its run-log event.
	if !servertest.Poll(10*time.Second, func() bool { return len(ofType(runLog(t, h), events.Paused)) > 0 }) {
		t.Fatalf("run log = %+v, want a paused event", runLog(t, h))
	}
	logged := runLog(t, h)
	if n := len(ofType(logged, events.LaunchFailed)); n != 2 {
		t.Errorf("launch-failed events = %d, want 2 (one per hung launch)", n)
	}
	paused := ofType(logged, events.Paused)
	_, twice := hungWording(harness)
	if len(paused) != 1 || !strings.Contains(paused[0].Reason, twice) {
		t.Fatalf("paused events = %+v, want the twice wording", paused)
	}
	if harness == "claude" && strings.ContainsAny(paused[0].Reason, "\n❯") {
		t.Errorf("paused reason = %q, want one line with no screen text", paused[0].Reason)
	}
	if runs := h.Server.Runs(); len(runs) != 0 {
		t.Errorf("runs = %+v, want no live agent", runs)
	}
}

// Retry lifts the hung-pane pause: the fake hangs only its first two launches, so the
// relaunch Retry starts runs a live agent.
func TestLaunch_HungPaneRetryLiftsThePause(t *testing.T) {
	t.Parallel()
	h, ticketPath, _ := hungLaunch(t, "claude", 2)
	servertest.WaitStatus(t, ticketPath, schema.StatusPaused)
	servertest.WaitFor(t, 10*time.Second, "the run to leave the registry", func() bool { return len(h.Server.Runs()) == 0 })

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if res, err := h.Client.Tickets.Retry(ctx, "proj:epic-a/01", false); err != nil || res.Refused {
		t.Fatalf("retry = %+v, %v; want accepted", res, err)
	}
	servertest.WaitFor(t, 60*time.Second, "the pause to lift and an agent to run", func() bool {
		tk, err := schema.ParseTicket(ticketPath)
		return err == nil && tk.Status != schema.StatusPaused && len(h.Server.Runs()) == 1
	})
}
