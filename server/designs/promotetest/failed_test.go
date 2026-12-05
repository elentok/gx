package promotetest

import (
	"os"
	"strings"
	"testing"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
)

// failedPromote is a Design whose promote failed after it stopped the session:
// git refuses to remove a locked worktree.
func failedPromote(t *testing.T) promoteFixture {
	t.Helper()
	f := startPromote(t)
	servertest.GitOut(t, f.Repo, "worktree", "lock", f.worktree)
	if res, err := f.promote(t, "proj:idea", "what we found"); err == nil {
		t.Fatalf("promote = %+v, want an error", res)
	}
	return f
}

func (f promoteFixture) detail(t *testing.T) wire.EpicDetail {
	t.Helper()
	d, err := f.H.Client.Reads.EpicDetail(f.Ctx, "proj:idea")
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func (f promoteFixture) assertPromoteError(t *testing.T) {
	t.Helper()
	if d := f.detail(t); !strings.Contains(d.PromoteError, "locked") || d.NamesInitiative {
		t.Errorf("detail error = %q, names initiative = %v, want the locked worktree error on a Design", d.PromoteError, d.NamesInitiative)
	}
}

func (f promoteFixture) assertNoPromoteError(t *testing.T) {
	t.Helper()
	if d := f.detail(t); d.PromoteError != "" {
		t.Errorf("detail error = %q, want none", d.PromoteError)
	}
}

func (f promoteFixture) unlock(t *testing.T) {
	t.Helper()
	servertest.GitOut(t, f.Repo, "worktree", "unlock", f.worktree)
}

func TestFailedPromoteKeepsTheDesignAndShowsTheError(t *testing.T) {
	f := startPromote(t)
	branch := strings.TrimSpace(servertest.GitOut(t, f.worktree, "rev-parse", "--abbrev-ref", "HEAD"))
	servertest.GitOut(t, f.Repo, "worktree", "lock", f.worktree)

	if res, err := f.promote(t, "proj:idea", "what we found"); err == nil {
		t.Fatalf("promote = %+v, want an error", res)
	}

	for _, path := range []string{f.mapDir, f.worktree} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("%s is gone: %v", path, err)
		}
	}
	servertest.GitOut(t, f.Repo, "rev-parse", "--verify", branch)
	servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, f.session, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionExited })
	assertNoCopy(t, f.project)
	f.assertPromoteError(t)

	if res := f.Open(t, "proj:idea", false); res.Refused || res.Session == nil {
		t.Fatalf("open after the failure = %+v", res)
	}
	f.assertPromoteError(t)
}

func TestFailedPromoteErrorIsCleared(t *testing.T) {
	t.Run("by a restart", func(t *testing.T) {
		f := failedPromote(t)
		f.assertPromoteError(t)
		f.H.Restart(t)
		f.assertNoPromoteError(t)
		if f.initiative() != "" {
			t.Error("the restart promoted the Design")
		}
	})
	t.Run("by deleting the Design", func(t *testing.T) {
		f := failedPromote(t)
		f.assertPromoteError(t)
		f.unlock(t)
		res, err := f.H.Client.Sessions.DeleteDesign(f.Ctx, wire.DesignDeleteRequest{Epic: "proj:idea"})
		if err != nil || res.Refused {
			t.Fatalf("delete = %+v, %v", res, err)
		}
		res, err = f.H.Client.Sessions.OpenDesign(f.Ctx, wire.DesignOpenRequest{Epic: "idea", NewDesign: true, Idea: "again", Project: "proj"})
		if err != nil || res.Refused {
			t.Fatalf("new design = %+v, %v", res, err)
		}
		f.assertNoPromoteError(t)
	})
	t.Run("by a promote that succeeds", func(t *testing.T) {
		f := failedPromote(t)
		f.assertPromoteError(t)
		f.unlock(t)
		if res, err := f.promote(t, "proj:idea", "what we found"); err != nil || !res.EpicCreated {
			t.Fatalf("second promote = %+v, %v", res, err)
		}
		f.assertNoPromoteError(t)
	})
}
