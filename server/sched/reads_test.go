package sched_test

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
)

func TestReads_HistoryLocksAndProjects(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.WriteTicket(t, store, "proj", "epic-a", "02", "second", "")
	projectDir := filepath.Join(store, "proj")
	for _, ticket := range []string{"01", "02", "01"} {
		if err := runlog.AppendEvent(projectDir, "epic-a", runlog.Event{Type: string(events.CherryPicked), Ticket: ticket}); err != nil {
			t.Fatal(err)
		}
	}
	if err := merge.AcquireMergeLockFor(filepath.Join(projectDir, "epic-a"), "epic-a", "01"); err != nil {
		t.Fatal(err)
	}
	h := servertest.StartWithStore(t, store)
	ctx := context.Background()

	hist, err := h.Client.Reads.History(ctx, "proj:epic-a/01")
	if err != nil {
		t.Fatal(err)
	}
	if len(hist.Events) != 2 || hist.Events[0].Address != "proj:epic-a/01" {
		t.Errorf("history = %+v", hist)
	}
	if _, err := h.Client.Reads.History(ctx, "nope:epic-a/01"); err == nil {
		t.Error("history of an unknown project should fail")
	}

	locks, err := h.Client.Reads.Locks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(locks) != 1 || locks[0].Kind != "land" || locks[0].Epic != "proj:epic-a" || locks[0].Pid != os.Getpid() || !locks[0].Alive || locks[0].Ticket != "01" {
		t.Errorf("locks = %+v", locks)
	}

	projects, err := h.Client.Reads.Projects(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(projects) != 2 || projects[0].Name != "proj" || projects[0].Tickets["open"] != 2 || projects[1].Name != "scratch" {
		t.Errorf("projects = %+v", projects)
	}
}

func TestReads_ProjectWorktrees(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.WriteTicket(t, store, "norepo", "epic-a", "01", "first", "")
	repo, wt := testutil.TempRepoWithLinkedWorktree(t, "feature")
	servertest.SetProjectRepo(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store, func(c *server.Config) {
		c.AgentsClaude = config.DefaultAgentsConfig().Claude
		c.AgentsClaude.Strongest.Model = "fable"
	})

	list, err := h.Client.Reads.ProjectWorktrees(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Project != "proj" || list[1].Project != "scratch" {
		t.Fatalf("worktrees = %+v, want the project with a repo and scratch", list)
	}
	realRepo, _ := filepath.EvalSymlinks(repo)
	realWt, _ := filepath.EvalSymlinks(wt)
	gotRoot, _ := filepath.EvalSymlinks(list[0].Root)
	if gotRoot != realRepo {
		t.Errorf("root = %q, want %q", list[0].Root, repo)
	}
	if len(list[0].Worktrees) != 1 {
		t.Fatalf("worktrees = %v, want only the linked one", list[0].Worktrees)
	}
	if got, _ := filepath.EvalSymlinks(list[0].Worktrees[0]); got != realWt {
		t.Errorf("worktree = %q, want %q", list[0].Worktrees[0], wt)
	}
	want := map[string]string{"light": "haiku", "worker": "sonnet", "strongest": "fable"}
	if !maps.Equal(list[0].Tiers, want) {
		t.Errorf("tiers = %v, want %v", list[0].Tiers, want)
	}
}

func TestExplain_StoreDerivableVerdicts(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.WriteTicket(t, store, "proj", "epic-a", "02", "second", "01")
	servertest.WriteTicket(t, store, "proj", "epic-a", "03", "dangling", "99")
	issues := filepath.Join(store, "proj", "epic-a", "issues")
	for name, status := range map[string]string{"04-draft.md": "draft", "05-asking.md": "paused\npause_reason: zero-commit"} {
		body := "---\nid: \"" + name[:2] + "\"\nstatus: " + status + "\ntype: implement\n---\n\n# x\n"
		if err := os.WriteFile(filepath.Join(issues, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h := servertest.StartWithStore(t, store)

	want := map[string]struct{ verdict, reason string }{
		"01": {"not queued", ""},
		"02": {"blocked", "01"},
		"03": {"error", ""},
		"04": {"stalled", "draft"},
		"05": {"stalled", tickets.StatusPausedAnswer.Word()},
	}
	for id, w := range want {
		ex, err := h.Client.Reads.Explain(context.Background(), "proj:epic-a/"+id)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		if ex.Verdict != w.verdict || (w.reason != "" && ex.Reason != w.reason) {
			t.Errorf("%s: explain = %+v, want %+v", id, ex, w)
		}
		if id == "03" && ex.Reason == "" {
			t.Error("error verdict should carry its reason")
		}
	}
	if _, err := h.Client.Reads.Explain(context.Background(), "proj:epic-a/77"); err == nil {
		t.Error("explain of an unknown ticket should fail")
	}
}

func TestExplain_ForkChildNamesItsUndoneParent(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "blocker", "")
	servertest.WriteTicket(t, store, "proj", "epic-a", "02", "parent", "")
	issues := filepath.Join(store, "proj", "epic-a", "issues")
	body := "---\nid: \"02a\"\nstatus: open\ntype: implement\nparent: \"02\"\nblocked_by: [\"01\"]\n---\n\n# child\n"
	if err := os.WriteFile(filepath.Join(issues, "02a-child.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	h := servertest.StartWithStore(t, store)

	ex, err := h.Client.Reads.Explain(context.Background(), "proj:epic-a/02a")
	if err != nil {
		t.Fatal(err)
	}
	if ex.Verdict != "blocked" || ex.Reason != "01, parent 02" {
		t.Errorf("explain = %+v, want blocked by \"01, parent 02\"", ex)
	}
}

func TestExplain_TicketHeldByItsEpicNamesTheBlockerEpic(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "dep", "01", "work", "")
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "held", "")
	servertest.WriteEpicBlockedBy(t, store, "proj", "epic-a", "dep")
	h := servertest.StartWithStore(t, store)

	ex, err := h.Client.Reads.Explain(context.Background(), "proj:epic-a/01")
	if err != nil {
		t.Fatal(err)
	}
	if ex.Verdict != "blocked" || ex.Reason != "dep" {
		t.Errorf("explain = %+v, want blocked by \"dep\"", ex)
	}
}

func TestReads_IterationsAndQueue(t *testing.T) {
	t.Parallel()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.WriteTicket(t, store, "proj", "epic-a", "02", "second", "01")
	servertest.SetProjectRepo(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store)
	h.LeavePtyRun(t, store, repo, epicA01, true, nil)
	h.Restart(t)
	ctx := context.Background()

	var its []wire.IterationInfo
	waitFor(t, func() bool {
		var err error
		its, err = h.Client.Reads.Iterations(ctx)
		return err == nil && len(its) == 1
	})
	wantAgent := queue.AgentIDPrefix + runs.IterationLabel("proj:epic-a/01")
	if its[0].Address != "proj:epic-a/01" || its[0].Runner != "pty" || its[0].QueueAgent != wantAgent ||
		its[0].Branch != "ralph-loop/epic-a-item-01" || !strings.HasSuffix(its[0].Worktree, "epic-a-item-01") ||
		!strings.HasSuffix(its[0].Transcript, ".jsonl") {
		t.Errorf("iterations = %+v, want pty agent %s", its, wantAgent)
	}

	q, err := h.Client.Queue.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, e := range q {
		got[e.Address] = e.Decision
	}
	if got["proj:epic-a/01"] != "claimed" || got["proj:epic-a/02"] != "blocked" {
		t.Errorf("queue = %+v", q)
	}
}

func TestSnapshot_CarriesTheMergingMetrics(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	path := filepath.Join(store, "proj", "epic-a", "issues", "01-first.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	with := strings.Replace(string(raw), "status: open", "status: done\nactual_context_window: 66395\nelapsed_time: 316\ncompactions: 2", 1)
	if err := os.WriteFile(path, []byte(with), 0o644); err != nil {
		t.Fatal(err)
	}
	h := servertest.StartWithStore(t, store)

	snap, err := h.Client.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Tickets) != 1 || snap.Tickets[0].ActualContextWindow != 66395 || snap.Tickets[0].ElapsedTime != 316 || snap.Tickets[0].Compactions != 2 {
		t.Errorf("tickets = %+v, want the merging metrics", snap.Tickets)
	}
}

func TestSnapshot_CarriesCategoryAndExportedAt(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	path := filepath.Join(store, "proj", "epic-a", "issues", "01-first.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	with := strings.Replace(string(raw), "status: open", "status: open\ncategory: idea\nexported_at: 2026-10-11T09:30:00Z", 1)
	if err := os.WriteFile(path, []byte(with), 0o644); err != nil {
		t.Fatal(err)
	}
	h := servertest.StartWithStore(t, store)

	snap, err := h.Client.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 10, 11, 9, 30, 0, 0, time.UTC)
	if len(snap.Tickets) != 1 || snap.Tickets[0].Category != "idea" || !snap.Tickets[0].ExportedAt.Equal(want) {
		t.Errorf("tickets = %+v, want category and exported_at", snap.Tickets)
	}
}

func TestSnapshot_CarriesMutes(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	path := filepath.Join(store, "proj", "epic-a", "issues", "01-first.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	with := strings.Replace(string(raw), "status: open", "status: paused\npause_reason: merge-conflict\nmutes:\n  - event_type: notification-storm\n    tripped_at: 2026-10-11T09:30:00Z", 1)
	if err := os.WriteFile(path, []byte(with), 0o644); err != nil {
		t.Fatal(err)
	}
	h := servertest.StartWithStore(t, store)

	snap, err := h.Client.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 10, 11, 9, 30, 0, 0, time.UTC)
	if len(snap.Tickets) != 1 || len(snap.Tickets[0].Mutes) != 1 ||
		snap.Tickets[0].Mutes[0].EventType != "notification-storm" || !snap.Tickets[0].Mutes[0].TrippedAt.Equal(want) {
		t.Errorf("tickets = %+v, want the mute", snap.Tickets)
	}
}

func TestSnapshot_CarriesTheServerBuild(t *testing.T) {
	t.Parallel()
	h := servertest.StartWithStore(t, t.TempDir())

	snap, err := h.Client.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snap.Build != "test-build" {
		t.Errorf("build = %q, want the server's build", snap.Build)
	}
}

func TestSnapshot_CarriesTheEpicsMergedAt(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.WriteTicket(t, store, "proj", "epic-b", "01", "first", "")
	epicMD := filepath.Join(store, "proj", "epic-a", "ticket.md")
	if err := os.WriteFile(epicMD, []byte("---\nmerged_at: 2026-10-11T09:30:00Z\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := servertest.StartWithStore(t, store)

	snap, err := h.Client.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 10, 11, 9, 30, 0, 0, time.UTC)
	if len(snap.Tickets) != 2 || !snap.Tickets[0].EpicMergedAt.Equal(want) || !snap.Tickets[1].EpicMergedAt.IsZero() {
		t.Errorf("tickets = %+v, want epic-a's merged_at on its ticket only", snap.Tickets)
	}
}

func TestSnapshot_CarriesTheEpicsMapKind(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.WriteTicket(t, store, "proj", "epic-b", "01", "first", "")
	epicMD := filepath.Join(store, "proj", "epic-a", "ticket.md")
	if err := os.WriteFile(epicMD, []byte("---\nkind: map\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := servertest.StartWithStore(t, store)

	snap, err := h.Client.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Tickets) != 2 || !snap.Tickets[0].EpicIsMap || snap.Tickets[1].EpicIsMap {
		t.Errorf("tickets = %+v, want epic-a's map kind on its ticket only", snap.Tickets)
	}
}

func TestSnapshot_CarriesTheEpicsMergeTargetAndStatus(t *testing.T) {
	t.Parallel()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	done := servertest.TicketOpts{Status: "done"}
	servertest.WriteTicketWith(t, store, "proj", "epic-a", "01", "first", done)
	servertest.WriteTicketWith(t, store, "proj", "epic-a", "02", "second", done)
	servertest.SetProjectTrunk(t, store, "proj", repo, "main")
	epicMD := filepath.Join(store, "proj", "epic-a", "ticket.md")
	if err := os.WriteFile(epicMD, []byte("---\nstatus: draft\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := servertest.StartWithStore(t, store)

	snap, err := h.Client.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Tickets) != 2 {
		t.Fatalf("tickets = %+v, want 2", snap.Tickets)
	}
	for _, ti := range snap.Tickets {
		if ti.EpicMergeTarget != "main" || ti.EpicStatus != "draft" {
			t.Errorf("%s: merge target %q, status %q, want main and draft", ti.Address, ti.EpicMergeTarget, ti.EpicStatus)
		}
	}
}

// The target only labels a Merge that can run, and each one costs git calls,
// so an epic with open tickets or already merged gets none.
func TestSnapshot_LeavesTheMergeTargetOffEpicsThatCantMerge(t *testing.T) {
	t.Parallel()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	done := servertest.TicketOpts{Status: "done"}
	servertest.WriteTicketWith(t, store, "proj", "open-epic", "01", "first", done)
	servertest.WriteTicket(t, store, "proj", "open-epic", "02", "second", "")
	servertest.WriteTicketWith(t, store, "proj", "merged-epic", "01", "first", done)
	servertest.SetProjectTrunk(t, store, "proj", repo, "main")
	epicMD := filepath.Join(store, "proj", "merged-epic", "ticket.md")
	if err := os.WriteFile(epicMD, []byte("---\nmerged_at: 2026-10-01T10:00:00Z\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := servertest.StartWithStore(t, store)

	snap, err := h.Client.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Tickets) != 3 {
		t.Fatalf("tickets = %+v, want 3", snap.Tickets)
	}
	for _, ti := range snap.Tickets {
		if ti.EpicMergeTarget != "" {
			t.Errorf("%s: merge target %q, want none", ti.Address, ti.EpicMergeTarget)
		}
	}
}
