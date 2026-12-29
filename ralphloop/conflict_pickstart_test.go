package ralphloop

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/internal/fakes"
	"github.com/elentok/gx/ralphloop/internal/fixture"
	"github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// siblingPickFixture is a merge of ticket 03 where a pick is in progress and,
// when siblingClaimed, ticket 01's conflict child is claimed. aborts counts
// AbortCherryPick calls.
func siblingPickFixture(t *testing.T, siblingClaimed bool) (d deps.Deps, p iterationParams, aborts *int) {
	t.Helper()
	d, _, _ = fakes.FakeDeps()
	d.MergeLockStateDir = t.TempDir()
	p = conflictParams(t, t.TempDir())
	issuesDir := filepath.Join(p.ScratchDir, "main", "issues")
	if err := os.MkdirAll(issuesDir, 0755); err != nil {
		t.Fatal(err)
	}
	status := "done"
	if siblingClaimed {
		status = "claimed"
	}
	for name, body := range map[string]string{
		"01-a.md":                    "---\nid: \"01\"\nstatus: claimed\ntype: implement\n---\n# A\n",
		"03-c.md":                    "---\nid: \"03\"\nstatus: claimed\ntype: implement\n---\n# C\n",
		"01a-conflict-resolution.md": "---\nid: \"01a\"\nstatus: " + status + "\ntype: conflict-resolution\nparent: \"01\"\n---\n# R\n",
	} {
		if err := os.WriteFile(filepath.Join(issuesDir, name), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	aborts = new(int)
	d.CherryPickInProgress = func(string) (bool, error) { return true, nil }
	d.AbortCherryPick = func(string) error { *aborts++; return nil }
	return d, p, aborts
}

func TestCherryPick_SiblingResolverKeepsItsPick(t *testing.T) {
	t.Parallel()
	d, p, aborts := siblingPickFixture(t, true)

	_, _, err := cherryPickWithConflictResolution(d, p, "base", "branch", "", "")

	if !errors.Is(err, errMergeDeferred) || err == nil || !strings.Contains(err.Error(), "01") {
		t.Errorf("err = %v, want a deferral naming ticket 01", err)
	}
	if *aborts != 0 {
		t.Errorf("AbortCherryPick called %d times, want 0", *aborts)
	}
}

func TestCherryPick_StalePickWithoutSiblingChildIsAborted(t *testing.T) {
	t.Parallel()
	d, p, aborts := siblingPickFixture(t, false)
	d.CherryPickInProgress = func(string) (bool, error) { return *aborts == 0, nil }

	_, _, _ = cherryPickWithConflictResolution(d, p, "base", "branch", "", "")

	if *aborts != 1 {
		t.Errorf("AbortCherryPick called %d times, want 1", *aborts)
	}
}

// dirtyPick merges ticket 03 with dirty uncommitted in the feature worktree and
// reports how many picks git was asked for.
func dirtyPick(t *testing.T, dirty git.Change) (p iterationParams, picks int, err error) {
	t.Helper()
	d, p, _ := siblingPickFixture(t, false)
	d.CherryPickInProgress = func(string) (bool, error) { return false, nil }
	d.UncommittedChanges = func(string) ([]git.Change, error) { return []git.Change{dirty}, nil }
	d.CherryPickRange = func(_, _, _ string) error { picks++; return nil }
	fakes.OnRunnerStart(d, func(o agentrunner.StartOptions) error {
		t.Errorf("started agent %s, want none", o.Label)
		return nil
	})
	_, _, err = cherryPickWithConflictResolution(d, p, "base", "branch", "", "")
	return p, picks, err
}

func TestCherryPick_DirtyFeatureWorktreeDefers(t *testing.T) {
	t.Parallel()
	p, picks, err := dirtyPick(t, git.Change{Kind: git.ChangeModified, Path: "notes.md"})

	if !errors.Is(err, errMergeDeferred) || !strings.Contains(err.Error(), "notes.md") {
		t.Errorf("err = %v, want a deferral naming notes.md", err)
	}
	if picks != 0 {
		t.Errorf("CherryPickRange called %d times, want 0", picks)
	}
	if evs := runEventsOf(t, p.ScratchDir, p.FeatureBranch, string(events.ConflictHit)); len(evs) != 0 {
		t.Errorf("conflict-hit events = %v, want none", evs)
	}
}

func TestCherryPick_UntrackedOnlyDoesNotDefer(t *testing.T) {
	t.Parallel()
	_, picks, err := dirtyPick(t, git.Change{Kind: git.ChangeUntracked, Path: "scratch.log"})

	if err != nil || picks != 1 {
		t.Errorf("err = %v, picks = %d; want one pick and no deferral", err, picks)
	}
}

// The holder comes from the passed snapshot: there is no store to read.
func TestAbortStalePick_FindsHolderInTheSnapshot(t *testing.T) {
	t.Parallel()
	d, _, _ := fakes.FakeDeps()
	d.MergeLockStateDir = t.TempDir()
	parent := "01"

	err := abortStalePick(d, conflictParams(t, t.TempDir()), []tickets.Ticket{
		{Type: string(schema.TypeConflictResolution), Status: string(schema.StatusClaimed), Parent: &parent},
	})

	if de, ok := errors.AsType[*mergeDeferredError](err); !ok || de.holder != parent {
		t.Errorf("abortStalePick = %v, want a deferral held by ticket %s", err, parent)
	}
}

// TestSettleClaimedConflictChild covers a merge that finds the parent's
// conflict child still claimed: the child is settled before any new pick, and a
// resolved pick is accepted only when the whole range since the recorded
// pre-pick HEAD is this ticket's.
func TestSettleClaimedConflictChild(t *testing.T) {
	t.Parallel()
	type setup struct {
		recorded, lockHead  string // conflict-hit SHA, merge lock owner HEAD
		marker              string // merge marker's pre-pick HEAD
		live, conflicted    bool
		childStatus         schema.Status
		wantOldChild        schema.Status // the replaced child's status after a new pick
		trailers            map[string]string
		dirty, unrelated    bool
		wantStart           string // "" for a paused child
		wantNewPick         bool
		wantStaleAgentEnded bool
	}
	cases := map[string]setup{
		"record beats lock owner":     {recorded: "pre", lockHead: "deadbeef", live: true, wantStart: "pre"},
		"lock owner head":             {lockHead: "lockhead", live: true, wantStart: "lockhead"},
		"marker fallback":             {marker: "markerhead", live: true, wantStart: "markerhead"},
		"gone resolver accepted":      {recorded: "pre", trailers: map[string]string{"gx:main/03": "a", "main/03": "b", "gx:old/03": "c"}, wantStart: "pre"},
		"nothing recorded":            {live: true},
		"HEAD unmoved":                {recorded: "deadbeef"},
		"not a descendant":            {recorded: "pre", unrelated: true},
		"foreign trailer":             {recorded: "pre", trailers: map[string]string{"other/03": "a"}},
		"dirty tree":                  {recorded: "pre", live: true, dirty: true},
		"gone resolver mid-pick":      {conflicted: true, wantNewPick: true, wantOldChild: schema.StatusCancelled},
		"earlier child's agent stays": {childStatus: schema.StatusPaused, live: true, wantNewPick: true, wantStaleAgentEnded: true, wantOldChild: schema.StatusPaused},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d, _, _ := fakes.FakeDeps()
			d.MergeLockStateDir = t.TempDir()
			p := conflictParams(t, t.TempDir())
			issuesDir := filepath.Join(p.ScratchDir, "main", "issues")
			if err := os.MkdirAll(issuesDir, 0755); err != nil {
				t.Fatal(err)
			}
			status := tc.childStatus
			if status == "" {
				status = schema.StatusClaimed
			}
			childPath := filepath.Join(issuesDir, "03a-conflict-resolution.md")
			for path, body := range map[string]string{
				filepath.Join(p.ScratchDir, "main", "ticket.md"): "---\nbranch_name: old\n---\n# M\n",
				filepath.Join(issuesDir, "03-c.md"):              "---\nid: \"03\"\nstatus: claimed\ntype: implement\n---\n# C\n",
				childPath:                                        "---\nid: \"03a\"\nstatus: " + string(status) + "\ntype: conflict-resolution\nparent: \"03\"\n---\n# R\n",
			} {
				if err := os.WriteFile(path, []byte(body), 0644); err != nil {
					t.Fatal(err)
				}
			}
			if tc.recorded != "" {
				p.logTicketEventSHA(string(events.ConflictHit), "", "", "", "", tc.recorded)
			}
			lockDir, err := mergeLockDirFor(d, p.ScratchDir, p.FeatureBranch)
			if err != nil {
				t.Fatal(err)
			}
			if err := merge.AcquireMergeLockAt(lockDir, p.FeatureBranch, "03", tc.lockHead); err != nil {
				t.Fatal(err)
			}
			if tc.marker != "" {
				if err := merge.WriteMergeMarker(lockDir, merge.MergeMarker{Epic: "main", Ticket: "03", PrePickHead: tc.marker}); err != nil {
					t.Fatal(err)
				}
			}

			inProgress, picked, gotStart := tc.conflicted, false, ""
			d.CherryPickInProgress = func(string) (bool, error) { return inProgress, nil }
			d.AbortCherryPick = func(string) error { inProgress = false; return nil }
			d.CherryPickRange = func(_, _, _ string) error {
				picked, inProgress = true, true
				return errors.New("conflict")
			}
			d.StampTrailerRange = func(_, start string, _ ...history.Trailer) error { gotStart = start; return nil }
			d.IsAncestor = func(string, string, string) (bool, error) { return !tc.unrelated, nil }
			d.TrailerMap = func(string, string, string) (map[string]string, error) { return tc.trailers, nil }
			if tc.dirty {
				d.UncommittedChanges = func(string) ([]git.Change, error) { return []git.Change{{}}, nil }
			}
			if tc.live {
				fakes.HostLiveAgent(t, d, "conflict-03a")
			}
			var started []string
			fakes.OnRunnerStart(d, func(o agentrunner.StartOptions) error { started = append(started, o.Label); return nil })
			fakes.OnRunnerPrompt(d, func(agentrunner.Session, string) error { inProgress = false; return nil })

			_, _, err = cherryPickWithConflictResolution(d, p, "base", "branch", "", "")

			child := fixture.MustParse(t, childPath)
			if len(child.SessionIDs) > 0 && child.SessionIDs[0] == "" {
				t.Error("child recorded an empty session id")
			}
			if _, live, _ := fakes.FakeRunner(d).Find("conflict-03a"); live && tc.wantStaleAgentEnded {
				t.Error("the earlier child's agent is still live")
			}
			if tc.wantNewPick {
				if err != nil || !picked || !slices.Equal(started, []string{"conflict-03b"}) {
					t.Fatalf("err = %v, picked = %v, started %v; want a new pick resolved by conflict-03b", err, picked, started)
				}
				if want := tc.wantOldChild; child.Status != want {
					t.Errorf("old child status = %q, want %q", child.Status, want)
				}
				if tc.wantOldChild == schema.StatusCancelled {
					if body, err := os.ReadFile(childPath); err != nil || !strings.Contains(string(body), "## Resolution") || !strings.Contains(string(body), "gx replaced") {
						t.Errorf("replaced child body = %q, err = %v; want a Resolution saying gx replaced it", body, err)
					}
				}
				return
			}
			if children, _ := filepath.Glob(filepath.Join(issuesDir, "*-conflict-resolution.md")); picked || len(children) != 1 {
				t.Errorf("picked = %v, children %v; want no new pick and no second child", picked, children)
			}
			if gotStart != tc.wantStart {
				t.Errorf("StampTrailerRange start = %q, want %q", gotStart, tc.wantStart)
			}
			if tc.wantStart == "" {
				if !errors.Is(err, errConflictPickKept) || !errors.Is(err, errConflictResolutionUnresolved) {
					t.Errorf("err = %v, want an unresolved child with the commits kept", err)
				}
				fakes.AssertPaused(t, child, schema.PauseClassRepair, "")
			} else if err != nil || child.Status != schema.StatusDone {
				t.Errorf("err = %v, child status = %q; want done", err, child.Status)
			}
		})
	}
}
