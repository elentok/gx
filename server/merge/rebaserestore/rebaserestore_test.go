package rebaserestore

import (
	"log/slog"
	"path/filepath"
	"slices"
	"testing"

	"github.com/elentok/gx/git"
	rlmerge "github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/testutil"
)

func TestBranches_ReportsAndLogsEachBranchItCannotPutBack(t *testing.T) {
	repo, pdir, wtDir := testutil.TempRepo(t), t.TempDir(), t.TempDir()
	tip, err := git.RevParse(repo, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	testutil.Mkdir(t, filepath.Dir(runlog.RunLogPath(pdir, "epic-a")))
	const missing = "1111111111111111111111111111111111111111"
	_, good, _ := worktree.IterationIdentity("epic-a", "01", wtDir)
	_, bad, _ := worktree.IterationIdentity("epic-a", "02", wtDir)

	got := Branches(slog.New(slog.DiscardHandler), pdir, wtDir, "epic-a", repo, rlmerge.RebaseMarker{
		TicketTips:      map[string]string{"01": tip, "02": missing},
		FeatureTipAfter: missing,
	})

	want := []string{bad + " should be at " + missing, "epic-a should be at " + missing}
	if !slices.Equal(got, want) {
		t.Errorf("lost = %q, want %q", got, want)
	}
	if restored, err := git.RevParse(repo, "refs/heads/"+good); err != nil || restored != tip {
		t.Errorf("%s = %q (%v), want %q", good, restored, err, tip)
	}
	events, _, err := runlog.ReadEvents(pdir, "epic-a")
	if err != nil {
		t.Fatal(err)
	}
	var reasons []string
	for _, e := range events {
		reasons = append(reasons, e.Reason)
	}
	wantReasons := []string{"not restored: " + want[0], "not restored: " + want[1]}
	if !slices.Equal(reasons, wantReasons) {
		t.Errorf("logged = %q, want %q", reasons, wantReasons)
	}
}

func TestSummary(t *testing.T) {
	for name, tc := range map[string]struct {
		lost []string
		want string
	}{
		"all restored": {nil, "branches restored"},
		"some lost":    {[]string{"a should be at 1", "b should be at 2"}, "not restored: a should be at 1, b should be at 2"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := Summary(tc.lost); got != tc.want {
				t.Errorf("Summary = %q, want %q", got, tc.want)
			}
		})
	}
}
