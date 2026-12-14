package launchtest_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/tickets/schema"
)

func retryTicket(t *testing.T, h *servertest.Harness) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if res, err := h.Client.Tickets.Retry(ctx, "proj:epic-a/01", false); err != nil || res.Refused {
		t.Fatalf("retry = %+v, %v; want accepted", res, err)
	}
}

func pausedWith(path string, reason events.Kind) func() bool {
	return func() bool {
		tk, err := schema.ParseTicket(path)
		return err == nil && tk.Status == schema.StatusPaused && string(tk.PauseReason) == string(reason)
	}
}

// A registry that stays broken however often gx refreshes: the launch refreshes the skill install
// once, then pauses saying so. After the agent learns the skill, Retry lifts the pause.
func TestLaunch_UnknownSkillRefreshesOnceThenPausesAndRetryLiftsThePause(t *testing.T) {
	t.Parallel()
	known := filepath.Join(t.TempDir(), "skill-known")
	var refreshes atomic.Int32
	h, path, _ := launchWithEnv(t, "claude", []string{agentfake.TUIUnknownUntilFileEnv + "=" + known},
		func(c *server.Config) { c.RefreshSkills = func() error { refreshes.Add(1); return nil } })
	servertest.WaitFor(t, 60*time.Second, "the ticket to pause", pausedWith(path, events.AgentPromptStalled))

	raw, _ := os.ReadFile(path)
	for _, want := range []string{"does not know the skill /gx-implement", "even after gx refreshed the skill install", "gx skills install"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("ticket lacks %q:\n%s", want, raw)
		}
	}
	if n := refreshes.Load(); n != 1 {
		t.Fatalf("refreshes before Retry = %d, want 1", n)
	}

	if err := os.WriteFile(known, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	retryTicket(t, h)
	servertest.WaitFor(t, 60*time.Second, "the pause to lift", func() bool {
		tk, err := schema.ParseTicket(path)
		return err == nil && tk.Status != schema.StatusPaused
	})
	// The refresh only runs after a failed attempt, so a Retry that finds the skill needs none.
	if n := refreshes.Load(); n != 1 {
		t.Errorf("refreshes after Retry = %d, want still 1", n)
	}
}
