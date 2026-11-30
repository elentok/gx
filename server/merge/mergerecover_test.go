package merge_test

import (
	"context"
	"encoding/json"
	"github.com/elentok/gx/server/wire"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	rlmerge "github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/ralphloop/ticketops"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/schema"
)

// orphanMergeLock leaves the lock a merge that died mid-flight would: a dead
// owner, no marker.
func orphanMergeLock(t *testing.T, h *servertest.Harness, store string) string {
	t.Helper()
	// The lock root is the server's config's, not the process's.
	stateDir := filepath.Join(h.Env("XDG_STATE_HOME"), "gx")
	dir, err := rlmerge.MergeLockDirIn(stateDir, filepath.Join(store, "proj", "epic-a"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	owner, _ := json.Marshal(rlmerge.MergeLockOwner{PID: 2147483646, Time: time.Now().UTC(), Epic: "epic-a", Ticket: "01"})
	if err := os.WriteFile(filepath.Join(dir, "land.lock"), owner, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// restartAndSettle restarts the server, waits for the event the recovery
// publishes and returns the event types seen before it.
func restartAndSettle(t *testing.T, h *servertest.Harness, want string) (before []string) {
	t.Helper()
	h.Restart(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs, err := h.Client.Events(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	for ev := range evs {
		if ev.Type == want {
			return before
		}
		before = append(before, ev.Type)
	}
	log, _ := os.ReadFile(server.LogPath(h.StateDir))
	t.Fatalf("never saw %s\n%s", want, log)
	return nil
}

func startCrashedMerge(t *testing.T) (h *servertest.Harness, store, repo, lockDir string) {
	t.Helper()
	store, repo = t.TempDir(), testutil.TempRepo(t)
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.SetProjectRepo(t, store, "proj", repo)
	h = servertest.StartWithStore(t, store)
	// Down, so the lock is only seen by the server that restarts onto it.
	if err := h.Stop(); err != nil {
		t.Fatal(err)
	}
	lockDir = orphanMergeLock(t, h, store)
	return h, store, repo, lockDir
}

func TestMergeRecovery_OrphanLockForAMergedTicketFinishesIt(t *testing.T) {
	t.Parallel()
	h, store, repo, lockDir := startCrashedMerge(t)
	wt, ticketPath := leaveIteration(t, h, store, repo, "pty")
	_ = os.Remove(filepath.Join(h.StateDir, "runs.json"))
	// The merge got as far as the cherry-pick before the process died. -x keeps the
	// picked commit from hashing identically to its source within one second.
	feature := filepath.Join(filepath.Dir(wt), "epic-a")
	if out, err := exec.Command("git", "-C", feature, "cherry-pick", "-x", worktree.IterationBranch("epic-a", "01")).CombinedOutput(); err != nil {
		t.Fatalf("cherry-pick: %v\n%s", err, out)
	}

	restartAndSettle(t, h, wire.EventTicketDone)

	if tk, err := schema.ParseTicket(ticketPath); err != nil || tk.Status != schema.StatusDone {
		t.Errorf("status=%q err=%v, want done", tk.Status, err)
	}
	if _, err := os.Stat(filepath.Join(lockDir, "land.lock")); !os.IsNotExist(err) {
		t.Errorf("merge lock still there: %v", err)
	}
}

func TestMergeRecovery_OrphanLockForAnUnmergedTicketRollsBackTheHalfPick(t *testing.T) {
	t.Parallel()
	h, store, repo, lockDir := startCrashedMerge(t)
	wt, ticketPath := leaveIteration(t, h, store, repo, "pty")
	_ = os.Remove(filepath.Join(h.StateDir, "runs.json"))
	// A conflicting cherry-pick the crash left in progress.
	feature := filepath.Join(filepath.Dir(wt), "epic-a")
	testutil.WriteFile(t, feature, "agent.txt", "conflicting")
	testutil.CommitAll(t, feature, "conflict")
	_ = exec.Command("git", "-C", feature, "cherry-pick", worktree.IterationBranch("epic-a", "01")).Run()

	restartAndSettle(t, h, wire.EventMergeRolledBack)

	if err := exec.Command("git", "-C", feature, "rev-parse", "-q", "--verify", "CHERRY_PICK_HEAD").Run(); err == nil {
		t.Error("cherry-pick still in progress")
	}
	if tk, err := schema.ParseTicket(ticketPath); err != nil || tk.Status != schema.StatusClaimed {
		t.Errorf("status=%q err=%v, want claimed", tk.Status, err)
	}
	if _, err := os.Stat(filepath.Join(lockDir, "land.lock")); !os.IsNotExist(err) {
		t.Errorf("merge lock still there: %v", err)
	}
}

// conflictedMerge is a crashed merge of ticket 01 that had handed its conflict
// to a resolver: the pick is in progress in feature and child 01a is claimed.
type conflictedMerge struct {
	h                       *servertest.Harness
	repo, feature           string
	ticketPath, childTicket string
}

// startConflictedMerge stages it. With liveParent, ticket 01's run stays saved,
// with a live agent that reported finished, so the restarted server merges it
// again. Without it nothing of ticket 01's run is left to reclaim.
func startConflictedMerge(t *testing.T, liveParent bool) conflictedMerge {
	t.Helper()
	h, store, repo, _ := startCrashedMerge(t)
	wt, ticketPath := h.LeavePtyRun(t, store, repo, servertest.EpicA01, liveParent, func(wtPath string) {
		testutil.WriteFile(t, wtPath, "agent.txt", "work")
		testutil.CommitAll(t, wtPath, "agent work")
	})
	if liveParent {
		if err := schema.UpdateTicket(ticketPath, func(tk *schema.Ticket) { tk.IterationStatus = schema.IterationStatusFinished }); err != nil {
			t.Fatal(err)
		}
	} else if err := os.Remove(filepath.Join(h.StateDir, "runs.json")); err != nil {
		t.Fatal(err)
	}
	feature := filepath.Join(filepath.Dir(wt), "epic-a")
	testutil.WriteFile(t, feature, "agent.txt", "conflicting")
	testutil.CommitAll(t, feature, "conflict")
	head, err := exec.Command("git", "-C", feature, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	if err := exec.Command("git", "-C", feature, "cherry-pick", worktree.IterationBranch("epic-a", "01")).Run(); err == nil {
		t.Fatal("the cherry-pick did not conflict")
	}
	hit := runlog.Event{Type: string(events.ConflictHit), Ticket: "01", SHA: strings.TrimSpace(string(head))}
	if err := runlog.AppendEvent(filepath.Join(store, "proj"), "epic-a", hit); err != nil {
		t.Fatal(err)
	}
	servertest.WriteTicketWith(t, store, "proj", "epic-a", "01a", "conflict-resolution", servertest.TicketOpts{
		Type: string(schema.TypeConflictResolution), Parent: "01", Status: string(schema.StatusClaimed),
	})
	child := filepath.Join(store, "proj", "epic-a", "issues", "01a-conflict-resolution.md")
	return conflictedMerge{h: h, repo: repo, feature: feature, ticketPath: ticketPath, childTicket: child}
}

func parseTicket(t *testing.T, path string) schema.Ticket {
	t.Helper()
	tk, err := schema.ParseTicket(path)
	if err != nil {
		t.Fatal(err)
	}
	return tk
}

func TestMergeRecovery_ResolvedPickIsMergedOnceAfterRestart(t *testing.T) {
	t.Parallel()
	m := startConflictedMerge(t, true)
	// The resolver finished and exited while the server was down.
	testutil.WriteFile(t, m.feature, "agent.txt", "resolved")
	servertest.RunGitIn(t, m.feature, "add", "agent.txt")
	servertest.RunGitIn(t, m.feature, "-c", "core.editor=true", "cherry-pick", "--continue")

	before := restartAndSettle(t, m.h, wire.EventTicketDone)

	if slices.Contains(before, wire.EventMergeRolledBack) {
		t.Errorf("events = %v, want no %s", before, wire.EventMergeRolledBack)
	}
	if tk := parseTicket(t, m.ticketPath); tk.Status != schema.StatusDone {
		t.Errorf("parent status = %q, want done", tk.Status)
	}
	if tk := parseTicket(t, m.childTicket); tk.Status != schema.StatusDone {
		t.Errorf("child status = %q, want done", tk.Status)
	}
	if got, err := filepath.Glob(filepath.Join(filepath.Dir(m.childTicket), "*.md")); err != nil || len(got) != 2 {
		t.Errorf("tickets = %v, err = %v, want the parent and one child", got, err)
	}
	// The branch, not the feature worktree: the server removes that once the epic
	// is merged.
	out, err := exec.Command("git", "-C", m.repo, "log", "--format=%s", "epic-a").Output()
	if n := strings.Count(string(out), "agent work"); err != nil || n != 1 {
		t.Errorf("agent work commits = %d, err = %v, want 1\n%s", n, err, out)
	}
}

func pickInProgress(feature string) bool {
	return exec.Command("git", "-C", feature, "rev-parse", "-q", "--verify", "CHERRY_PICK_HEAD").Run() == nil
}

func TestMergeRecovery_LiveResolverKeepsItsPick(t *testing.T) {
	t.Parallel()
	m := startConflictedMerge(t, true)
	m.h.StartPtyAgent(t, "proj", agentrunner.StartOptions{
		Label: worktree.ConflictLabel("01a"), Epic: "epic-a", Cwd: m.feature, Kind: agentrunner.Kind("claude"),
	})

	// The reclaim follows the merge recovery, so the recovery is over by then.
	restartAndSettle(t, m.h, wire.EventReclaimed)

	if !pickInProgress(m.feature) {
		t.Error("the live resolver's cherry-pick was aborted")
	}
	if tk := parseTicket(t, m.childTicket); tk.Status != schema.StatusClaimed {
		t.Errorf("child status = %q, want claimed", tk.Status)
	}
}

func TestMergeRecovery_GoneResolverRollsBackAndPausesTheChild(t *testing.T) {
	t.Parallel()
	m := startConflictedMerge(t, false)

	restartAndSettle(t, m.h, wire.EventMergeRolledBack)

	if pickInProgress(m.feature) {
		t.Error("cherry-pick still in progress")
	}
	child := parseTicket(t, m.childTicket)
	assertPaused(t, child, schema.PauseClassRepair, schema.PauseIterationError)
	if tk := parseTicket(t, m.ticketPath); tk.Status != schema.StatusClaimed {
		t.Errorf("parent status = %q, want claimed", tk.Status)
	}
}

func TestMergeRecovery_OrphanLockWithNoEvidencePausesAmbiguousMerge(t *testing.T) {
	t.Parallel()
	h, store, _, lockDir := startCrashedMerge(t)
	ticketPath := filepath.Join(store, "proj", "epic-a", "issues", "01-first.md")
	if err := ticketops.Claim(ticketPath); err != nil {
		t.Fatal(err)
	}

	restartAndSettle(t, h, wire.EventTicketPaused)

	tk, err := schema.ParseTicket(ticketPath)
	if err != nil {
		t.Fatal(err)
	}
	assertPaused(t, tk, schema.PauseClassRepair, schema.PauseAmbiguousMerge)
	if _, err := os.Stat(filepath.Join(lockDir, "land.lock")); !os.IsNotExist(err) {
		t.Errorf("merge lock still there: %v", err)
	}
}
