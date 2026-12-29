package stableroot

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/testutil"
)

const testWait = 10 * time.Second

func claim(t *testing.T, base string) (string, func()) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testWait)
	defer cancel()
	root, release, err := Claim(ctx, base, func() {})
	if err != nil {
		t.Fatal(err)
	}
	return root, release
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestClaim_StableGivesTheSamePathInTurn(t *testing.T) {
	base := testutil.ShortDir(t)
	first, release := claim(t, base)
	release()
	second, release := claim(t, base)
	defer release()

	want, err := filepath.EvalSymlinks(filepath.Join(base, dirName))
	if err != nil {
		t.Fatal(err)
	}
	if first != want || second != want {
		t.Errorf("roots = %q, %q, want %q both times", first, second, want)
	}
}

func TestClaim_StableWaitsForTheHolder(t *testing.T) {
	base := testutil.ShortDir(t)
	root, release := claim(t, base)
	mine := filepath.Join(root, "mine")
	write(t, mine, "first run")

	ctx, cancel := context.WithTimeout(context.Background(), testWait)
	defer cancel()
	waiting := make(chan struct{})
	claimed := make(chan error, 1)
	go func() {
		_, releaseSecond, err := Claim(ctx, base, func() { close(waiting) })
		if err == nil {
			defer releaseSecond()
		}
		claimed <- err
	}()

	select {
	case <-waiting:
	case err := <-claimed:
		t.Fatalf("second claim returned (%v) while the first was held", err)
	case <-ctx.Done():
		t.Fatal("second claim never said it was waiting")
	}
	if _, err := os.Stat(mine); err != nil {
		t.Errorf("the waiting claim touched the holder's files: %v", err)
	}
	release()
	if err := <-claimed; err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(mine); !os.IsNotExist(err) {
		t.Errorf("first run's file survived the second claim: %v", err)
	}
}

func TestClaim_StableWaitEndsWithTheContext(t *testing.T) {
	base := testutil.ShortDir(t)
	_, release := claim(t, base)
	defer release()

	ctx, cancel := context.WithTimeout(context.Background(), testWait)
	defer cancel()
	_, _, err := Claim(ctx, base, cancel)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

func TestClaim_StableStartsEmptyAfterAKilledRun(t *testing.T) {
	base := testutil.ShortDir(t)
	left := filepath.Join(base, dirName, "repo", "leftover")
	write(t, left, "killed run")
	// Go's module cache is read-only, and so is what a run may leave behind.
	if err := os.Chmod(filepath.Dir(left), 0o500); err != nil {
		t.Fatal(err)
	}

	root, release := claim(t, base)
	defer release()

	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("root holds %v, want it empty", entries)
	}
}

func TestLeftovers_PicksWhatAKilledRunLeftRunning(t *testing.T) {
	ps := `    1     0 /sbin/launchd
   10     1 gx agent-holder --dir /private/tmp/gxf-stable/data
   11    10 codex
   12    11 node helper
   20     1 /elsewhere/gx server
   30     1 gx agent-holder --dir /private/tmp/gxf-stable2/data
   40     1 zsh -c gxfixture /private/tmp/gxf-stable/x
   41    40 gxfixture --evidence-dir /private/tmp/gxf-stable/x
`
	// 20 is a server started with --gx, so only its lock file leads to it; 41 is
	// the claiming process and 40 its shell.
	got := leftovers(ps, "/private/tmp/gxf-stable", 20, 41, 0, func(int) bool { return false })
	if want := []int{10, 20, 11, 12}; !slices.Equal(got, want) {
		t.Errorf("leftovers = %v, want %v", got, want)
	}
}

func TestTryHold_LeavesAHeldStableRootToItsRun(t *testing.T) {
	base := testutil.ShortDir(t)
	root, release := claim(t, base)

	_, owned, err := TryHold(root)
	if err != nil || owned {
		t.Errorf("TryHold of a claimed root: owned=%v err=%v, want not owned", owned, err)
	}
	release()
	held, owned, err := TryHold(root)
	if err != nil || !owned {
		t.Fatalf("TryHold of a free root: owned=%v err=%v, want owned", owned, err)
	}
	held()
}

func TestClaim_UnstableGivesANewDirectoryEachTime(t *testing.T) {
	first, releaseFirst := claim(t, "")
	second, releaseSecond := claim(t, "")
	for _, root := range []string{first, second} {
		t.Cleanup(func() { _ = os.RemoveAll(root) })
		if st, err := os.Stat(root); err != nil || !st.IsDir() {
			t.Errorf("root %q is not a directory: %v", root, err)
		}
	}
	if first == second {
		t.Errorf("both claims got %q", first)
	}
	releaseFirst()
	releaseSecond()
}
