package cleanup_test

import (
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/cleanupscan"
	"github.com/elentok/gx/server/cleanup"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire/ops"
)

func TestScanStore_ARescanAfterARemovalKeepsTheOtherRows(t *testing.T) {
	repo := listRepo(t)
	gone := mergedWorktree(t, repo, "gone")
	mergedWorktree(t, repo, "unhooked")
	stays := mergedWorktree(t, repo, "stays")
	detached := filepath.Join(t.TempDir(), "detached")
	gitIn(t, repo, "worktree", "add", "--detach", detached)
	// git lists resolved paths.
	stays, err := filepath.EvalSymlinks(stays)
	if err != nil {
		t.Fatal(err)
	}
	store := t.TempDir()
	if err := servertest.WriteEpic(store, "proj", ""); err != nil {
		t.Fatal(err)
	}
	servertest.SetProjectRepo(t, store, "proj", repo)
	var mu sync.Mutex // held to keep a scan from ending
	c := cleanup.New(cleanup.Deps{
		TicketStore: store,
		StateDir:    t.TempDir(),
		Scan: func(root string) (cleanupscan.Result, error) {
			mu.Lock()
			defer mu.Unlock()
			return cleanupscan.ScanIn(store, root)
		},
	})
	if _, err := c.Report("proj"); err != nil {
		t.Fatal(err)
	}

	mu.Lock()
	release := sync.OnceFunc(mu.Unlock)
	defer release()
	gitIn(t, repo, "worktree", "remove", detached)
	if res, err := c.RemoveUnmergedWorktree("proj", "unhooked"); err != nil || res.Refused {
		t.Fatalf("remove unhooked = %+v, %v", res, err)
	}
	if res, err := c.RemoveWorktree("proj", "gone"); err != nil || res.Refused {
		t.Fatalf("remove gone = %+v, %v", res, err)
	}
	if _, err := os.Stat(gone); !os.IsNotExist(err) {
		t.Fatalf("worktree %s is still there: %v", gone, err)
	}

	list, err := cleanup.List(c)
	if err != nil {
		t.Fatal(err)
	}
	if got := list.Projects[0].State; got != ops.CleanupStateDone {
		t.Errorf("state during the rescan = %q, want done", got)
	}
	var parts []string
	for _, row := range list.Rows {
		for _, p := range row.Parts {
			parts = append(parts, p.Name)
		}
	}
	slices.Sort(parts)
	if want := []string{stays, "stays", "unhooked"}; !slices.Equal(parts, want) {
		t.Errorf("parts during the rescan = %v, want %v", parts, want)
	}

	// The report waits for the new scan, so it lists what the old one could not.
	oldBranch(t, repo, "later")
	reported := make(chan []ops.CleanupRow, 1)
	go func() {
		res, err := c.Report("proj")
		if err != nil {
			t.Error(err)
		}
		reported <- res.Rows
	}()
	select {
	case rows := <-reported:
		t.Fatalf("report ended during the rescan with %+v", rows)
	case <-time.After(50 * time.Millisecond):
	}
	release()
	select {
	case rows := <-reported:
		if !slices.ContainsFunc(rows, func(r ops.CleanupRow) bool { return r.Name == "later" }) {
			t.Errorf("report rows = %+v, want the new branch", rows)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the report")
	}
}
