package dailyrun_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/schedules/dailyrun"
	"github.com/elentok/gx/testutil"
)

var runAt = time.Date(2026, 12, 14, 3, 0, 0, 0, time.UTC)

// rig is a fixture repo with an uncommitted edit, a fake full check and a state dir.
type rig struct {
	repo, state string
	tip         string
	out         bytes.Buffer
	setup       []string
	checkDir    string
	sawEdit     bool
	exit        int
	check       func(ctx context.Context, dir string) (int, error)
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{repo: testutil.TempRepo(t), state: t.TempDir()}
	tip, err := git.RevParse(r.repo, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	r.tip = tip
	testutil.WriteFile(t, r.repo, "edit.txt", "uncommitted")
	return r
}

func (r *rig) run(t *testing.T, slug string) (int, error) {
	t.Helper()
	return r.runCtx(t, context.Background(), slug)
}

func (r *rig) runCtx(t *testing.T, ctx context.Context, slug string) (int, error) {
	t.Helper()
	check := r.check
	if check == nil {
		check = func(_ context.Context, dir string) (int, error) {
			r.checkDir = dir
			_, err := os.Stat(filepath.Join(dir, "edit.txt"))
			r.sawEdit = err == nil
			return r.exit, nil
		}
	}
	r.out.Reset()
	return dailyrun.Run(ctx, dailyrun.Options{
		Dir: r.repo, Ref: "HEAD", StateDir: r.state, Project: "proj", Slug: slug, OutputLink: "link-1",
		Out: &r.out, Now: func() time.Time { return runAt },
		Setup: func(dir string) ([]string, error) { return r.setup, nil },
		Check: check,
	})
}

func (r *rig) worktrees(t *testing.T) string {
	t.Helper()
	out, _, err := git.Run(r.repo, nil, "worktree", "list", "--porcelain")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(out)
}

func TestDailyRun_GreenStoresTheTipAndTheSecondRunSkips(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	code, err := r.run(t, "nightly")
	if err != nil || code != dailyrun.ExitGreen {
		t.Fatalf("first run = %d, %v, want green", code, err)
	}
	rec, _ := dailyrun.ReadRecord(r.state, "proj", "nightly")
	if rec.LastGreenCommit != r.tip || !rec.LastGreenAt.Equal(runAt) || rec.OutputLink != "link-1" {
		t.Errorf("record = %+v, want the tip, the run time and the link", rec)
	}

	r.checkDir = ""
	code, err = r.run(t, "nightly")
	short, _ := git.ShortHash(r.repo, r.tip)
	want := "Trunk has not changed since the last green run (" + short + ").\n"
	if err != nil || code != dailyrun.SkipExitCode || r.out.String() != want {
		t.Errorf("second run = %d, %v, %q, want skip with %q", code, err, r.out.String(), want)
	}
	if r.checkDir != "" {
		t.Errorf("the check ran in %s on an unchanged trunk", r.checkDir)
	}
}

func TestDailyRun_AnotherScheduleOfTheProjectStillRuns(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	if code, err := r.run(t, "nightly"); err != nil || code != dailyrun.ExitGreen {
		t.Fatalf("nightly = %d, %v", code, err)
	}
	code, err := r.run(t, "weekly")
	if err != nil || code != dailyrun.ExitGreen || r.checkDir == "" {
		t.Errorf("weekly = %d, %v, check dir %q, want a run", code, err, r.checkDir)
	}
}

func TestDailyRun_ChecksTheTipInAWorktreeAfterSetup(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.setup = []string{"echo ran > setup.txt"}
	r.check = func(_ context.Context, dir string) (int, error) {
		if _, err := os.Stat(filepath.Join(dir, "setup.txt")); err != nil {
			t.Errorf("setup did not run in the worktree before the check: %v", err)
		}
		if _, err := os.Stat(filepath.Join(dir, "edit.txt")); err == nil {
			t.Error("the uncommitted edit is in the checked tree")
		}
		if dir == r.repo {
			t.Error("the check ran in the checkout")
		}
		return 0, nil
	}
	if code, err := r.run(t, "nightly"); err != nil || code != dailyrun.ExitGreen {
		t.Fatalf("run = %d, %v", code, err)
	}
	if _, err := os.Stat(filepath.Join(r.repo, "setup.txt")); err == nil {
		t.Error("setup ran in the checkout")
	}
}

func TestDailyRun_NoSetupRunsNothingExtra(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.check = func(_ context.Context, dir string) (int, error) {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if e.Name() == "setup.txt" {
				t.Error("an extra file appeared")
			}
		}
		return 0, nil
	}
	if code, err := r.run(t, "nightly"); err != nil || code != dailyrun.ExitGreen {
		t.Fatalf("run = %d, %v", code, err)
	}
}

func TestDailyRun_RedStoresTheRedTimeAndKeepsTheLastGreen(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	if code, _ := r.run(t, "nightly"); code != dailyrun.ExitGreen {
		t.Fatal("setup run was not green")
	}
	testutil.WriteFile(t, r.repo, "more.txt", "x")
	testutil.CommitAll(t, r.repo, "next")
	next, _ := git.RevParse(r.repo, "HEAD")
	r.exit = 1
	code, err := r.run(t, "nightly")
	if err != nil || code != dailyrun.ExitRed {
		t.Fatalf("run = %d, %v, want red", code, err)
	}
	rec, _ := dailyrun.ReadRecord(r.state, "proj", "nightly")
	if !rec.LastRedAt.Equal(runAt) || rec.LastGreenCommit != r.tip || rec.LastGreenCommit == next {
		t.Errorf("record = %+v, want the red time and the first green commit", rec)
	}
}

func TestDailyRun_WorktreeIsGoneAfterEveryEnd(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		exit    int
		cancel  bool
		wantErr bool
	}{
		"green":       {},
		"red":         {exit: 1},
		"timed out":   {cancel: true, wantErr: true},
		"interrupted": {cancel: true, wantErr: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newRig(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			r.check = func(ctx context.Context, dir string) (int, error) {
				if tc.cancel {
					cancel()
				}
				return tc.exit, nil
			}
			_, err := r.runCtx(t, ctx, "nightly")
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, want error %v", err, tc.wantErr)
			}
			if got := r.worktrees(t); strings.Count(got, "worktree ") != 1 {
				t.Errorf("worktrees after the run:\n%s\nwant only the checkout", got)
			}
			rec, _ := dailyrun.ReadRecord(r.state, "proj", "nightly")
			if tc.wantErr && (rec.LastGreenCommit != "" || !rec.LastRedAt.IsZero()) {
				t.Errorf("record = %+v, want nothing stored for a cancelled run", rec)
			}
		})
	}
}
