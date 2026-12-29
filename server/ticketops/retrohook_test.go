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

// Large: a completed and merged epic could file no retro; only a whole epic run reaches the hook.
func TestRetroHook_SubmitsAfterTheEpicMerges(t *testing.T) {
	t.Parallel()
	f := retroFixture(t, rigs.WithEvolve(config.EvolveContributor))
	if got := f.completeEpic(t); len(got) != 1 {
		t.Errorf("retros = %v, want one", got)
	}
}

// Large: a completion path could file a retro without reading the evolve setting; only a whole epic run shows the hook's real call.
func TestRetroHook_NothingWhenEvolveIsOff(t *testing.T) {
	t.Parallel()
	f := retroFixture(t, rigs.WithEvolve(config.EvolveOff))
	if got := f.completeEpic(t); len(got) != 0 {
		t.Errorf("retros = %v, want none", got)
	}
}

// Large: the hook could read only the server's evolve setting and ignore the project's opt-out; a unit test of the config
// cannot see which one the completion path reads.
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

// Large: the completion path could hand the hook an epic without its evolved_at stamp and file a second retro; only a whole
// epic run shows what the hook is given.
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

// Large: a maintainer with no gx project could get an outbox created or a retro filed anyway; only the hook run by a real
// completion against the server's projects shows it.
func TestRetroHook_MaintainerWithoutAGxProjectSubmitsNothing(t *testing.T) {
	t.Parallel()
	f := retroFixture(t, rigs.WithEvolve(config.EvolveMaintainer))
	if got := f.completeEpic(t); len(got) != 0 {
		t.Errorf("retros = %v, want none", got)
	}
}

// Large: the outbox project could be missing or get the wrong vcs; only a real epic completion creates it.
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

// Large: a maintainer's retro could be dropped because the server does not find the gx project; only a whole epic run
// against the server's project index shows it.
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

// Large: the needs-rebase pause path could skip the retro; only a main that really moved during the run reaches that path.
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

// Large: the retro could be tied to the merge and never filed when auto fast-forward is off; only a whole epic run takes
// that completion path.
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
// Large: the merge-error pause path could skip the retro; only git really refusing to overwrite an untracked file reaches it.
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
