package brief

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/testutil"
)

// leftoverBase registers a base checkout by hand, as a killed run leaves it.
// It returns the temp dir and the checkout path as git prints it.
func leftoverBase(t *testing.T, repo string) (tmp, tree string) {
	t.Helper()
	tmp = filepath.Join(t.TempDir(), "gx-brief-base-x")
	tree = filepath.Join(tmp, "tree")
	testutil.MustGitExported(t, repo, "worktree", "add", "--detach", tree, "HEAD")
	resolved, err := filepath.EvalSymlinks(tree)
	if err != nil {
		t.Fatal(err)
	}
	return tmp, resolved
}

func runBaseOnce(t *testing.T, repo string) (string, int) {
	t.Helper()
	return runBriefCmd(t, repo, "go-test", "--base", "main", "-run", "^TestStable$", "./sub")
}

func worktreeCount(t *testing.T, repo string) int {
	t.Helper()
	return strings.Count(gitOutput(t, repo, "worktree", "list", "--porcelain"), "worktree ")
}

func TestBrief_BaseSweepRemovesAbandonedCheckout(t *testing.T) {
	t.Parallel()
	repo, _ := baseRepo(t, stableTest)
	tmp, tree := leftoverBase(t, repo)
	testutil.WriteFile(t, tmp, "lock", "")

	out, code := runBaseOnce(t, repo)

	if code != 0 || strings.Count(out, tree) != 1 || !strings.Contains(out, "abandoned base checkout "+tree+"\n") {
		t.Errorf("exit = %d, out:\n%s", code, out)
	}
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Errorf("temp dir kept: %v", err)
	}
	assertOnlyOwnWorktree(t, repo)
}

func TestBrief_BaseSweepRemovesHalfDeletedCheckout(t *testing.T) {
	t.Parallel()
	repo, _ := baseRepo(t, stableTest)
	tmp, tree := leftoverBase(t, repo)
	testutil.WriteFile(t, tmp, "lock", "")
	if err := os.Remove(filepath.Join(tree, ".git")); err != nil {
		t.Fatal(err)
	}

	out, code := runBaseOnce(t, repo)

	if code != 0 || !strings.Contains(out, "abandoned base checkout "+tree+"\n") {
		t.Errorf("exit = %d, out:\n%s", code, out)
	}
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Errorf("temp dir kept: %v", err)
	}
	assertOnlyOwnWorktree(t, repo)
}

func TestBrief_BaseSweepKeepsLockedHalfDeletedCheckout(t *testing.T) {
	t.Parallel()
	repo, _ := baseRepo(t, stableTest)
	tmp, tree := leftoverBase(t, repo)
	testutil.WriteFile(t, tmp, "lock", "")
	testutil.MustGitExported(t, repo, "worktree", "lock", tree)
	if err := os.Remove(filepath.Join(tree, ".git")); err != nil {
		t.Fatal(err)
	}

	out, code := runBaseOnce(t, repo)

	if code != 0 || strings.Contains(out, "abandoned") || worktreeCount(t, repo) != 2 {
		t.Errorf("exit = %d, out:\n%s", code, out)
	}
	if _, err := os.Stat(tree); err != nil {
		t.Errorf("locked checkout files removed: %v", err)
	}
}

func TestBrief_BaseSweepKeepsLockedCheckout(t *testing.T) {
	t.Parallel()
	repo, _ := baseRepo(t, stableTest)
	tmp, _ := leftoverBase(t, repo)
	testutil.WriteFile(t, tmp, "lock", "")
	f, err := os.Open(filepath.Join(tmp, "lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}

	out, code := runBaseOnce(t, repo)

	if code != 0 || strings.Contains(out, "abandoned") || worktreeCount(t, repo) != 2 {
		t.Errorf("exit = %d, out:\n%s", code, out)
	}
}

// Large: the sweep could delete a new checkout with no lock file yet, or never an old one; needs real git worktrees.
func TestBrief_BaseSweepWithoutLockFileWaitsADay(t *testing.T) {
	t.Parallel()
	repo, _ := baseRepo(t, stableTest)
	tmp, _ := leftoverBase(t, repo)

	if out, code := runBaseOnce(t, repo); code != 0 || strings.Contains(out, "abandoned") || worktreeCount(t, repo) != 2 {
		t.Errorf("new: exit = %d, out:\n%s", code, out)
	}

	old := time.Now().Add(-25 * time.Hour)
	if err := os.Chtimes(tmp, old, old); err != nil {
		t.Fatal(err)
	}
	out, code := runBaseOnce(t, repo)
	if code != 0 || !strings.Contains(out, "abandoned base checkout ") {
		t.Errorf("old: exit = %d, out:\n%s", code, out)
	}
	assertOnlyOwnWorktree(t, repo)
}

func TestBrief_BaseSweepFailureKeepsRunPassing(t *testing.T) {
	t.Parallel()
	repo, _ := baseRepo(t, stableTest)
	tmp, tree := leftoverBase(t, repo)
	testutil.WriteFile(t, tmp, "lock", "")
	testutil.MustGitExported(t, repo, "worktree", "lock", tree)

	out, code := runBaseOnce(t, repo)

	if code != 0 || strings.Contains(out, "abandoned") || !strings.Contains(out, "PASS go-test") {
		t.Errorf("exit = %d, out:\n%s", code, out)
	}
	if worktreeCount(t, repo) != 2 {
		t.Errorf("locked checkout was removed")
	}
}

// Large: the sweep could delete a checkout another run is using, which needs a real held lock and worktree.
func TestBrief_BaseSweepKeepsRunningCheckout(t *testing.T) {
	t.Parallel()
	started := filepath.Join(t.TempDir(), "started")
	repo, _ := baseRepo(t, fmt.Sprintf(`package sub

import (
	"os"
	"testing"
	"time"
)

func TestStable(t *testing.T) {
	os.WriteFile(%q, nil, 0o644)
	<-time.After(time.Minute)
}
`, started))
	signals := make(chan os.Signal, 1)
	var out bytes.Buffer
	d := Deps{
		Env:     cmdbase.Env{Stdout: &out, Stderr: &out, Getwd: func() (string, error) { return repo, nil }, Env: cmdtest.EnvFor(t)},
		Signals: func() (<-chan os.Signal, func()) { return signals, func() {} },
	}
	done := make(chan error, 1)
	go func() {
		done <- cmdtest.Run(t, d.Env, []string{"brief", "go-test", "--base", "main", "./sub"}, New(d))
	}()
	testutil.WaitFor(t, 50*time.Second, "the base test to start", func() bool {
		_, err := os.Stat(started)
		return err == nil
	})

	second, code := runBriefCmd(t, repo, "go-test", "--base", "main", "-run", "^TestNone$", "./sub")
	if strings.Contains(second, "abandoned") || worktreeCount(t, repo) != 2 {
		t.Errorf("second run (exit %d) touched the first one's checkout:\n%s", code, second)
	}

	signals <- syscall.SIGTERM
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("the interrupted run did not return")
	}
	assertOnlyOwnWorktree(t, repo)
}
