package ticketops_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/epicstamp"
	"github.com/elentok/gx/tickets/ticketmigrate"
)

type schedFixture struct{ *servertest.SchedFixture }

// completeEpic runs the fixture's epic to completion and returns the retro
// one-off epics the hook submitted in the project by then.
func (f *schedFixture) completeEpic(t *testing.T) []string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs := f.QueueEpic(ctx, t, "01")
	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "")
	retros, err := filepath.Glob(filepath.Join(f.Store, "proj", queue.OneOffsEpic, "issues", "*-evolve-"+schedEpic+"-*.md"))
	if err != nil {
		t.Fatal(err)
	}
	return retros
}

func retroFixture(t *testing.T, opts ...func(*server.Config)) *schedFixture {
	t.Helper()
	return &schedFixture{servertest.RetroFixture(t, opts...)}
}

// Large: the hook fires only when a whole epic really completes and merges, so a unit test cannot see a missing retro.
func TestRetroHook_SubmitsAfterTheEpicMerges(t *testing.T) {
	t.Parallel()
	f := retroFixture(t, rigs.WithEvolve(config.EvolveContributor))
	if got := f.completeEpic(t); len(got) != 1 {
		t.Errorf("retros = %v, want one", got)
	}
}

// Large: the hook must stay silent through a whole real epic completion when evolve is off.
func TestRetroHook_NothingWhenEvolveIsOff(t *testing.T) {
	t.Parallel()
	f := retroFixture(t, rigs.WithEvolve(config.EvolveOff))
	if got := f.completeEpic(t); len(got) != 0 {
		t.Errorf("retros = %v, want none", got)
	}
}

// Large: the project's opt-out must hold through a whole real epic completion, which a unit test of the config cannot see.
func TestRetroHook_NothingWhenTheProjectOptedOut(t *testing.T) {
	t.Parallel()
	f := retroFixture(t, rigs.WithEvolve(config.EvolveContributor))
	dir := filepath.Join(f.Store, "proj")
	pf, err := config.ReadProjectFile(dir)
	if err != nil {
		t.Fatal(err)
	}
	no := false
	pf.Evolve = &no
	if err := ticketmigrate.WriteProjectFile(dir, pf); err != nil {
		t.Fatal(err)
	}
	if got := f.completeEpic(t); len(got) != 0 {
		t.Errorf("retros = %v, want none", got)
	}
}

// Large: the evolved stamp must stop a second retro through a whole real epic completion.
func TestRetroHook_NothingWhenTheEpicWasAlreadyEvolved(t *testing.T) {
	t.Parallel()
	f := retroFixture(t, rigs.WithEvolve(config.EvolveContributor))
	if err := epicstamp.StampEpicFields(filepath.Join(f.Store, "proj", schedEpic), map[string]any{"evolved_at": time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	if got := f.completeEpic(t); len(got) != 0 {
		t.Errorf("retros = %v, want none", got)
	}
}

// Large: a maintainer with no gx project must submit nothing through a whole real epic completion.
func TestRetroHook_MaintainerWithoutAGxProjectSubmitsNothing(t *testing.T) {
	t.Parallel()
	f := retroFixture(t, rigs.WithEvolve(config.EvolveMaintainer))
	if got := f.completeEpic(t); len(got) != 0 {
		t.Errorf("retros = %v, want none", got)
	}
}

// Large: the outbox project exists only after a real epic completion, so a unit test cannot see it missing or with the wrong vcs.
func TestRetroHook_ContributorCreatesTheOutboxProject(t *testing.T) {
	t.Parallel()
	f := retroFixture(t, rigs.WithEvolve(config.EvolveContributor))
	if got := f.completeEpic(t); len(got) != 1 {
		t.Fatalf("retros = %v, want one", got)
	}
	pf, err := config.ReadProjectFile(filepath.Join(f.Store, "gx"))
	if err != nil {
		t.Fatalf("outbox project not created: %v", err)
	}
	if pf.VCS == nil || *pf.VCS != config.VCSNone {
		t.Errorf("outbox vcs = %v, want none", pf.VCS)
	}
}

// Large: a maintainer's retro must reach the gx project through a whole real epic completion.
func TestRetroHook_MaintainerWithAGxProjectSubmits(t *testing.T) {
	t.Parallel()
	f := retroFixture(t, rigs.WithEvolve(config.EvolveMaintainer))
	if err := os.MkdirAll(filepath.Join(f.Store, "gx"), 0o755); err != nil {
		t.Fatal(err)
	}
	servertest.SetProjectRepo(t, f.Store, "gx", f.Repo)
	if got := f.completeEpic(t); len(got) != 1 {
		t.Errorf("retros = %v, want one", got)
	}
}

// Large: a merge that needs a rebase pauses the root, and the retro must still be submitted after that real outcome.
func TestRetroHook_SubmitsWhenTheMergeNeedsARebase(t *testing.T) {
	t.Parallel()
	f := newSchedFixture(t, atMergeCap(map[string]servertest.TicketOpts{"01": {}}), func(f *servertest.SchedFixture, p *servertest.Turn, id string) {
		if strings.Contains(p.Address, ":one-offs/") {
			return
		}
		commitWork(t, p, id)
		testutil.WriteFile(t, f.Repo, "moved.txt", "moved")
		testutil.CommitAll(t, f.Repo, "main moves on")
	}, rigs.WithEvolve(config.EvolveContributor))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs := f.QueueEpic(ctx, t, "01")
	servertest.WaitForEvent(ctx, t, evs, wire.EventRootPaused, "")

	if got := f.RetrosAfter(t); len(got) != 1 {
		t.Errorf("retros = %v, want one", got)
	}
}

// Large: with auto fast-forward off the epic completes without a merge, and the retro must still be submitted.
func TestRetroHook_SubmitsWhenAutoFFMergeIsOff(t *testing.T) {
	t.Parallel()
	f := retroFixture(t, rigs.WithEvolve(config.EvolveContributor))
	servertest.SetProjectRepoNoAutoMerge(t, f.Store, "proj", f.Repo)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs := f.QueueEpic(ctx, t, "01")
	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "")

	if got := f.RetrosAfter(t); len(got) != 1 {
		t.Errorf("retros = %v, want one", got)
	}
}

// A merge error pauses the root, and that pause is the epic's final outcome.
//
// Large: a real merge failure from an untracked file pauses the root, and the retro must still be submitted.
func TestRetroHook_SubmitsWhenTheMergeErrors(t *testing.T) {
	t.Parallel()
	f := newSchedFixture(t, map[string]servertest.TicketOpts{"01": {}}, func(f *servertest.SchedFixture, p *servertest.Turn, id string) {
		if strings.Contains(p.Address, ":one-offs/") {
			return
		}
		commitWork(t, p, id)
		// An untracked file the fast-forward would overwrite fails the merge.
		testutil.WriteFile(t, f.Repo, "01.txt", "untracked")
	}, rigs.WithEvolve(config.EvolveContributor))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs := f.QueueEpic(ctx, t, "01")
	servertest.WaitForEvent(ctx, t, evs, wire.EventRootPaused, "")

	if got := f.RetrosAfter(t); len(got) != 1 {
		t.Errorf("retros = %v, want one", got)
	}
}
