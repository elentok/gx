package cleanup_test

import (
	"cmp"
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/tickets/epicstamp"
)

// designRig is a finished Design "idea" with the finished Slice "idea-impl".
type designRig struct {
	epicRig
	f rigs.DesignsFixture
}

func startDesignRig(t *testing.T) designRig {
	t.Helper()
	r := epicRig{store: t.TempDir()}
	if err := servertest.WriteEpic(r.store, "proj", "idea"); err != nil {
		t.Fatal(err)
	}
	r.ticket(t, "idea", "done")
	md := "---\nkind: map\ndesign_step: done\nslices:\n  - epic: idea-impl\n    branch: idea-impl\n---\n"
	if err := os.WriteFile(filepath.Join(r.store, "proj", "idea", "ticket.md"), []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}
	r.ticket(t, "idea-impl", "done")
	// The fake agent waits for input, so its session stays live.
	f := rigs.StartDesignsIn(t, r.store, servertest.WithEnv(agentfake.ProgramInputEnv+"=1", "CLAUDE_CONFIG_DIR="+t.TempDir()))
	r.repo = f.Repo
	return designRig{r, f}
}

func (r designRig) age(t *testing.T) {
	t.Helper()
	if err := testutil.AgeRepo(r.repo); err != nil {
		t.Fatal(err)
	}
}

// idleSession opens the Design's session in the trunk checkout and makes it an
// Idle one last used a month ago.
func (r designRig) idleSession(t *testing.T) string {
	t.Helper()
	res := r.f.Open(t, "proj:idea", false)
	if res.Session == nil {
		t.Fatalf("open = %+v", res)
	}
	id := res.Session.ID
	makeIdle(r.f.Ctx, t, r.f.H, r.f.Evs, id)
	return id
}

// makeIdle makes the session id an Idle one last used a month ago.
func makeIdle(ctx context.Context, t *testing.T, h *servertest.Harness, evs <-chan wire.Event, id string) {
	t.Helper()
	servertest.WaitForHolder(t, filepath.Join(h.SessionsDir, id))
	reportState(ctx, t, h, evs, id, wire.SessionIdle)
	ageStatus(t, h, id)
}

// ageStatus makes the last status change of session id a month old.
func ageStatus(t *testing.T, h *servertest.Harness, id string) {
	t.Helper()
	dir := filepath.Join(h.SessionsDir, id)
	meta, err := sessions.ReadMeta(dir)
	if err != nil {
		t.Fatal(err)
	}
	meta.StatusChangedAt = time.Now().Add(-30 * 24 * time.Hour)
	if err := sessions.WriteMeta(dir, meta); err != nil {
		t.Fatal(err)
	}
}

// reportState has the fake agent of session id report state, and waits for it.
func reportState(ctx context.Context, t *testing.T, h *servertest.Harness, evs <-chan wire.Event, id, state string) {
	t.Helper()
	conv, _ := servertest.ReadMeta(t, h, id)["conversation_id"].(string)
	servertest.Report(t, conv, agentfake.Control{State: state})
	servertest.WaitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == state })
}

func TestCleanupClean_ADesignSessionOfARowThatIsNotSafeIsRefused(t *testing.T) {
	r := startDesignRig(t)
	unmergedBranch(t, r.repo, "idea-impl")
	r.age(t)
	id := r.idleSession(t)
	web := cleanRig{h: r.f.H, base: servertest.WebBase(r.f.Base), cookie: r.f.Ck}

	job := web.clean(t, ops.CleanupCleanRequest{Rows: []ops.CleanupCleanRow{{
		ID: "proj:epic:idea", Project: "proj",
		Parts: []ops.CleanupCleanPart{{Kind: ops.CleanupKindChat, Name: id}},
	}}})

	if got := stayed(job); got["proj:epic:idea"] != "No longer proven merged" {
		t.Errorf("stayed = %v, want the epic row: No longer proven merged", got)
	}
	if live := r.f.Live(t); len(live) != 1 {
		t.Errorf("live = %+v, want the Design session", live)
	}
}

func TestCleanupClean_ADesignSessionOfARetroBlockedRowStaysWithTheRetroReason(t *testing.T) {
	r := startDesignRig(t)
	mergedWorktree(t, r.repo, "idea-impl")
	r.age(t)
	id := r.idleSession(t)
	servertest.WriteTicketWith(t, r.store, "proj", "one-offs", "01", "retro",
		servertest.TicketOpts{Type: "evolve", Unique: "evolve:proj/idea"})
	web := cleanRig{h: r.f.H, base: servertest.WebBase(r.f.Base), cookie: r.f.Ck}

	job := web.clean(t, ops.CleanupCleanRequest{Rows: []ops.CleanupCleanRow{{
		ID: "proj:epic:idea", Project: "proj",
		Parts: []ops.CleanupCleanPart{{Kind: ops.CleanupKindChat, Name: id}},
	}}})

	want := "the Retro proj:one-offs/01 of idea is not finished; wait for it or cancel it"
	if got := stayed(job); got["proj:epic:idea"] != want {
		t.Errorf("stayed = %v, want the epic row: %s", got, want)
	}
}

func TestCleanupEpics_ADesignSessionThatStillWorksHidesTheRow(t *testing.T) {
	r := startDesignRig(t)
	mergedWorktree(t, r.repo, "idea-impl")
	mergedWorktree(t, r.repo, "idea-design")
	r.age(t)
	id := r.idleSession(t)
	reportState(r.f.Ctx, t, r.f.H, r.f.Evs, id, wire.SessionWorking)
	ageStatus(t, r.f.H, id)

	assertRows(t, r.f.H, map[string]string{})
}

func TestCleanupEpics_AFreshCommitOnTheDesignBranchKeepsTheDesignOff(t *testing.T) {
	r := startDesignRig(t)
	mergedWorktree(t, r.repo, "idea-impl")
	design := mergedWorktree(t, r.repo, "idea-design")
	r.age(t)
	gitIn(t, design, "commit", "--allow-empty", "-m", "fresh")

	assertRows(t, r.f.H, map[string]string{})
}

// partsOf drops the state tokens, which follow the temp paths of a run.
func partsOf(rows []ops.CleanupRow, id string) []ops.CleanupPart {
	i := slices.IndexFunc(rows, func(r ops.CleanupRow) bool { return r.ID == id })
	if i < 0 {
		return nil
	}
	parts := slices.Clone(rows[i].Parts)
	for j := range parts {
		parts[j].Token = ""
	}
	return parts
}

func TestCleanupEpics_ADesignWithItsSlicesIsOneRow(t *testing.T) {
	r := startDesignRig(t)
	slice := mergedWorktree(t, r.repo, "idea-impl")
	design := mergedWorktree(t, r.repo, "idea-design")
	r.age(t)
	id := r.idleSession(t)

	live := r.f.Live(t)
	if len(live) != 1 || live[0].Status.State != wire.SessionIdle || live[0].Name == "" {
		t.Fatalf("live = %+v, want the one Idle session, with a name", live)
	}
	rows := allRows(t, r.f.H)
	want := map[string]string{"proj:epic:idea": "safe: Finished, work is on main"}
	if got := rowReasons(rows); !maps.Equal(got, want) {
		t.Fatalf("rows = %v, want %v", got, want)
	}
	wantParts := []ops.CleanupPart{
		{Kind: ops.CleanupKindWorktree, Name: resolved(t, design), Ticked: true},
		{Kind: ops.CleanupKindBranch, Name: "idea-design", Ticked: true},
		{Kind: ops.CleanupKindWorktree, Name: resolved(t, slice), Ticked: true},
		{Kind: ops.CleanupKindBranch, Name: "idea-impl", Ticked: true},
		{Kind: ops.CleanupKindChat, Name: id, DisplayName: live[0].Name, Ticked: true},
		{Kind: ops.CleanupKindEpic, Name: "idea", Ticked: true},
	}
	got := partsOf(rows, "proj:epic:idea")
	// The scan's order of worktrees is not part of the row.
	slices.SortFunc(got, comparePartKinds)
	slices.SortFunc(wantParts, comparePartKinds)
	if !slices.Equal(got, wantParts) {
		t.Errorf("parts = %+v, want %+v", got, wantParts)
	}
}

func comparePartKinds(a, b ops.CleanupPart) int {
	return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Name, b.Name))
}

func TestCleanupEpics_AStarredDesignSessionHidesIt(t *testing.T) {
	r := startDesignRig(t)
	mergedWorktree(t, r.repo, "idea-impl")
	mergedWorktree(t, r.repo, "idea-design")
	r.age(t)
	id := r.idleSession(t)
	r.f.Star(t, "proj:idea")

	assertRows(t, r.f.H, map[string]string{"proj:chat:" + id: "your-call: Starred"})
}

func TestCleanupEpics_ADirtyIterationWorktreeStaysUntickedWithItsReason(t *testing.T) {
	r := newEpicRig(t)
	r.ticket(t, "landed", "done")
	mergedWorktree(t, r.repo, "landed")
	iter := filepath.Join(t.TempDir(), "iter")
	gitIn(t, r.repo, "worktree", "add", "-b", "ralph-loop/landed-item-01", iter, "landed")
	writeAged(t, filepath.Join(iter, "scratch.txt"))
	h := r.start(t)

	parts := partsOf(allRows(t, h), "proj:epic:landed")
	want := ops.CleanupPart{Kind: ops.CleanupKindWorktree, Name: resolved(t, iter), Stays: "Uncommitted changes in 1 file", Lost: "Uncommitted changes in 1 file"}
	if !slices.Contains(parts, want) {
		t.Errorf("parts = %+v, want %+v among them", parts, want)
	}
	// git cannot delete the branch while this worktree holds it.
	if slices.ContainsFunc(parts, func(p ops.CleanupPart) bool { return p.Name == "ralph-loop/landed-item-01" }) {
		t.Errorf("parts = %+v, want no branch part for the worktree that stays", parts)
	}
}

// writeAged writes an untracked file that does not count as recent use.
func writeAged(t *testing.T, path string) {
	t.Helper()
	old, err := time.Parse(time.RFC3339, testutil.AgedDate)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
}

func TestCleanupEpics_APartUsedInTheLastSevenDaysCannotBeTicked(t *testing.T) {
	r := newEpicRig(t)
	r.ticket(t, "landed", "done")
	wt := mergedWorktree(t, r.repo, "landed")
	// The merge time keeps the epic quiet while its worktree is in use.
	if err := epicstamp.StampEpicFields(filepath.Join(r.store, "proj", "landed"), map[string]any{"merged_at": testutil.AgedDate}); err != nil {
		t.Fatal(err)
	}
	h := r.start(t)
	if err := os.WriteFile(filepath.Join(wt, "scratch.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	parts := partsOf(allRows(t, h), "proj:epic:landed")
	want := ops.CleanupPart{Kind: ops.CleanupKindWorktree, Name: resolved(t, wt), Untickable: true, Stays: "Used in the last 7 days"}
	if !slices.Contains(parts, want) {
		t.Errorf("parts = %+v, want %+v among them", parts, want)
	}
}
