package designs_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"

	"github.com/elentok/gx/server"
)

// openDesignWorktree opens the map before Branch and returns its design
// worktree and session id; the design branch has one commit when commit is set.
func (f designsFixture) openDesignWorktree(t *testing.T, commit bool) (dir, id string) {
	t.Helper()
	res := f.open(t, "proj:map", false)
	if res.Refused || res.Session == nil {
		t.Fatalf("open = %+v", res)
	}
	dir, _ = readMeta(t, f.h, res.Session.ID)["dir"].(string)
	// The open's stamp write is rescanned after a debounce; a rescan that lands
	// after the test moves the step would take the new step as its baseline.
	if err := f.h.Client.Tickets.Changed(f.ctx, "proj:map"); err != nil {
		t.Fatal(err)
	}
	if commit {
		if err := os.WriteFile(filepath.Join(dir, "design.md"), []byte("design\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		gitOut(t, dir, "add", "design.md")
		gitOut(t, dir, "commit", "-m", "design work")
	}
	return dir, res.Session.ID
}

func (f designsFixture) stop(t *testing.T, id string) {
	t.Helper()
	if _, err := f.h.Client.Sessions.Stop(f.ctx, id); err != nil {
		t.Fatal(err)
	}
	// Stop returns before the session reads as exited, and a cleanup that scans
	// in that gap sees a live session and keeps the worktree without a warning.
	waitFor(t, func() bool { return f.sessionExited(t, id) })
}

func (f designsFixture) serverLog(t *testing.T) string {
	t.Helper()
	b, _ := os.ReadFile(server.LogPath(f.h.StateDir))
	return string(b)
}

func (f designsFixture) waitForCleanupWarning(t *testing.T) {
	t.Helper()
	waitFor(t, func() bool {
		log := f.serverLog(t)
		return strings.Contains(log, "design cleanup kept") && strings.Contains(log, "proj:map")
	})
}

func (f designsFixture) waitForLog(t *testing.T, msg string, n int) {
	t.Helper()
	waitFor(t, func() bool { return strings.Count(f.serverLog(t), msg) >= n })
}

func (f designsFixture) designGone(t *testing.T, dir string) bool {
	t.Helper()
	_, err := os.Stat(dir)
	return os.IsNotExist(err) && gitOut(t, f.repo, "branch", "--list", "map-design") == ""
}

func (f designsFixture) designKept(t *testing.T, dir string) bool {
	t.Helper()
	_, err := os.Stat(dir)
	return err == nil && gitOut(t, f.repo, "branch", "--list", "map-design") != ""
}

func TestDesignCleanup_SessionExitAfterBranchRemovesWorktreeAndBranch(t *testing.T) {
	t.Parallel()
	f := startDesignsAt(t, "create-tickets")
	dir, id := f.openDesignWorktree(t, true)
	gitOut(t, f.repo, "branch", "map-impl", "map-design")
	f.stop(t, id)
	waitFor(t, func() bool { return f.designGone(t, dir) })
}

// A Design renamed after its branches were made keeps them: its worktree and
// branch are foo-design, and its design commits are checked against foo-impl.
func TestDesignCleanup_RenamedDesignUsesBranchNameBranches(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "map", "01", "first", "")
	servertest.WriteTicket(t, store, "proj", "map-impl", "01", "first", "")
	fm := "---\nkind: map\ndesign_step: create-tickets\nbranch_name: foo\n---\n"
	if err := os.WriteFile(filepath.Join(store, "proj", "map", "ticket.md"), []byte(fm), 0o644); err != nil {
		t.Fatal(err)
	}
	f := startDesignsIn(t, store)
	dir, id := f.openDesignWorktree(t, true)
	if filepath.Base(dir) != "foo-design" {
		t.Fatalf("design worktree = %s, want foo-design", dir)
	}
	gitOut(t, f.repo, "branch", "foo-impl", "foo-design")
	f.stop(t, id)
	waitFor(t, func() bool {
		_, err := os.Stat(dir)
		return os.IsNotExist(err) && gitOut(t, f.repo, "branch", "--list", "foo-design") == ""
	})
}

// The Design merges into the first Slice's branch, so a later Slice's branch
// holding the patch does not count, and the first one holding it does.
func TestDesignCleanup_TwoSlicesChecksPatchesAgainstTheFirstSliceBranch(t *testing.T) {
	t.Parallel()
	t.Run("patch only in the later slice keeps the design", func(t *testing.T) {
		f := startTwoSlicesAt(t, "create-tickets")
		dir, id := f.openDesignWorktree(t, false)
		gitOut(t, f.repo, "branch", "map-a", "map-design")
		if err := os.WriteFile(filepath.Join(dir, "late.md"), []byte("late\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		gitOut(t, dir, "add", "late.md")
		gitOut(t, dir, "commit", "-m", "late design work")
		gitOut(t, f.repo, "branch", "map-b", "map-design")
		f.stop(t, id)
		f.waitForCleanupWarning(t)
		if !f.designKept(t, dir) {
			t.Errorf("design worktree or branch removed")
		}
		if log := f.serverLog(t); !strings.Contains(log, "not in map-a") {
			t.Errorf("warning does not name map-a:\n%s", log)
		}
	})
	t.Run("patch in the first slice removes the design", func(t *testing.T) {
		f := startTwoSlicesAt(t, "create-tickets")
		dir, id := f.openDesignWorktree(t, true)
		gitOut(t, f.repo, "branch", "map-a", "map-design")
		f.stop(t, id)
		waitFor(t, func() bool { return f.designGone(t, dir) })
	})
}

func TestDesignCleanup_RebasedImplBranchCountsAsMerged(t *testing.T) {
	t.Parallel()
	f := startDesignsAt(t, "create-tickets")
	dir, id := f.openDesignWorktree(t, true)
	if err := os.WriteFile(filepath.Join(f.repo, "t.txt"), []byte("trunk\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitOut(t, f.repo, "add", "t.txt")
	gitOut(t, f.repo, "commit", "-m", "trunk change")
	trunk := gitOut(t, f.repo, "rev-parse", "--abbrev-ref", "HEAD")
	gitOut(t, f.repo, "checkout", "-b", "map-impl")
	gitOut(t, f.repo, "cherry-pick", "map-design")
	gitOut(t, f.repo, "checkout", trunk)
	f.stop(t, id)
	waitFor(t, func() bool { return f.designGone(t, dir) })
}

func TestDesignCleanup_DirtyWorktreeKeepsBothAndWarns(t *testing.T) {
	t.Parallel()
	f := startDesignsAt(t, "create-tickets")
	dir, id := f.openDesignWorktree(t, true)
	gitOut(t, f.repo, "branch", "map-impl", "map-design")
	if err := os.WriteFile(filepath.Join(dir, "wip.md"), []byte("wip\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.stop(t, id)
	f.waitForCleanupWarning(t)
	if !f.designKept(t, dir) {
		t.Errorf("design worktree or branch removed")
	}
}

func TestDesignCleanup_UnmergedDesignCommitKeepsBothAndWarns(t *testing.T) {
	t.Parallel()
	f := startDesignsAt(t, "create-tickets")
	dir, id := f.openDesignWorktree(t, false)
	gitOut(t, f.repo, "branch", "map-impl", "map-design")
	if err := os.WriteFile(filepath.Join(dir, "late.md"), []byte("late\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitOut(t, dir, "add", "late.md")
	gitOut(t, dir, "commit", "-m", "late design work")
	f.stop(t, id)
	f.waitForCleanupWarning(t)
	if !f.designKept(t, dir) {
		t.Errorf("design worktree or branch removed")
	}
}

func TestDesignCleanup_GitErrorKeepsBothAndWarns(t *testing.T) {
	t.Parallel()
	f := startDesignsAt(t, "create-tickets")
	dir, id := f.openDesignWorktree(t, true)
	ticketMD := filepath.Join(f.h.TicketStore, "proj", "map", "ticket.md")
	if err := os.WriteFile(ticketMD, []byte("---\nkind: map\ndesign_step: branch\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.stop(t, id)
	f.waitForCleanupWarning(t)
	if !f.designKept(t, dir) {
		t.Errorf("design worktree or branch removed")
	}
}

func TestDesignCleanup_DesignOpenAfterBranchRunsTheCheck(t *testing.T) {
	t.Parallel()
	f := startDesignsAt(t, "create-tickets")
	dir, id := f.openDesignWorktree(t, true)
	f.stop(t, id)
	gitOut(t, f.repo, "branch", "map-impl", "map-design")
	if !f.designKept(t, dir) {
		t.Fatalf("design worktree or branch removed before the open")
	}
	if res := f.open(t, "proj:map", false); res.Refused || res.Session == nil {
		t.Fatalf("open = %+v", res)
	}
	waitFor(t, func() bool { return f.designGone(t, dir) })
}

func (f designsFixture) setDesignStepBranch(t *testing.T) { f.setDesignStep(t, "branch") }

func (f designsFixture) setDesignStep(t *testing.T, step string) {
	t.Helper()
	ticketMD := filepath.Join(f.h.TicketStore, "proj", "map", "ticket.md")
	// Rename, not WriteFile: a truncating write can be rescanned half-written
	// as an empty step, and the next rescan then sees a fresh transition.
	tmp := ticketMD + ".tmp"
	old, err := os.ReadFile(ticketMD)
	if err != nil {
		t.Fatal(err)
	}
	// Keep the rest of the entry (a Slice list); only the step line changes.
	var kept []string
	for _, line := range strings.Split(string(old), "\n") {
		if !strings.HasPrefix(line, "design_step:") {
			kept = append(kept, line)
		}
	}
	body := strings.Replace(strings.Join(kept, "\n"), "kind: map\n", "kind: map\ndesign_step: "+step+"\n", 1)
	if err := os.WriteFile(tmp, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, ticketMD); err != nil {
		t.Fatal(err)
	}
	// Rescan now, not when the file watcher or the backstop poll gets to it.
	if err := f.h.Client.Tickets.Changed(f.ctx, "proj:map"); err != nil {
		t.Fatal(err)
	}
}

func TestDesignCleanup_StepMovingToBranchRemovesWithoutSessionExit(t *testing.T) {
	t.Parallel()
	f := startDesignsAt(t, "create-tickets")
	dir, id := f.openDesignWorktree(t, true)
	f.stop(t, id)
	gitOut(t, f.repo, "branch", "map-impl", "map-design")
	if !f.designKept(t, dir) {
		t.Fatalf("design worktree or branch removed before the step moved")
	}
	f.setDesignStepBranch(t)
	// The watch is only a hint; rescan now instead of waiting on it. Tests that
	// count checks leave this out: a second concurrent rescan would be a second check.
	if err := f.h.Client.Tickets.Changed(f.ctx, "proj:map"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return f.designGone(t, dir) })
}

func TestDesignCleanup_StepMovingToBranchWithDirtyWorktreeKeepsBothAndWarns(t *testing.T) {
	t.Parallel()
	f := startDesignsAt(t, "create-tickets")
	dir, id := f.openDesignWorktree(t, true)
	f.stop(t, id)
	gitOut(t, f.repo, "branch", "map-impl", "map-design")
	if err := os.WriteFile(filepath.Join(dir, "wip.md"), []byte("wip\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.setDesignStepBranch(t)
	f.waitForCleanupWarning(t)
	if !f.designKept(t, dir) {
		t.Errorf("design worktree or branch removed")
	}
}

// Large: a rescan could run the check again, which needs the live scan loop on real files.
func TestDesignCleanup_RescanWithoutStepChangeDoesNotCheckAgain(t *testing.T) {
	t.Parallel()
	f := startDesignsAt(t, "create-tickets", func(c *server.Config) { c.SessionExitCleanupDelay = 600 * time.Millisecond })
	dir, id := f.openDesignWorktree(t, true)
	f.stop(t, id)
	// The session-exit cleanup runs after the exit is saved, so the live count
	// is no signal. Let it finish before the branch and the edit exist, or it
	// could be the one that warns, or later removes the worktree.
	f.waitForLog(t, "design cleanup checked", 1)
	gitOut(t, f.repo, "branch", "map-impl", "map-design")
	wip := filepath.Join(dir, "wip.md")
	if err := os.WriteFile(wip, []byte("wip\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.setDesignStepBranch(t)
	f.waitForCleanupWarning(t)
	if err := os.Remove(wip); err != nil {
		t.Fatal(err)
	}
	// The rescan notices a step change before it starts a cleanup, so once it
	// returns, no second check is on its way.
	f.setDesignStepBranch(t)
	if n := strings.Count(f.serverLog(t), "design step moved past branch"); n != 1 {
		t.Errorf("step moved past branch %d times, want 1", n)
	}
	if !f.designKept(t, dir) {
		t.Errorf("an unchanged step ran the cleanup check again")
	}
}

func TestDesignCleanup_LiveSessionKeepsTheWorktree(t *testing.T) {
	t.Parallel()
	f := startDesignsAt(t, "create-tickets")
	dir, _ := f.openDesignWorktree(t, true)
	gitOut(t, f.repo, "branch", "map-impl", "map-design")
	if res := f.open(t, "proj:map", false); res.Refused || res.Session == nil {
		t.Fatalf("open = %+v", res)
	}
	if !f.designKept(t, dir) {
		t.Errorf("design worktree or branch removed under a live session")
	}
}

func (f designsFixture) sessionExited(t *testing.T, id string) bool {
	t.Helper()
	snap, err := f.h.Client.Snapshot(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range snap.Sessions {
		if s.ID == id {
			return s.Status.State == wire.SessionExited
		}
	}
	return false
}

func TestDesignCleanup_StepMovingToDoneStopsTheLiveDesignSession(t *testing.T) {
	t.Parallel()
	f := startDesignsAt(t, "create-tickets")
	dir, _ := f.openDesignWorktree(t, true)
	res := f.open(t, "proj:map", false)
	if res.Refused || res.Session == nil {
		t.Fatalf("open = %+v", res)
	}
	gitOut(t, f.repo, "branch", "map-impl", "map-design")
	f.setDesignStep(t, "done")
	waitFor(t, func() bool { return f.sessionExited(t, res.Session.ID) })
	waitFor(t, func() bool { return f.designGone(t, dir) })
}

// The session exit and the rescan can both clean up one map at once.
func TestDesignCleanup_ConcurrentCallsRemoveBothWithoutWarning(t *testing.T) {
	t.Parallel()
	f := startDesignsAt(t, "create-tickets")
	dir, id := f.openDesignWorktree(t, true)
	f.stop(t, id)
	// The session-exit cleanup must end before map-impl makes it remove anything.
	f.waitForLog(t, "design cleanup checked", 1)
	gitOut(t, f.repo, "branch", "map-impl", "map-design")

	start := make(chan struct{})
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			<-start
			f.h.Server.Designs().CleanupDesign("proj", "map")
		})
	}
	close(start)
	wg.Wait()

	if !f.designGone(t, dir) {
		t.Errorf("design worktree or branch kept")
	}
	if log := f.serverLog(t); strings.Contains(log, "design cleanup kept") {
		t.Errorf("a concurrent cleanup warned:\n%s", log)
	}
}

// waitNoProcess waits until the session's agent process and holder are gone.
func (f designsFixture) waitNoProcess(t *testing.T, id string, child int) {
	t.Helper()
	waitFor(t, func() bool { return f.sessionExited(t, id) })
	waitFor(t, func() bool { return errors.Is(syscall.Kill(child, 0), syscall.ESRCH) })
	waitFor(t, func() bool {
		_, err := holder.DialHolder(filepath.Join(f.h.SessionsDir, id))
		return err != nil
	})
}

// Seam: a stopped design session leaves no holder and no agent process.
func TestDesignCleanup_StoppedDesignSessionLeavesNoProcess(t *testing.T) {
	t.Parallel()
	f := startDesignsAt(t, "create-tickets")
	_, id := f.openDesignWorktree(t, true)
	child := servertest.WaitForHolder(t, filepath.Join(f.h.SessionsDir, id)).ChildPID()
	f.stop(t, id)
	f.waitNoProcess(t, id, child)
}

// Seam: a design that reaches done is stopped, and its holder and agent go.
func TestDesignCleanup_FinishedDesignSessionLeavesNoProcess(t *testing.T) {
	t.Parallel()
	f := startDesignsAt(t, "create-tickets")
	_, id := f.openDesignWorktree(t, true)
	child := servertest.WaitForHolder(t, filepath.Join(f.h.SessionsDir, id)).ChildPID()
	gitOut(t, f.repo, "branch", "map-impl", "map-design")
	f.setDesignStep(t, "done")
	f.waitNoProcess(t, id, child)
}

func TestDesignCleanup_StepMovingToBranchLeavesTheLiveDesignSession(t *testing.T) {
	t.Parallel()
	f := startDesignsAt(t, "create-tickets")
	f.openDesignWorktree(t, true)
	res := f.open(t, "proj:map", false)
	if res.Refused || res.Session == nil {
		t.Fatalf("open = %+v", res)
	}
	f.setDesignStepBranch(t)
	f.waitForLog(t, "design step moved past branch", 1)
	if f.sessionExited(t, res.Session.ID) {
		t.Errorf("the design session was stopped at the branch step")
	}
}
