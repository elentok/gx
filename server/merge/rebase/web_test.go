package rebase_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/merge/rebase"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	rlmerge "github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/sched/rebasenote"
	"github.com/elentok/gx/server/wire"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/tickets"
)

// rebaseRig is a running server over epic-a with a feature worktree and two
// ticket worktrees, and a main that moved on.
type rebaseRig struct {
	h                         *servertest.Harness
	repo, epicFile, pdir      string
	bare                      string // origin, when the rig has one
	feature, wt1, wt2         string
	featureBefore, tip1, tip2 string
	branch1, branch2          string
	hookCalls                 int
	resolveErr                error
}

type rebaseRigOpts struct {
	dirtyFeature   bool // the feature worktree edits edits.txt, which main edits too
	ticketConflict bool // ticket 02 edits edits.txt, which main edits too
	remote         bool // origin holds the epic branch
	firstDone      bool // ticket 01 is finished and waits to merge
	firstCancelled bool // ticket 01 is cancelled and still has its branch
	fakeAgent      bool // no test hook: the production conflict agent runs, as the fake agent
	agentFails     bool // with fakeAgent: the fake agent leaves the feature conflict unresolved
	serverOpts     []func(*server.Config)
}

func startRebaseRig(t *testing.T, o rebaseRigOpts) *rebaseRig {
	t.Helper()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	testutil.WriteFile(t, repo, "edits.txt", "base\n")
	if o.fakeAgent {
		// The fake resolves a stopped rebase only in a worktree carrying a worker config.
		behaviour := map[string]string{}
		if o.agentFails {
			behaviour[agentfake.ResolveKey("epic-a")] = agentfake.BehaviourResolveFail
		}
		cfg, err := json.Marshal(agentfake.WorkerConfig{Behaviour: behaviour})
		if err != nil {
			t.Fatal(err)
		}
		testutil.WriteFile(t, repo, agentfake.WorkerConfigFile, string(cfg))
	}
	testutil.CommitAll(t, repo, "add edits")
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.WriteTicket(t, store, "proj", "epic-a", "02", "second", "")
	servertest.SetProjectRepo(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store, o.serverOpts...)
	if err := h.Stop(); err != nil {
		t.Fatal(err)
	}
	r := &rebaseRig{h: h, repo: repo, pdir: filepath.Join(store, "proj"), epicFile: filepath.Join(store, "proj", "epic-a", "ticket.md")}
	r.wt1, _ = leaveIteration(t, h, store, repo, "pty")
	r.wt2, _ = h.LeaveRecordedRun(t, store, repo, servertest.Target{Project: "proj", Epic: "epic-a", Ticket: "02"}, "pty", func(wt string) {
		name := "agent2.txt"
		if o.ticketConflict {
			name = "edits.txt"
		}
		testutil.WriteFile(t, wt, name, "ticket\n")
		testutil.CommitAll(t, wt, "agent work 2")
	})
	_ = os.Remove(filepath.Join(h.StateDir, "runs.json"))
	r.feature = filepath.Join(filepath.Dir(r.wt1), "epic-a")
	r.branch1, r.branch2 = worktree.IterationBranch("epic-a", "01"), worktree.IterationBranch("epic-a", "02")
	if o.remote {
		bare := t.TempDir()
		r.bare = bare
		runGitIn(t, bare, "init", "-q", "--bare")
		runGitIn(t, repo, "remote", "add", "origin", bare)
		runGitIn(t, repo, "push", "-q", "origin", "epic-a")
	}
	if o.dirtyFeature {
		testutil.WriteFile(t, r.feature, "edits.txt", "feature\n")
	}
	r.featureBefore = gitOut(t, r.feature, "rev-parse", "HEAD")
	r.tip1, r.tip2 = gitOut(t, r.wt1, "rev-parse", "HEAD"), gitOut(t, r.wt2, "rev-parse", "HEAD")
	testutil.WriteFile(t, repo, "main.txt", "main\n")
	if o.dirtyFeature || o.ticketConflict {
		testutil.WriteFile(t, repo, "edits.txt", "main\n")
	}
	testutil.CommitAll(t, repo, "main moves on")
	testutil.WriteFile(t, filepath.Dir(r.epicFile), "ticket.md", "---\nstatus: open\n---\n")
	if o.firstDone {
		servertest.WriteTicketWith(t, store, "proj", "epic-a", "01", "first", servertest.TicketOpts{Status: "done"})
	}
	if o.firstCancelled {
		servertest.WriteTicketWith(t, store, "proj", "epic-a", "01", "first", servertest.TicketOpts{Status: "cancelled"})
	}
	h.Restart(t)
	<-h.Server.StartupDone() // the crash recovery must not see the rebasing state the action writes
	if !o.fakeAgent {
		server.RebaserOf(h.Server).SetHooks(rebase.Hooks{
			ResolveFeature: func(string) error { r.hookCalls++; return errors.New("cannot resolve") },
			ResolveTicket:  func(string, string) error { r.hookCalls++; return errors.New("cannot resolve") },
		})
	}
	return r
}

// rebase asks for the rebase and waits for its steps to settle.
func (r *rebaseRig) rebase(t *testing.T) (wire.QueueResult, error) {
	t.Helper()
	res, err := server.RebaserOf(r.h.Server).OnMain(r.req())
	if !r.h.Server.WaitSettled(30 * time.Second) {
		t.Fatal("the rebase did not settle")
	}
	return res, err
}

func (r *rebaseRig) epicMD(t *testing.T) string { return servertest.ReadFile(t, r.epicFile) }

func (r *rebaseRig) log(t *testing.T) []runlog.Event {
	t.Helper()
	evs, _, err := runlog.ReadEvents(r.pdir, "epic-a")
	if err != nil {
		t.Fatal(err)
	}
	return evs
}

func (r *rebaseRig) events(t *testing.T) map[string]int {
	n := map[string]int{}
	for _, e := range r.log(t) {
		n[string(e.Type)]++
	}
	return n
}

func (r *rebaseRig) onMain(t *testing.T, branch string) bool {
	t.Helper()
	ok, err := git.IsAncestor(r.repo, "main", branch)
	return err == nil && ok
}

// assertUnmoved checks the ticket branch still sits on its old tip: the
// marker tip is that tip plus the WIP commit the stop step made, and not on main.
func (r *rebaseRig) assertUnmoved(t *testing.T, dir, oldTip string) {
	t.Helper()
	if ok, err := git.IsAncestor(dir, oldTip, "HEAD"); err != nil || !ok {
		t.Errorf("%s no longer contains its old tip %s", dir, oldTip)
	}
	if ok, err := git.IsAncestor(dir, "main", "HEAD"); err != nil || ok {
		t.Errorf("%s moved onto the new main", dir)
	}
}

func TestWeb_EpicRebaseRefusesAndChangesNothing(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		epicMD string
		reason string
		// branch is whether the epic has a feature branch.
		branch bool
		// message is the refusal text; empty is not checked.
		message string
	}{
		"already rebasing": {"---\nstatus: open\nrebase_state: rebasing\n---\n", wire.ReasonEpicNotOpen, true,
			"a rebase of proj:epic-a is already running"},
		"already failed": {"---\nstatus: open\nrebase_state: failed\n---\n", wire.ReasonEpicNotOpen, true,
			"the last rebase of proj:epic-a failed"},
		"no feature": {"---\nstatus: open\n---\n", wire.ReasonBranchMissing, false, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var r *rebaseRig
			if c.branch {
				r = startRebaseRig(t, rebaseRigOpts{})
			} else {
				store := t.TempDir()
				servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
				servertest.SetProjectRepo(t, store, "proj", testutil.TempRepo(t))
				r = &rebaseRig{h: servertest.StartWithStore(t, store), epicFile: filepath.Join(store, "proj", "epic-a", "ticket.md")}
			}
			testutil.WriteFile(t, filepath.Dir(r.epicFile), "ticket.md", c.epicMD)
			res, err := r.rebase(t)
			if err != nil || !res.Refused || res.Reason != c.reason {
				t.Fatalf("res = %+v, err %v; want refusal %s", res, err, c.reason)
			}
			if c.message != "" && res.Message != c.message {
				t.Errorf("message = %q, want %q", res.Message, c.message)
			}
			if got := r.epicMD(t); got != c.epicMD {
				t.Errorf("a refusal changed the epic:\n%s", got)
			}
		})
	}
}

func TestWeb_EpicRebaseRefusesAnUnmergedBaseEpic(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicketWith(t, store, "proj", "epic-b", "01", "base", servertest.TicketOpts{})
	servertest.WriteTicketWith(t, store, "proj", "epic-a", "01", "first", servertest.TicketOpts{Base: "epic-b"})
	repo := testutil.TempRepo(t)
	runGitIn(t, repo, "branch", "epic-a")
	runGitIn(t, repo, "branch", "epic-b")
	servertest.SetProjectRepo(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store)
	res, err := server.RebaserOf(h.Server).OnMain(wire.QueueRequest{Address: "proj:epic-a"})
	if err != nil || !res.Refused || res.Reason != wire.ReasonEpicNotOpen || !strings.Contains(res.Message, "epic-b") {
		t.Fatalf("res = %+v, err %v; want a refusal naming the base epic", res, err)
	}
	if md, _ := os.ReadFile(filepath.Join(store, "proj", "epic-a", "ticket.md")); strings.Contains(string(md), "rebase_state") {
		t.Errorf("a refusal changed the epic:\n%s", md)
	}
}

func TestWeb_EpicRebaseClearsItsStateWhenAnEpicMergeHoldsTheTrunk(t *testing.T) {
	t.Parallel()
	r := startRebaseRig(t, rebaseRigOpts{})
	release, err := r.h.Server.Merger().HoldTrunkLock("proj", "main")
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	_, err = r.rebase(t)

	if err == nil || !strings.Contains(err.Error(), "merging") {
		t.Fatalf("err = %v, want a message saying the epic is merging", err)
	}
	if md := r.epicMD(t); strings.Contains(md, "rebase_state") || strings.Contains(md, "rebase_reason") {
		t.Errorf("the rebase left its state behind:\n%s", md)
	}
	if got := gitOut(t, r.feature, "rev-parse", "HEAD"); got != r.featureBefore {
		t.Errorf("feature moved to %s", got)
	}
}

func TestWeb_EpicRebaseMovesEveryBranchAndFlagsThePushWhenTheRemoteHasTheBranch(t *testing.T) {
	t.Parallel()
	for name, remote := range map[string]bool{"remote branch": true, "no remote": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := startRebaseRig(t, rebaseRigOpts{dirtyFeature: false, remote: remote})

			res, err := r.rebase(t)

			if err != nil || res.Refused {
				t.Fatalf("res = %+v, err %v", res, err)
			}
			md := r.epicMD(t)
			for _, gone := range []string{"rebase_state", "rebase_reason"} {
				if strings.Contains(md, gone) {
					t.Errorf("%s left in the epic:\n%s", gone, md)
				}
			}
			if strings.Contains(md, "rebase_push") {
				t.Errorf("rebase_push left in the epic:\n%s", md)
			}
			for _, b := range []string{"epic-a", r.branch1, r.branch2} {
				if !r.onMain(t, b) {
					t.Errorf("branch %s is not on the new main", b)
				}
			}
			if got := r.events(t); got["rebase-finished"] != 1 || got["rebase-failed"] != 0 || got["rebase-step"] != 7 {
				t.Errorf("events = %v, want one rebase-finished and seven rebase-step", got)
			}
		})
	}
}

func TestWeb_EpicRebaseRecreatesAMissingFeatureWorktree(t *testing.T) {
	t.Parallel()
	for name, remove := range map[string]func(*testing.T, *rebaseRig){
		"worktree removed": func(t *testing.T, r *rebaseRig) { runGitIn(t, r.repo, "worktree", "remove", r.feature) },
		"folder deleted": func(t *testing.T, r *rebaseRig) {
			if err := os.RemoveAll(r.feature); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := startRebaseRig(t, rebaseRigOpts{})
			remove(t, r)

			res, err := r.rebase(t)

			if err != nil || res.Refused {
				t.Fatalf("res = %+v, err %v", res, err)
			}
			if md := r.epicMD(t); strings.Contains(md, "rebase_state") {
				t.Errorf("the epic is still rebasing or failed:\n%s", md)
			}
			for _, b := range []string{"epic-a", r.branch1, r.branch2} {
				if !r.onMain(t, b) {
					t.Errorf("branch %s is not on the new main", b)
				}
			}
			if got := r.events(t); got["rebase-finished"] != 1 || got["rebase-failed"] != 0 {
				t.Errorf("events = %v, want one rebase-finished", got)
			}
			if _, err := os.Stat(r.feature); err != nil {
				t.Errorf("the feature worktree was not recreated: %v", err)
			}
		})
	}
}

func TestWeb_EpicRebaseLeavesAFinishedTicketBranchUntouchedAndWipsARunningOne(t *testing.T) {
	t.Parallel()
	r := startRebaseRig(t, rebaseRigOpts{firstDone: true})
	testutil.WriteFile(t, r.wt2, "edits2.txt", "uncommitted\n")

	res, err := r.rebase(t)

	if err != nil || res.Refused {
		t.Fatalf("res = %+v, err %v", res, err)
	}
	if got := gitOut(t, r.wt1, "rev-parse", "HEAD"); got != r.tip1 {
		t.Errorf("finished ticket tip moved from %s to %s", r.tip1, got)
	}
	if !strings.Contains(gitOut(t, r.wt2, "log", "--format=%s"), "WIP") {
		t.Errorf("running ticket has no WIP commit")
	}
}

func TestWeb_EpicRebaseLeavesACancelledTicketBranchAndWorktreeAsTheyWere(t *testing.T) {
	t.Parallel()
	r := startRebaseRig(t, rebaseRigOpts{firstCancelled: true})
	testutil.WriteFile(t, r.wt1, "unsaved.txt", "uncommitted\n")

	res, err := r.rebase(t)

	if err != nil || res.Refused {
		t.Fatalf("res = %+v, err %v", res, err)
	}
	if got := gitOut(t, r.wt1, "rev-parse", "HEAD"); got != r.tip1 {
		t.Errorf("cancelled ticket tip moved from %s to %s", r.tip1, got)
	}
	if got := gitOut(t, r.wt1, "status", "--porcelain", "unsaved.txt"); got != "?? unsaved.txt" {
		t.Errorf("status of the uncommitted file = %q, want it still untracked", got)
	}
	if !r.onMain(t, r.branch2) {
		t.Errorf("the running ticket is not on the new main")
	}
}

func TestWeb_EpicRebaseFeatureConflictRestoresEveryBranchAndFails(t *testing.T) {
	t.Parallel()
	r := startRebaseRig(t, rebaseRigOpts{dirtyFeature: true})

	res, err := r.rebase(t)

	if err != nil || res.Refused {
		t.Fatalf("res = %+v, err %v", res, err)
	}
	md := r.epicMD(t)
	if !strings.Contains(md, "rebase_state: failed") || !strings.Contains(md, "feature") || !strings.Contains(md, "edits.txt") {
		t.Errorf("epic has no failed state naming the step and the file:\n%s", md)
	}
	if r.hookCalls != 1 {
		t.Errorf("conflict agent called %d times, want once", r.hookCalls)
	}
	if got := gitOut(t, r.feature, "rev-parse", "HEAD"); got != r.featureBefore {
		t.Errorf("feature at %s, want %s", got, r.featureBefore)
	}
	r.assertUnmoved(t, r.wt1, r.tip1)
	r.assertUnmoved(t, r.wt2, r.tip2)
	if got := r.events(t); got["rebase-failed"] != 1 || got["rebase-finished"] != 0 {
		t.Errorf("events = %v, want one rebase-failed", got)
	}
	r.assertPanel(t, r.detail(t), "Rebase on main failed", "stopped")
	servertest.WriteTicket(t, filepath.Dir(r.pdir), "proj", "epic-a", "03", "third", "") // the queue needs an open ticket
	servertest.WaitUntil(t, "a summary with the failed rebase status", func() bool {
		_, _ = r.h.Client.Queue.Add(t.Context(), "proj:epic-a", "")
		snap, err := r.h.Client.Snapshot(t.Context())
		return err == nil && len(snap.Epics) == 1 && snap.Epics[0].RebaseStatus == "Rebase on main failed"
	})
}

func TestWeb_EpicRebaseFeatureConflictIsFixedByTheProductionAgent(t *testing.T) {
	t.Parallel()
	r := startRebaseRig(t, rebaseRigOpts{dirtyFeature: true, fakeAgent: true})

	res, err := r.rebase(t)

	if err != nil || res.Refused {
		t.Fatalf("res = %+v, err %v", res, err)
	}
	if md := r.epicMD(t); strings.Contains(md, "rebase_state") {
		t.Errorf("the epic is still rebasing or failed:\n%s", md)
	}
	if !r.onMain(t, "epic-a") {
		t.Error("the feature branch did not move onto main")
	}
	if got := r.events(t); got["rebase-conflict"] != 2 || got["rebase-finished"] != 1 {
		t.Errorf("events = %v, want rebase-conflict twice and one rebase-finished", got)
	}
	if got := r.conflictOutcomes(t); !slices.Equal(got, []string{"fixed"}) {
		t.Errorf("conflict outcomes = %v, want one fixed", got)
	}
}

func TestWeb_EpicRebaseFeatureConflictTheProductionAgentFailsRestoresEveryBranch(t *testing.T) {
	t.Parallel()
	r := startRebaseRig(t, rebaseRigOpts{dirtyFeature: true, fakeAgent: true, agentFails: true})

	if _, err := r.rebase(t); err != nil {
		t.Fatal(err)
	}

	if md := r.epicMD(t); !strings.Contains(md, "rebase_state: failed") {
		t.Errorf("epic has no failed state:\n%s", md)
	}
	if got := gitOut(t, r.feature, "rev-parse", "HEAD"); got != r.featureBefore {
		t.Errorf("feature at %s, want %s", got, r.featureBefore)
	}
	r.assertUnmoved(t, r.wt1, r.tip1)
	r.assertUnmoved(t, r.wt2, r.tip2)
}

func TestWeb_EpicRebaseProgressIsInTheEpicDetailWhileItRuns(t *testing.T) {
	t.Parallel()
	r := startRebaseRig(t, rebaseRigOpts{dirtyFeature: true})
	root := queue.RootRef{Project: "proj", Epic: "epic-a"}
	var during wire.EpicDetail
	var p rebase.Progress
	server.RebaserOf(r.h.Server).SetHooks(rebase.Hooks{ResolveFeature: func(string) error {
		during, _ = r.h.Client.Reads.EpicDetail(t.Context(), "proj:epic-a")
		p, _ = server.RebaserOf(r.h.Server).ProgressOf(root)
		return errors.New("cannot resolve")
	}})

	if _, err := r.rebase(t); err != nil {
		t.Fatal(err)
	}

	if p.Step != rebase.StepFeature || p.TicketsTotal != 2 || !strings.Contains(p.ConflictAgent, "edits.txt") {
		t.Errorf("progress during the feature step = %+v, want step feature, 2 tickets, edits.txt", p)
	}
	r.assertPanel(t, during, "Rebasing on main · step 2 of 4", "stopped")
	if after, ok := server.RebaserOf(r.h.Server).ProgressOf(root); ok {
		t.Errorf("progress after the rebase = %+v, want none", after)
	}
}

func TestWeb_EpicRebaseLockTimeoutFailsStepOneAndLeavesNoMarkerOrLock(t *testing.T) {
	t.Parallel()
	r := startRebaseRig(t, rebaseRigOpts{})
	lockDir, err := rlmerge.MergeLockDirIn(filepath.Join(r.h.Env("XDG_STATE_HOME"), "gx"), r.epicFile[:len(r.epicFile)-len("/ticket.md")])
	if err != nil {
		t.Fatal(err)
	}
	// This process owns the lock and is alive, so the rebase can only time out.
	if err := rlmerge.AcquireMergeLockAt(lockDir, "epic-a", "", ""); err != nil {
		t.Fatal(err)
	}
	server.RebaserOf(r.h.Server).SetHooks(rebase.Hooks{
		LockWait: rlmerge.RebaseLockWait{Cap: 2 * time.Millisecond, Poll: time.Millisecond, Sleep: func(time.Duration) {}},
	})

	res, err := r.rebase(t)

	if err != nil || res.Refused {
		t.Fatalf("res = %+v, err %v", res, err)
	}
	if md := r.epicMD(t); !strings.Contains(md, "rebase_state: failed") || !strings.Contains(md, "step stop") {
		t.Errorf("epic has no failed state naming the stop step:\n%s", md)
	}
	if m, err := rlmerge.ReadRebaseMarker(lockDir); err != nil || m != nil {
		t.Errorf("marker = %+v, err %v; want none", m, err)
	}
	if owner, err := rlmerge.ReadMergeLock(lockDir); err != nil || owner == nil || owner.PID != os.Getpid() {
		t.Errorf("lock owner = %+v, err %v; the other holder's lock must stay", owner, err)
	}
	if got := gitOut(t, r.feature, "rev-parse", "HEAD"); got != r.featureBefore {
		t.Errorf("feature at %s, want %s", got, r.featureBefore)
	}
}

const rebaseFailedText = "Rebase on main failed"

func TestWeb_EpicRebaseLockTimeoutNotifiesTheFailureOnce(t *testing.T) {
	t.Parallel()
	opt, count := chatRecorder(t)
	r := startRebaseRig(t, rebaseRigOpts{serverOpts: []func(*server.Config){opt}})
	lockDir, err := rlmerge.MergeLockDirIn(filepath.Join(r.h.Env("XDG_STATE_HOME"), "gx"), r.epicFile[:len(r.epicFile)-len("/ticket.md")])
	if err != nil {
		t.Fatal(err)
	}
	if err := rlmerge.AcquireMergeLockAt(lockDir, "epic-a", "", ""); err != nil {
		t.Fatal(err)
	}
	server.RebaserOf(r.h.Server).SetHooks(rebase.Hooks{
		LockWait: rlmerge.RebaseLockWait{Cap: 2 * time.Millisecond, Poll: time.Millisecond, Sleep: func(time.Duration) {}},
	})

	if _, err := r.rebase(t); err != nil {
		t.Fatal(err)
	}

	if got := waitForChat(count, rebaseFailedText); got != 1 {
		t.Errorf("%q sent %d times, want once", rebaseFailedText, got)
	}
}

func TestWeb_EpicRebaseShowsWaitingForMergeWhileTheLockIsHeld(t *testing.T) {
	t.Parallel()
	r := startRebaseRig(t, rebaseRigOpts{dirtyFeature: true})
	lockDir, err := rlmerge.MergeLockDirIn(filepath.Join(r.h.Env("XDG_STATE_HOME"), "gx"), r.epicFile[:len(r.epicFile)-len("/ticket.md")])
	if err != nil {
		t.Fatal(err)
	}
	if err := rlmerge.AcquireMergeLockAt(lockDir, "epic-a", "", ""); err != nil {
		t.Fatal(err)
	}
	root := queue.RootRef{Project: "proj", Epic: "epic-a"}
	var whileHeld, afterTaken bool
	server.RebaserOf(r.h.Server).SetHooks(rebase.Hooks{
		LockWait: rlmerge.RebaseLockWait{Cap: time.Minute, Poll: time.Millisecond, Sleep: func(time.Duration) {
			p, _ := server.RebaserOf(r.h.Server).ProgressOf(root)
			whileHeld = p.WaitingForMerge && p.TicketsTotal > 0 && len(p.Branches) == p.TicketsTotal
			_ = rlmerge.ReleaseMergeLock(lockDir)
		}},
		ResolveFeature: func(string) error {
			p, _ := server.RebaserOf(r.h.Server).ProgressOf(root)
			afterTaken = p.WaitingForMerge
			return errors.New("cannot resolve")
		},
	})

	if _, err := r.rebase(t); err != nil {
		t.Fatal(err)
	}

	if !whileHeld || afterTaken {
		t.Errorf("waiting with its branches while held = %v, waiting after taken = %v; want true, false", whileHeld, afterTaken)
	}
}

func TestWeb_EpicRebaseLeavesASettlingRunAlone(t *testing.T) {
	t.Parallel()
	r := startRebaseRig(t, rebaseRigOpts{})
	reg := r.h.Server.Registry()
	reg.PutRunIn("proj:epic-a/01", "proj:epic-a", r.wt1, "pty", false)
	reg.PutRunIn("proj:epic-a/02", "proj:epic-a", r.wt2, "pty", false)
	reg.MarkSettling("proj:epic-a/01")
	var stopped []string
	server.RebaserOf(r.h.Server).SetHooks(rebase.Hooks{StopRun: func(t runs.TrackedRun) error {
		stopped = append(stopped, t.Address)
		return nil
	}})

	if _, err := r.rebase(t); err != nil {
		t.Fatal(err)
	}

	if len(stopped) != 1 || stopped[0] != "proj:epic-a/02" {
		t.Errorf("stopped runs = %v, want only the one that is not settling", stopped)
	}
	if !slices.ContainsFunc(r.log(t), func(e runlog.Event) bool { return e.Reason == "agents stopped: 1" }) {
		t.Error("the log does not count the stopped agent")
	}
}

func TestWeb_EpicRebaseTicketFailureStillFinishesAsSuccess(t *testing.T) {
	t.Parallel()
	r := startRebaseRig(t, rebaseRigOpts{ticketConflict: true})

	res, err := r.rebase(t)

	if err != nil || res.Refused {
		t.Fatalf("res = %+v, err %v", res, err)
	}
	if md := r.epicMD(t); strings.Contains(md, "rebase_state") {
		t.Errorf("the epic is still rebasing or failed:\n%s", md)
	}
	r.assertUnmoved(t, r.wt2, r.tip2)
	for _, row := range r.detail(t).Rows {
		if old := strings.HasSuffix(row.Address, "/02"); old != (row.RebaseLabel == "running · old base") {
			t.Errorf("row %s label = %q", row.Address, row.RebaseLabel)
		}
	}
	if !r.onMain(t, r.branch1) || !r.onMain(t, "epic-a") {
		t.Error("the feature branch and the other ticket should have moved")
	}
	if got := r.events(t); got["rebase-finished"] != 1 || got["rebase-failed"] != 0 {
		t.Errorf("events = %v, want one rebase-finished", got)
	}
	for _, e := range r.log(t) {
		if e.Type == "rebase-ticket-old-base" && strings.Contains(e.Reason, "cannot resolve") {
			return
		}
	}
	t.Error("no rebase-ticket-old-base event carries the rebase error")
}

func TestWeb_EpicDetailNamesOldBaseTicketsUntilRebaseOrFinish(t *testing.T) {
	t.Parallel()
	r := startRebaseRig(t, rebaseRigOpts{ticketConflict: true})
	if _, err := r.rebase(t); err != nil {
		t.Fatal(err)
	}
	// The third step of the panel names the tickets left on the old base.
	oldBase := func() string {
		p := r.detail(t).RebasePanel
		if p == nil {
			t.Fatal("the epic detail has no rebase panel")
		}
		return p.Steps[2].SubLine
	}
	if got := oldBase(); got != "02 second is still on the old base" {
		t.Fatalf("old-base line after the ticket failure = %q, want ticket 02", got)
	}

	a := tickets.Address{Project: "proj", Epic: "epic-a", ID: "02"}
	rebasenote.RemoveAll(r.pdir, a) // what finishing the ticket does
	if got := oldBase(); got != "" {
		t.Errorf("old-base line after finish = %q, want none", got)
	}

	if err := rebasenote.WriteOldBase(r.pdir, a); err != nil {
		t.Fatal(err)
	}
	if err := rebasenote.Write(r.pdir, a, r.wt2, "b", r.tip2, r.tip2); err != nil { // what a later rebase does
		t.Fatal(err)
	}
	if got := oldBase(); got != "" {
		t.Errorf("old-base line after a rebase = %q, want none", got)
	}
}

// failedRebase runs a rebase whose feature step conflicts, so the epic ends failed.
func failedRebase(t *testing.T) *rebaseRig {
	t.Helper()
	r := startRebaseRig(t, rebaseRigOpts{dirtyFeature: true})
	if _, err := r.rebase(t); err != nil || !strings.Contains(r.epicMD(t), "rebase_state: failed") {
		t.Fatalf("setup: err %v, epic:\n%s", err, r.epicMD(t))
	}
	return r
}

func (r *rebaseRig) req() wire.QueueRequest { return wire.QueueRequest{Address: "proj:epic-a"} }

func TestEpicRebaseExits_RefusedUnlessTheRebaseFailed(t *testing.T) {
	t.Parallel()
	exits := map[string]func(*rebase.Rebaser, wire.QueueRequest) (wire.QueueResult, error){
		"try again": (*rebase.Rebaser).TryAgain, "resume without rebasing": (*rebase.Rebaser).ResumeWithout,
	}
	for exit, do := range exits {
		for state, md := range map[string]string{
			"rebasing": "---\nstatus: open\nrebase_state: rebasing\nrebase_reason: Rebasing on main\n---\n",
			"plain":    "---\nstatus: open\n---\n",
		} {
			t.Run(exit+"/"+state, func(t *testing.T) {
				t.Parallel()
				r := startRebaseRig(t, rebaseRigOpts{})
				testutil.WriteFile(t, filepath.Dir(r.epicFile), "ticket.md", md)

				res, err := do(server.RebaserOf(r.h.Server), r.req())

				if err != nil || !res.Refused || res.Reason != wire.ReasonEpicNotOpen {
					t.Fatalf("res = %+v, err %v; want refusal %s", res, err, wire.ReasonEpicNotOpen)
				}
				if got := r.epicMD(t); got != md {
					t.Errorf("a refusal changed the epic:\n%s", got)
				}
				if got := r.events(t); len(got) != 0 {
					t.Errorf("a refusal logged %v", got)
				}
			})
		}
	}
}

func TestEpicRebaseExits_ResumeWithoutRebasingClearsThePauseAndRecordsTheAbandon(t *testing.T) {
	t.Parallel()
	r := failedRebase(t)

	res, err := server.RebaserOf(r.h.Server).ResumeWithout(r.req())

	if err != nil || res.Refused {
		t.Fatalf("res = %+v, err %v", res, err)
	}
	if md := r.epicMD(t); strings.Contains(md, "rebase_state") || strings.Contains(md, "rebase_reason") {
		t.Errorf("the pause is still in the epic:\n%s", md)
	}
	if got := r.events(t)["rebase-abandoned"]; got != 1 {
		t.Errorf("rebase-abandoned events = %d, want 1", got)
	}
	r.assertLastStep(t, "Not rebased: the epic kept the old code")
	root := queue.RootRef{Project: "proj", Epic: "epic-a"}
	if p, ok := server.RebaserOf(r.h.Server).ProgressOf(root); !ok || !p.Abandoned || p.Step != "" {
		t.Errorf("progress = %+v, %v; want only the abandon", p, ok)
	}
	if got := gitOut(t, r.feature, "rev-parse", "HEAD"); got != r.featureBefore {
		t.Errorf("feature at %s, want %s", got, r.featureBefore)
	}
	r.assertUnmoved(t, r.wt1, r.tip1)
	r.assertUnmoved(t, r.wt2, r.tip2)
	if res, err := server.RebaserOf(r.h.Server).ResumeWithout(r.req()); err != nil || !res.Refused {
		t.Errorf("second resume = %+v, err %v; want a refusal", res, err)
	}
}

func TestEpicRebaseExits_TryAgainRunsTheWholeRebaseAndKeepsOneWipCommit(t *testing.T) {
	t.Parallel()
	r := startRebaseRig(t, rebaseRigOpts{dirtyFeature: true})
	testutil.WriteFile(t, r.wt1, "wip.txt", "edits\n")
	if err := history.MakeWipCommit(r.wt1); err != nil {
		t.Fatal(err)
	}
	if _, err := r.rebase(t); err != nil || !strings.Contains(r.epicMD(t), "rebase_state: failed") {
		t.Fatalf("setup: err %v, epic:\n%s", err, r.epicMD(t))
	}
	runGitIn(t, r.feature, "checkout", "HEAD", "--", "edits.txt") // the Person dropped the conflicting edit

	res, err := server.RebaserOf(r.h.Server).TryAgain(r.req())
	if !r.h.Server.WaitSettled(30 * time.Second) {
		t.Fatal("the rebase did not settle")
	}

	if err != nil || res.Refused {
		t.Fatalf("res = %+v, err %v", res, err)
	}
	if md := r.epicMD(t); strings.Contains(md, "rebase_state") {
		t.Errorf("the epic is still rebasing or failed:\n%s", md)
	}
	for _, b := range []string{"epic-a", r.branch1, r.branch2} {
		if !r.onMain(t, b) {
			t.Errorf("branch %s is not on the new main", b)
		}
	}
	if got := r.events(t); got["rebase-started"] != 2 || got["rebase-finished"] != 1 || got["rebase-failed"] != 1 {
		t.Errorf("events = %v, want a second rebase-started and one rebase-finished", got)
	}
	wips := strings.Fields(gitOut(t, r.wt1, "log", "--format=%H", "--grep=Ralph-Loop-Wip", "main.."+r.branch1))
	if len(wips) != 1 {
		t.Errorf("WIP commits on the ticket branch = %d, want 1", len(wips))
	}
}

const pushRefusedText = "Rebase on main: push refused"

func (r *rebaseRig) remoteTip(t *testing.T) string {
	t.Helper()
	return gitOut(t, r.bare, "rev-parse", "refs/heads/epic-a")
}

func TestWeb_EpicRebasePushesTheRebasedBranchWithALeaseOnTheLiveRemoteTip(t *testing.T) {
	t.Parallel()
	r := startRebaseRig(t, rebaseRigOpts{remote: true})
	// A stale remote-tracking ref must not be what the lease expects.
	runGitIn(t, r.repo, "update-ref", "refs/remotes/origin/epic-a", r.tip1)

	if _, err := r.rebase(t); err != nil {
		t.Fatal(err)
	}

	if got, want := r.remoteTip(t), gitOut(t, r.feature, "rev-parse", "HEAD"); got != want {
		t.Errorf("remote tip = %s, want the rebased tip %s", got, want)
	}
	if md := r.epicMD(t); strings.Contains(md, "rebase_push") {
		t.Errorf("rebase_push left in the epic:\n%s", md)
	}
}

func TestWeb_EpicRebaseRefusesThePushWhenTheRemoteMovedOnAndKeepsRunning(t *testing.T) {
	t.Parallel()
	opt, count := chatRecorder(t)
	r := startRebaseRig(t, rebaseRigOpts{remote: true, serverOpts: []func(*server.Config){opt}})
	clone := filepath.Join(t.TempDir(), "other")
	runGitIn(t, filepath.Dir(clone), "clone", "-q", "-b", "epic-a", r.bare, clone)
	runGitIn(t, clone, "-c", "user.name=o", "-c", "user.email=o@x", "commit", "-q", "--allow-empty", "-m", "someone else")
	runGitIn(t, clone, "push", "-q", "origin", "epic-a")
	theirs := r.remoteTip(t)

	if _, err := r.rebase(t); err != nil {
		t.Fatal(err)
	}

	if got := r.remoteTip(t); got != theirs {
		t.Errorf("remote tip = %s, want %s untouched", got, theirs)
	}
	md := r.epicMD(t)
	if !strings.Contains(md, "rebase_push: refused") || strings.Contains(md, "rebase_state") {
		t.Errorf("epic after a refused push (want refused, not paused):\n%s", md)
	}
	if got := r.events(t); got["rebase-push-refused"] != 1 {
		t.Errorf("events = %v, want one rebase-push-refused", got)
	}
	r.assertLastStep(t, "Not pushed: someone pushed to the branch")
	if got := waitForChat(count, pushRefusedText); got != 1 {
		t.Errorf("%q sent %d times, want once", pushRefusedText, got)
	}
}

func TestWeb_EpicRebaseRefusesThePushWhenTheRemoteRejectsIt(t *testing.T) {
	t.Parallel()
	opt, count := chatRecorder(t)
	r := startRebaseRig(t, rebaseRigOpts{remote: true, serverOpts: []func(*server.Config){opt}})
	hook := filepath.Join(r.bare, "hooks", "pre-receive")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	before := r.remoteTip(t)

	if _, err := r.rebase(t); err != nil {
		t.Fatal(err)
	}

	if got := r.remoteTip(t); got != before {
		t.Errorf("remote tip moved to %s", got)
	}
	if md := r.epicMD(t); !strings.Contains(md, "rebase_push: refused") || strings.Contains(md, "rebase_state") {
		t.Errorf("epic after a rejected push:\n%s", md)
	}
	if got := r.events(t); got["rebase-push-refused"] != 1 {
		t.Errorf("events = %v, want one rebase-push-refused", got)
	}
	if got := waitForChat(count, pushRefusedText); got != 1 {
		t.Errorf("%q sent %d times, want once", pushRefusedText, got)
	}
}

// refusedPushRig is a rebase refused its push by n foreign commits; it returns the rig and that clone.
func refusedPushRig(t *testing.T, n int) (*rebaseRig, string) {
	t.Helper()
	r := startRebaseRig(t, rebaseRigOpts{remote: true})
	clone := filepath.Join(t.TempDir(), "other")
	runGitIn(t, filepath.Dir(clone), "clone", "-q", "-b", "epic-a", r.bare, clone)
	for i := range n {
		runGitIn(t, clone, "-c", "user.name=o", "-c", "user.email=o@x", "commit", "-q", "--allow-empty", "-m", fmt.Sprintf("theirs %d", i))
	}
	runGitIn(t, clone, "push", "-q", "origin", "epic-a")
	if _, err := r.rebase(t); err != nil {
		t.Fatal(err)
	}
	if md := r.epicMD(t); !strings.Contains(md, "rebase_push: refused") {
		t.Fatalf("the rig did not refuse the push:\n%s", md)
	}
	return r, clone
}

func TestRebasePushPreview_ListsTheRemoteCommitsNotOnTheLocalBranchOldestFirst(t *testing.T) {
	t.Parallel()
	r, _ := refusedPushRig(t, 2)

	res, err := server.RebaserOf(r.h.Server).PushPreview(r.req())

	if err != nil || res.Refused {
		t.Fatalf("res = %+v, err %v", res, err)
	}
	if len(res.RemoteCommits) != 2 || !strings.HasSuffix(res.RemoteCommits[0], "theirs 0 (o)") || !strings.HasSuffix(res.RemoteCommits[1], "theirs 1 (o)") {
		t.Errorf("remote commits = %q, want the two foreign commits", res.RemoteCommits)
	}
}

func TestRebasePushAgain_OverwritesTheLiveRemoteTipAndClearsTheFlag(t *testing.T) {
	t.Parallel()
	r, _ := refusedPushRig(t, 1)

	res, err := server.RebaserOf(r.h.Server).PushAgain(r.req())

	if err != nil || res.Refused {
		t.Fatalf("res = %+v, err %v", res, err)
	}
	if got, want := r.remoteTip(t), gitOut(t, r.feature, "rev-parse", "HEAD"); got != want {
		t.Errorf("remote tip = %s, want the local tip %s", got, want)
	}
	if md := r.epicMD(t); strings.Contains(md, "rebase_push") {
		t.Errorf("rebase_push left in the epic:\n%s", md)
	}
	again := 0
	for _, e := range r.log(t) {
		if e.Type == "rebase-step" && e.Reason == "pushed again" {
			again++
		}
	}
	if again != 1 {
		t.Errorf("%d rebase-step events with reason %q, want 1", again, "pushed again")
	}
	r.assertLastStep(t, "Pushed")
}

func TestRebasePushAgain_RefusedWhenSomeonePushesBetweenTheLiveReadAndThePush(t *testing.T) {
	t.Parallel()
	r, clone := refusedPushRig(t, 1)
	// The pre-push hook runs after the live read: it moves origin under the lease.
	hook := "#!/bin/sh\ncd " + clone + " && git -c user.name=o -c user.email=o@x commit -q --allow-empty -m racer && git push -q origin epic-a\n"
	if err := os.WriteFile(filepath.Join(r.repo, ".git", "hooks", "pre-push"), []byte(hook), 0o755); err != nil {
		t.Fatal(err)
	}

	res, err := server.RebaserOf(r.h.Server).PushAgain(r.req())

	if err != nil || !res.Refused {
		t.Fatalf("res = %+v, err %v; want a refusal", res, err)
	}
	if got, want := r.remoteTip(t), gitOut(t, clone, "rev-parse", "HEAD"); got != want {
		t.Errorf("remote tip = %s, want the racer's %s untouched", got, want)
	}
	if md := r.epicMD(t); !strings.Contains(md, "rebase_push: refused") {
		t.Errorf("rebase_push not kept refused:\n%s", md)
	}
	if got := r.events(t); got["rebase-push-refused"] != 2 {
		t.Errorf("events = %v, want a second rebase-push-refused", got)
	}
}

func TestRebasePushAgain_RefusedUnlessThePushWasRefused(t *testing.T) {
	t.Parallel()
	r := startRebaseRig(t, rebaseRigOpts{remote: true})
	before := r.remoteTip(t)

	res, err := server.RebaserOf(r.h.Server).PushAgain(r.req())

	if err != nil || !res.Refused {
		t.Fatalf("res = %+v, err %v; want a refusal", res, err)
	}
	if got := r.remoteTip(t); got != before {
		t.Errorf("origin moved to %s", got)
	}
	if got := r.events(t); len(got) != 0 {
		t.Errorf("a refusal logged %v", got)
	}
}
