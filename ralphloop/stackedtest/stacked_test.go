// Package stackedtest_test tests the first-run rebase of an epic stacked on a
// squashed epic. It is apart from ralphloop, whose tests are at their size limit.
package stackedtest_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/internal/fixture"
	"github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/tickets"
)

const epic = "fix-it"

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func commit(t *testing.T, repo, file, content, message string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(repo, file), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", file)
	git(t, repo, "commit", "-m", message)
}

// stacked builds an epic branch on top of the squashed epic "first", whose two
// commits change one file, so replaying them over its squash commit conflicts.
func stacked(t *testing.T) (deps.Deps, ralphloop.OneIteration) {
	t.Helper()
	repo := t.TempDir()
	git(t, repo, "init", "-b", "main")
	git(t, repo, "config", "user.email", "t@example.com")
	git(t, repo, "config", "user.name", "T")
	commit(t, repo, "base.txt", "base\n", "root")
	git(t, repo, "checkout", "-b", "first")
	commit(t, repo, "first.txt", "one\n", "one\n\nRalph-Loop-Ticket: first/01")
	commit(t, repo, "first.txt", "two\n", "two\n\nRalph-Loop-Ticket: first/02")
	git(t, repo, "update-ref", "refs/gx/squashed/first", "first")
	git(t, repo, "checkout", "-b", epic)
	commit(t, repo, "own.txt", "own\n", "own work")
	git(t, repo, "checkout", "main")

	d := deps.DefaultDeps()
	d.InstallDeps = func(context.Context, string, string, deps.SetupPlan) (deps.InstallResult, error) {
		return deps.InstallResult{}, nil
	}
	wtDir := filepath.Join(t.TempDir(), "wt")
	d.WorktreeDir = func(string) (string, error) { return wtDir, nil }
	return d, ralphloop.OneIteration{
		RepoDir: repo, Epic: epic, RootBase: "main", Ticket: tickets.Ticket{Identifier: "01"},
		ScratchDir: fixture.WriteEpic(t, epic, map[string]string{
			"01-a.md": "---\nid: \"01\"\nstatus: claimed\ntype: implement\n---\n# A\n",
		}),
	}
}

func TestPrepareFeature_RebasesAStackedEpicWithOnlyItsOwnCommits(t *testing.T) {
	for name, trunkCommit := range map[string]struct{ file, content string }{
		"trunk ahead":              {"trunk.txt", "trunk\n"},
		"first epic squash merged": {"first.txt", "two\n"},
	} {
		t.Run(name, func(t *testing.T) {
			d, o := stacked(t)
			commit(t, o.RepoDir, trunkCommit.file, trunkCommit.content, "on trunk")

			if _, err := ralphloop.PrepareFeature(d, o); err != nil {
				t.Fatal(err)
			}

			if got := git(t, o.RepoDir, "log", "--format=%s", "main.."+epic); got != "own work" {
				t.Errorf("commits above trunk = %q, want only %q", got, "own work")
			}
			git(t, o.RepoDir, "merge-base", "--is-ancestor", "main", epic)
		})
	}
}

func TestProjectStartingPoint_StackedBranchStartsAfterTheSquashedEpic(t *testing.T) {
	_, o := stacked(t)
	want := git(t, o.RepoDir, "rev-parse", "first")
	for name, e := range map[string]*tickets.Epic{
		"epic":                 {Name: epic},
		"nil epic":             nil,
		"renamed, listed name": {Name: "renamed", BranchName: epic, ListedBranch: "listed"},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := merge.ProjectStartingPoint(o.ScratchDir, o.RepoDir, epic, e)
			if err != nil || got != want {
				t.Errorf("ProjectStartingPoint = %q, %v; want %q", got, err, want)
			}
		})
	}
}

func TestProjectStartingPoint_BranchOfNoSquashedEpicHasNone(t *testing.T) {
	_, o := stacked(t)
	git(t, o.RepoDir, "checkout", "-b", "plain", "main")
	commit(t, o.RepoDir, "plain.txt", "plain\n", "plain work\n\nRalph-Loop-Ticket: plain/01")
	got, err := merge.ProjectStartingPoint(o.ScratchDir, o.RepoDir, "plain", &tickets.Epic{Name: "plain"})
	if err != nil || got != "" {
		t.Errorf("ProjectStartingPoint = %q, %v; want none", got, err)
	}
}

func TestPrepareFeature_SkipsTheRebaseWhenTheStartingPointIsUnknown(t *testing.T) {
	d, o := stacked(t)
	commit(t, o.RepoDir, "trunk.txt", "trunk\n", "on trunk")
	if err := os.WriteFile(filepath.Join(o.ScratchDir, "project.json"), []byte(`{"trunk":"missing-trunk"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	tip := git(t, o.RepoDir, "rev-parse", epic)

	if _, err := ralphloop.PrepareFeature(d, o); err != nil {
		t.Fatal(err)
	}

	if got := git(t, o.RepoDir, "rev-parse", epic); got != tip {
		t.Errorf("branch tip moved from %s to %s", tip, got)
	}
	evs, _, err := runlog.ReadEvents(o.ScratchDir, epic)
	if err != nil {
		t.Fatal(err)
	}
	for _, ev := range evs {
		if ev.Type == string(events.EpicRebaseSkipped) && strings.Contains(ev.Reason, "missing-trunk") {
			return
		}
	}
	t.Errorf("no %s event naming missing-trunk in %+v", events.EpicRebaseSkipped, evs)
}
