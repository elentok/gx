package promptflows_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner/screen"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/agentfake"
)

// ownerWait bounds a wait for the holder to hand over or report a state.
const ownerWait = 10 * time.Second

// startFirstPromptSession starts a session with an input box and a first
// prompt, still waiting for its ready report.
func startFirstPromptSession(t *testing.T, prompt string, extraEnv ...string) (*servertest.Harness, context.Context, <-chan wire.Event, string, string) {
	t.Helper()
	return servertest.StartFakeSessionWith(t, wire.CreateSessionRequest{Prompt: prompt}, func(c *server.Config) {
		c.PromptGrace = firstPromptGrace
	}, servertest.WithEnv(append([]string{agentfake.ProgramInputEnv + "=1"}, extraEnv...)...))
}

// waitForOwnInput reads owner reports until the attach has the input. It closes
// the attach after a while, so a hold nobody ends fails rather than hangs.
func waitForOwnInput(t *testing.T, a *holder.HolderAttach, owner holder.AttachOwner) {
	t.Helper()
	watchdog := time.AfterFunc(ownerWait, func() { _ = a.Close() })
	defer watchdog.Stop()
	for !owner.Self {
		owner = nextOwner(t, a)
	}
}

func TestOwner_StartupDialogGivesTheLoneViewerTheInput(t *testing.T) {
	t.Parallel()
	h, _, _, id, conv := startFirstPromptSession(t, "fix the bug", agentfake.ProgramTrustEnv+"=1")
	dir := filepath.Join(h.SessionsDir, id)
	waitForHolder(t, dir)
	a, owner := attachToSession(t, dir)
	waitForOwnInput(t, a, owner)

	if err := a.SendKey(screen.Key{Code: screen.KeyEnter}); err != nil {
		t.Fatal(err)
	}
	report(t, conv, agentfake.Control{State: "idle"})
	// The whole log, so a second send of the prompt fails the match.
	waitForSubmitted(t, conv, "\"fix the bug\"\n")
}

func TestOwner_ViewerGetsTheInputAfterARestartOverABlockedSession(t *testing.T) {
	t.Parallel()
	h, _, _, id, conv := startFirstPromptSession(t, "fix the bug")
	dir := filepath.Join(h.SessionsDir, id)
	c := waitForHolder(t, dir)
	if err := h.Stop(); err != nil {
		t.Fatal(err)
	}
	// The dialog comes up with no server to see it.
	if err := agentfake.SendProgramControl(conv, agentfake.Control{Action: agentfake.ActionDialogBlock, Dialog: []string{"Allow this?"}}); err != nil {
		t.Fatal(err)
	}
	if !servertest.Poll(ownerWait, func() bool {
		w, err := c.Watched()
		return err == nil && w != nil && w.Status.State == harness.Blocked
	}) {
		t.Fatal("holder never reported Blocked")
	}

	h.Restart(t)
	a, owner := attachToSession(t, dir)
	waitForOwnInput(t, a, owner)
}

// attachToSession attaches to the session's holder and returns the owner
// report that comes with it.
func attachToSession(t *testing.T, dir string) (*holder.HolderAttach, holder.AttachOwner) {
	t.Helper()
	c, err := holder.DialHolder(dir)
	if err != nil {
		t.Fatal(err)
	}
	a, err := c.Attach()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close() })
	return a, nextOwner(t, a)
}

// nextOwner reads attach messages until an owner report.
func nextOwner(t *testing.T, a *holder.HolderAttach) holder.AttachOwner {
	t.Helper()
	for {
		m, err := a.Next()
		if err != nil {
			t.Fatalf("waiting for an owner report: %v", err)
		}
		if m.Type == holder.StreamOwner {
			return m.Owner
		}
	}
}

func TestOwner_ClientAttachedBeforeTheFirstPromptIsBlockedUntilItIsSent(t *testing.T) {
	t.Parallel()
	h, _, _, id, conv := startFirstPromptSession(t, "fix the bug")
	dir := filepath.Join(h.SessionsDir, id)
	waitForHolder(t, dir)
	a, owner := attachToSession(t, dir)
	if !owner.GX {
		t.Fatalf("owner report at attach = %+v; want gx", owner)
	}
	if err := a.SendKey(screen.Key{Code: 'z', Text: "z"}); err != nil {
		t.Fatal(err)
	}

	report(t, conv, agentfake.Control{State: "idle"})
	waitForSubmitted(t, conv, "\"fix the bug\"\n")
	if got := nextOwner(t, a); !got.Self {
		t.Errorf("owner report after the first prompt = %+v; want the client", got)
	}
}

func TestBatch_EachNudgeEnterIsItsOwnBatch(t *testing.T) {
	t.Parallel()
	h, _, _, id, conv := startFirstPromptSession(t, "fix the bug")
	dir := filepath.Join(h.SessionsDir, id)
	waitForHolder(t, dir)
	if err := agentfake.SendProgramControl(conv, agentfake.Control{Action: agentfake.ActionSwallowEnter}); err != nil {
		t.Fatal(err)
	}
	a, _ := attachToSession(t, dir)

	report(t, conv, agentfake.Control{State: "idle"})
	// The launch hold ends with the first prompt's batch; the swallowed Enter
	// then gets a nudge batch of its own: client, gx, client.
	for i, want := range []string{"client", "gx", "client"} {
		o := nextOwner(t, a)
		if got := o.GX; got != (want == "gx") || o.Self != (want == "client") {
			t.Fatalf("owner report %d = %+v; want %s", i, o, want)
		}
	}
	waitForSubmitted(t, conv, "\"fix the bug\"\n")
}
