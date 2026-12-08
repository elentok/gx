package ralphloop

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/ralphloop/internal/fakes"
	"github.com/elentok/gx/ralphloop/internal/fixture"
	"github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/tickets/schema"
)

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
		"gone resolver mid-pick":      {conflicted: true, wantNewPick: true},
		"earlier child's agent stays": {childStatus: schema.StatusPaused, live: true, wantNewPick: true, wantStaleAgentEnded: true},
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
				if child.Status != schema.StatusPaused {
					t.Errorf("old child status = %q, want paused", child.Status)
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
