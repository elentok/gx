package harness_test

import (
	"context"
	"github.com/elentok/gx/server/servertest/rigs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/runnerfake"
)

// A queued ticket whose resolved harness is not on PATH waits with a reason
// that names the program, what chose it and how to unblock it.
func TestClaimHold_HarnessMissingHoldsTicket(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		agent    string // frontmatter agent:
		queueAs  string
		options  []func(*server.Config)
		missing  string
		wantFrom string
		wantTail string
	}{
		{"queue item", "", "codex", nil, "codex", "the queue item", "requeue with --agent <other>"},
		{"frontmatter", "codex", "claude", nil, "codex", "the ticket's agent", "edit agent: in the ticket"},
		{"global default", "", "", []func(*server.Config){servertest.WithDefaultHarness("codex")}, "codex", "the global default", "requeue with --agent <other>"},
		{"claude", "", "claude", nil, "claude", "the queue item", "requeue with --agent <other>"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			store, repo := t.TempDir(), testutil.TempRepo(t)
			servertest.WriteTicketWith(t, store, "proj", "epic-a", "01", "one", servertest.TicketOpts{Agent: tc.agent})
			servertest.SetProjectRepo(t, store, "proj", repo)
			pty := rigs.NewNamedFake(runnerfake.NewRunner(), "pty")
			opts := append([]func(*server.Config){servertest.WithRunner(pty)}, tc.options...)
			h := servertest.StartWithStore(t, store, opts...)
			t.Cleanup(func() { pty.Finish("epic-a-iter-01") })
			h.Programs.Missing(tc.missing)
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if res, err := h.Client.Queue.Add(ctx, "proj:epic-a/01", tc.queueAs); err != nil || res.Refused {
				t.Fatalf("add: %+v, %v", res, err)
			}

			var ex wire.Explanation
			var err error
			servertest.WaitFor(t, 10*time.Second, "ticket held", func() bool {
				ex, err = h.Client.Reads.Explain(ctx, "proj:epic-a/01")
				return err == nil && ex.Verdict == wire.VerdictHarnessMissing
			})
			for _, want := range []string{tc.missing + " is not on PATH", tc.wantFrom, tc.wantTail} {
				if !strings.Contains(ex.Reason, want) {
					t.Errorf("reason = %q, want it to contain %q", ex.Reason, want)
				}
			}
			if got := pty.Prompts("epic-a-iter-01"); len(got) != 0 {
				t.Errorf("held ticket launched: %v", got)
			}
			// The page shows the queue row's reason, so it must be the text explain gives.
			snap, err := h.Client.Snapshot(ctx)
			if err != nil {
				t.Fatal(err)
			}
			i := slices.IndexFunc(snap.Pending, func(r wire.PendingRow) bool { return r.Address == "proj:epic-a/01" })
			if i < 0 || snap.Pending[i].Reason != ex.Reason || snap.Pending[i].Verdict != wire.VerdictHarnessMissing {
				t.Errorf("queue row = %+v, want verdict %q and reason %q", snap.Pending, wire.VerdictHarnessMissing, ex.Reason)
			}

			h.Programs.Install(tc.missing)
			servertest.WaitFor(t, 10*time.Second, "ticket launches once installed", func() bool {
				return len(pty.Prompts("epic-a-iter-01")) > 0
			})
		})
	}
}

// A queued follows-default ticket waits with the reason when the default comes
// from a project override, or from a config reload, and points at a missing
// harness.
func TestClaimHold_DefaultChangedToMissingHarnessHoldsTicket(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		change   func(t *testing.T, h *servertest.Harness, path, store string)
		wantFrom string
	}{
		{"project override", func(t *testing.T, h *servertest.Harness, _, _ string) {
			rigs.SetHarness(t, h, ops.SetDefaultHarnessRequest{Scope: "project", Project: "proj", Harness: "codex"})
		}, "the project default"},
		{"reload", func(t *testing.T, h *servertest.Harness, path, store string) {
			rigs.SwitchDefaultHarness(t, h, path, store, "codex")
		}, "the global default"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			store, repo := t.TempDir(), testutil.TempRepo(t)
			servertest.WriteTicket(t, store, "proj", "epic-a", "01", "one", "")
			servertest.SetProjectRepo(t, store, "proj", repo)
			path := filepath.Join(t.TempDir(), "config.json")
			servertest.WriteConfig(t, path, store, nil)
			pty := rigs.NewNamedFake(runnerfake.NewRunner(), "pty")
			h := servertest.StartWithStore(t, store, servertest.WithRunner(pty), servertest.WithConfigFile(path))
			tc.change(t, h, path, store)
			h.Programs.Missing("codex")
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if res, err := h.Client.Queue.Add(ctx, "proj:epic-a/01", ""); err != nil || res.Refused {
				t.Fatalf("add: %+v, %v", res, err)
			}

			var ex wire.Explanation
			var err error
			servertest.WaitFor(t, 10*time.Second, "ticket held", func() bool {
				ex, err = h.Client.Reads.Explain(ctx, "proj:epic-a/01")
				return err == nil && ex.Verdict == wire.VerdictHarnessMissing
			})
			for _, want := range []string{"codex is not on PATH", tc.wantFrom, "requeue with --agent <other>"} {
				if !strings.Contains(ex.Reason, want) {
					t.Errorf("reason = %q, want it to contain %q", ex.Reason, want)
				}
			}
			if got := pty.Prompts("epic-a-iter-01"); len(got) != 0 {
				t.Errorf("held ticket launched: %v", got)
			}
		})
	}
}

// An interactive launch whose harness is not on PATH is refused with a message
// naming the program, and makes no session and no worktree.
func TestCreateSession_HarnessMissingRefused(t *testing.T) {
	t.Parallel()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	if err := servertest.WriteEpic(store, "proj", ""); err != nil {
		t.Fatal(err)
	}
	servertest.SetProjectRepo(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store, servertest.WithDefaultHarness("codex"))
	h.Programs.Missing("codex")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	res, err := h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{Project: "proj", Worktree: "feature"})
	if err != nil || !res.Refused || res.Reason != wire.ReasonSessionHarnessMissing {
		t.Fatalf("create = %+v, %v; want a harness-missing refusal", res, err)
	}
	for _, want := range []string{"codex is not on PATH", "the global default", "Install it or change the default harness"} {
		if !strings.Contains(res.Message, want) {
			t.Errorf("message = %q, want it to contain %q", res.Message, want)
		}
	}
	list, err := h.Client.Sessions.List(ctx)
	if err != nil || len(list) != 0 {
		t.Errorf("sessions = %v, %v; want none", list, err)
	}
}
