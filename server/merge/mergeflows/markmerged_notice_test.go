package mergeflows_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
	"github.com/elentok/gx/tickets/schema"
)

// noPRRig is a `pr`-delivery project whose complete epic-a has no PR number,
// with chat notices counted.
func noPRRig(t *testing.T, opts rigs.PRFlowOpts) (*rigs.PRFlow, func(string) int) {
	t.Helper()
	chat, count := rigs.ChatRecorder(t)
	opts.Server = append(opts.Server, chat)
	f := rigs.StartPRFlow(t, opts)
	servertest.CommitOnBranch(t, f.Origin.Local, "epic-a")
	return f, count
}

func finishRootTicket(t *testing.T, f *rigs.PRFlow) {
	t.Helper()
	servertest.WriteTicketWith(t, f.Store, "proj", "epic-a", "01", "root", servertest.TicketOpts{Status: "done"})
	f.Rescan(t)
}

// markMergedOnDirtyTrunk marks epic-a merged while an uncommitted file on Trunk
// clashes with the merge on origin, then removes the file.
func markMergedOnDirtyTrunk(t *testing.T, f *rigs.PRFlow) {
	t.Helper()
	servertest.RunGitIn(t, f.Origin.Local, "push", "-q", "origin", "epic-a:main")
	clash := filepath.Join(f.Origin.Local, "epic-a.txt")
	if err := os.WriteFile(clash, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := f.H.Client.Tickets.EpicMarkMerged(t.Context(), "proj:epic-a")
	if err != nil || res.Reason != string(schema.PausePRDirtyTrunk) {
		t.Fatalf("mark-merged = %+v, %v, want a pr-dirty-trunk refusal", res, err)
	}
	if err := os.Remove(clash); err != nil {
		t.Fatal(err)
	}
}

func assertMergedWithNoNotice(t *testing.T, f *rigs.PRFlow, count func(string) int) {
	t.Helper()
	if tickets.LoadEpicAt(f.EpicDir()).MergedAt.IsZero() {
		t.Fatal("merged_at not stamped")
	}
	time.Sleep(2 * servertest.FlushInterval) // negative wait: a notice on its way would flush by now
	if got := count(rigs.EpicMergedText); got != 0 {
		t.Errorf("hand Mark as merged sent %d merged notices, want none", got)
	}
}

// Large: a manual retry of a hand mark's Trunk update could send the merged notice the mark withheld; only real git
// refusing the fast-forward, then the running server's flushed chat, shows it.
func TestMarkMerged_NoPRNumberManualRetrySendsNoMergedNotice(t *testing.T) {
	t.Parallel()
	f, count := noPRRig(t, rigs.PRFlowOpts{})
	finishRootTicket(t, f)
	markMergedOnDirtyTrunk(t, f)

	if res, err := f.H.Client.Tickets.EpicMerge(t.Context(), "proj:epic-a"); err != nil || res.Refused {
		t.Fatalf("merge: %+v, %v", res, err)
	}

	assertMergedWithNoNotice(t, f, count)
}

// Large: the hand-merge check could send the merged notice a hand mark withheld; only a real git merge and the running
// scheduler reach it with a queued root.
func TestMarkMerged_NoPRNumberFoundMergedByHandSendsNoMergedNotice(t *testing.T) {
	t.Parallel()
	// Paused: the queued root must stay unclaimed until the check dequeues it.
	f, count := noPRRig(t, rigs.PRFlowOpts{Paused: true, Server: []func(*server.Config){
		func(c *server.Config) { c.PollInterval = 50 * time.Millisecond },
	}})
	f.Rescan(t)
	if res, err := f.H.Client.Queue.Add(t.Context(), "proj:epic-a/01", "claude"); err != nil || res.Refused {
		t.Fatalf("queue add: %+v, %v", res, err)
	}
	if err := epicstamp.StampEpicFields(f.EpicDir(), map[string]any{"completed_at": time.Now().UTC().Format(time.RFC3339)}); err != nil {
		t.Fatal(err)
	}
	finishRootTicket(t, f)
	markMergedOnDirtyTrunk(t, f)

	// No PR number, so no watcher retries the Trunk update: only the hand-merge check can stamp.
	servertest.RunGitIn(t, f.Origin.Local, "merge", "-q", "--ff-only", "epic-a")

	if !servertest.Poll(10*time.Second, func() bool {
		q, err := f.H.Client.Queue.Items(t.Context())
		return err == nil && len(q) == 0
	}) {
		t.Fatal("the root never left the queue")
	}
	assertMergedWithNoNotice(t, f, count)
}
