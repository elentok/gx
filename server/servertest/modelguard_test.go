package servertest

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/schema"
)

func TestModelGuard_ASessionOnTheWrongModelIsStoppedAndPaused(t *testing.T) {
	t.Parallel()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	h := startPty(t, store, repo, func(c *server.Config) {
		c.RecoverySettings.FollowUps = "proj:follow-ups"
	})
	h.OnTurn(func(turn *Turn) {
		turn.Stall()
		// An implement launch resolves to sonnet; a reply with usage is on opus.
		turn.TranscriptWithTokens("working", 1)
	})
	if res, err := h.Client.Queue.Add(context.Background(), "proj:epic-a/01", "claude"); err != nil || res.Refused {
		t.Fatalf("add: %+v, %v", res, err)
	}

	path := filepath.Join(store, "proj", "epic-a", "issues", "01-first.md")
	WaitStatus(t, path, schema.StatusPaused)
	tk, err := schema.ParseTicket(path)
	if err != nil {
		t.Fatal(err)
	}
	if tk.PauseReason != schema.PauseModelMismatch {
		t.Errorf("pause reason = %q, want %q", tk.PauseReason, schema.PauseModelMismatch)
	}
	if tk.ModelRan != "claude-opus-5-5" || tk.ModelExpected != "sonnet" {
		t.Errorf("model fields = %q / %q, want claude-opus-5-5 / sonnet", tk.ModelRan, tk.ModelExpected)
	}
	if n := h.Stops(); n != 1 {
		t.Errorf("agent stops = %d, want 1", n)
	}
	// The follow-up is filed after the pause.
	WaitFor(t, 30*time.Second, "the model-mismatch follow-up", func() bool {
		return strings.Contains(ticketFile(t, store, "follow-ups"), "model-mismatch")
	})
}
