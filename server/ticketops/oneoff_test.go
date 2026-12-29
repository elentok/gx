package ticketops_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/ticketwrite"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/runnerfake"
)

// The one-offs epic is a standing inbox: with every ticket done it is not
// stamped, merged or retro'd.
func TestCompleteRootIfDone_AllDoneOneOffsEpicNeverMerges(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicketWith(t, store, "proj", queue.OneOffsEpic, "01", "a", servertest.TicketOpts{Type: "prompt", Status: "done"})
	h := rigs.StartOneOffsHarness(t, store)
	start, _, _ := servertest.RegisterTurn(h)
	merged := false
	h.Server.Merger().SetMergeInto(func(git.Repo, []git.Worktree, string, string) (history.MergeOutcome, error) {
		merged = true
		return history.MergeOutcome{}, nil
	})
	epicMD := filepath.Join(store, "proj", queue.OneOffsEpic, "ticket.md")
	before, err := os.ReadFile(epicMD)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Server.Merger().CompleteRootOf("proj:one-offs/01"); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(epicMD)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Errorf("one-offs epic ticket.md changed:\n%s", after)
	}
	if merged {
		t.Error("one-offs epic was merged")
	}
	if len(start()) != 0 {
		t.Errorf("an agent started (retro?): %v", start())
	}
}

func TestFinishedOneOff_CancelAndStartOverRefuseAndStopNoAgent(t *testing.T) {
	t.Parallel()
	for _, status := range []string{"done", "cancelled"} {
		t.Run(status, func(t *testing.T) {
			t.Parallel()
			store := t.TempDir()
			// A recent finish time, so the sweep neither stamps nor moves the ticket.
			now := time.Now().UTC().Format(time.RFC3339)
			servertest.WriteTicketWith(t, store, "proj", "one-offs", "01", "over",
				servertest.TicketOpts{Type: "prompt", Status: status, DoneAt: now, CancelledAt: now})
			servertest.SetProjectRepo(t, store, "proj", testutil.TempRepo(t))
			fake := runnerfake.NewRunner()
			label := worktree.IterationLabel("one-offs", "01")
			if _, err := fake.Start(agentrunner.StartOptions{Label: label, Epic: "one-offs", Cwd: "/elsewhere"}); err != nil {
				t.Fatal(err)
			}
			fake.SetState(label, agentrunner.StateIdle, "")
			h := servertest.StartWithStore(t, store, servertest.WithRunner(fake))
			path := filepath.Join(store, "proj", "one-offs", "issues", "01-over.md")
			original, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()

			res, err := h.Client.Tickets.Cancel(ctx, "proj:one-offs/01", true)
			if err != nil || !res.Refused || res.Reason != wire.ReasonTicketDone {
				t.Errorf("cancel = %+v, %v; want %s refusal", res, err, wire.ReasonTicketDone)
			}
			for _, force := range []bool{false, true} {
				res, err := h.Client.Admin.Repair(ctx, "start-over", wire.RepairRequest{Address: "proj:one-offs/01", Reason: "again", Force: force})
				if err != nil || !res.Refused || res.Reason != wire.ReasonTicketDone {
					t.Errorf("start-over force=%v = %+v, %v; want %s refusal", force, res, err, wire.ReasonTicketDone)
				}
			}
			if _, ok, _ := fake.Find(label); !ok {
				t.Error("a refused verb stopped the agent")
			}
			if got, _ := os.ReadFile(path); string(got) != string(original) {
				t.Errorf("ticket changed:\n%s", got)
			}
		})
	}
}

func TestOneOff_RetroSubmitCreatesEvolveTicketAndRefusesALiveDuplicate(t *testing.T) {
	t.Parallel()
	h, _ := rigs.StartOneOffHarness(t)
	ctx := context.Background()
	at := time.Date(2026, 10, 10, 14, 5, 0, 0, time.UTC)
	req := ticketwrite.RetroSubmit("proj", "epic-a", at)

	first, err := h.Client.Queue.OneOff(ctx, req)
	if err != nil || first.Refused {
		t.Fatalf("retro: %+v, %v", first, err)
	}
	if first.Address != "proj:one-offs/01" {
		t.Errorf("address = %q, want proj:one-offs/01", first.Address)
	}
	files, _ := filepath.Glob(filepath.Join(h.TicketStore, "proj", "one-offs", "issues", "01-evolve-epic-a-20261010-1405.md"))
	if len(files) != 1 {
		t.Fatalf("ticket files = %v", files)
	}
	raw, _ := os.ReadFile(files[0])
	for _, want := range []string{"type: evolve", "notify: true", "unique: evolve:proj/epic-a"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("ticket lacks %q:\n%s", want, raw)
		}
	}
	if strings.Contains(string(raw), "agent:") {
		t.Errorf("retro ticket pins an agent:\n%s", raw)
	}

	again := ticketwrite.RetroSubmit("proj", "epic-a", at.Add(time.Hour))
	res, err := h.Client.Queue.OneOff(ctx, again)
	if err != nil || !res.Refused || res.Reason != wire.ReasonDuplicateLive || res.Address != first.Address {
		t.Errorf("second retro: %+v, %v; want duplicate-live naming %s", res, err, first.Address)
	}
}

// A plain one-off and the evolve retro pin no harness, so with the default on
// codex both claim on codex.
func TestRunner_UnpinnedOneOffAndRetroClaimOnTheDefaultHarness(t *testing.T) {
	t.Parallel()
	retro := ticketwrite.RetroSubmit("proj", "epic-a", time.Date(2026, 10, 10, 14, 5, 0, 0, time.UTC))
	for name, req := range map[string]wire.OneOffRequest{
		"plain": {Prompt: "plain job", Name: "plain-job", Project: "proj"},
		"retro": retro,
	} {
		// A harness per request: the epic's root runs one ticket at a time.
		store := t.TempDir()
		servertest.WriteTicket(t, store, "proj", "epic-a", "01", "root", "")
		fake := runnerfake.NewRunner()
		h := rigs.StartOneOffsHarness(t, store, servertest.WithRunner(fake), func(c *server.Config) { c.AgentsDefaultHarness = "codex" })
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		res, err := h.Client.Queue.OneOff(ctx, req)
		if err != nil || res.Refused {
			t.Fatalf("%s: %+v, %v", name, res, err)
		}
		for label, kind := range rigs.WaitForAgentKinds(t, fake, "01") {
			if kind != "codex" {
				t.Errorf("%s: %s started as %q, want the default codex", name, label, kind)
			}
		}
		cancel()
	}
}
