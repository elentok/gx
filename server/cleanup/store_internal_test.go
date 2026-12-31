package cleanup

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elentok/gx/cleanupscan"
	"github.com/elentok/gx/server/archive"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
)

// scanRig is a Cleanup over one project whose scan and clock the test drives.
type scanRig struct {
	c     *Cleanup
	scans atomic.Int32
	sizes atomic.Int32

	mu        sync.Mutex
	now       time.Time
	err       error
	hold      chan struct{} // a scan waits for it when set
	worktrees []cleanupscan.WorktreeScan
}

func newScanRig(t *testing.T) *scanRig {
	t.Helper()
	// Written by hand: servertest imports this package.
	store := t.TempDir()
	if err := os.MkdirAll(filepath.Join(store, "proj"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store, "proj", "project.json"), []byte(`{"name":"proj","repo":"/fake"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	r := &scanRig{now: time.Now()}
	r.c = New(Deps{
		TicketStore: store,
		Now: func() time.Time {
			r.mu.Lock()
			defer r.mu.Unlock()
			return r.now
		},
		Scan: func(string) (cleanupscan.Result, error) {
			r.scans.Add(1)
			r.mu.Lock()
			hold, err, worktrees := r.hold, r.err, r.worktrees
			r.mu.Unlock()
			if hold != nil {
				<-hold
			}
			return cleanupscan.Result{AtticRefs: []string{}, Worktrees: worktrees}, err
		},
		Size: func(context.Context, string) (uint64, error) {
			r.sizes.Add(1)
			return 1, nil
		},
		ArchiveRow: func(string, string) ([]string, error) { return nil, nil },
		ArchiveDryRun: func(string, string, []string) (archive.EpicCheck, error) {
			return archive.EpicCheck{}, nil
		},
	})
	return r
}

func (r *scanRig) set(f func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	f()
}

func (r *scanRig) holdScans() (release func()) {
	hold := make(chan struct{})
	r.set(func() { r.hold = hold })
	return func() {
		r.set(func() { r.hold = nil })
		close(hold)
	}
}

func (r *scanRig) project(t *testing.T) ops.CleanupProject {
	t.Helper()
	list, err := r.c.list()
	if err != nil || len(list.Projects) != 1 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	return list.Projects[0]
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	if !testutil.Poll(5*time.Second, time.Millisecond, ok) {
		t.Fatalf("timed out waiting for %s", what)
	}
}

// report runs the project report in the background.
func (r *scanRig) report() <-chan error {
	done := make(chan error, 1)
	go func() {
		_, err := r.c.Report("proj")
		done <- err
	}()
	return done
}

func ended(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the project report")
		return nil
	}
}

func TestScanStore_TheListReturnsAndTheReportWaitsForOneScan(t *testing.T) {
	r := newScanRig(t)
	release := r.holdScans()

	if p := r.project(t); p.State != ops.CleanupStateScanning {
		t.Errorf("project = %+v, want scanning", p)
	}
	first, second := r.report(), r.report()
	select {
	case err := <-first:
		t.Fatalf("report ended while the scan was held: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	release()
	for _, done := range []<-chan error{first, second} {
		if err := ended(t, done); err != nil {
			t.Error(err)
		}
	}
	if p := r.project(t); p.State != ops.CleanupStateDone {
		t.Errorf("project = %+v, want done", p)
	}
	if n := r.scans.Load(); n != 1 {
		t.Errorf("scans = %d, want 1", n)
	}
}

func TestScanStore_OnlyAResultOlderThanAnHourIsScannedAgain(t *testing.T) {
	r := newScanRig(t)
	if err := ended(t, r.report()); err != nil {
		t.Fatal(err)
	}
	r.set(func() { r.now = r.now.Add(59 * time.Minute) })
	r.project(t)
	if err := ended(t, r.report()); err != nil {
		t.Fatal(err)
	}
	if n := r.scans.Load(); n != 1 {
		t.Fatalf("scans within the hour = %d, want 1", n)
	}

	r.set(func() { r.now = r.now.Add(2 * time.Minute) })
	release := r.holdScans()
	// A rescan keeps showing the stored result.
	if p := r.project(t); p.State != ops.CleanupStateDone {
		t.Errorf("project = %+v, want done", p)
	}
	stale := r.report()
	release()
	if err := ended(t, stale); err != nil {
		t.Fatal(err)
	}
	if n := r.scans.Load(); n != 2 {
		t.Errorf("scans after the hour = %d, want 2", n)
	}
}

func TestScanStore_AFailedScanHasNoRowsAndIsTriedAgainLater(t *testing.T) {
	r := newScanRig(t)
	r.set(func() { r.err = errors.New("repo is gone") })
	if err := ended(t, r.report()); err == nil {
		t.Fatal("report of a failed scan has no error")
	}
	list, err := r.c.list()
	if err != nil || len(list.Rows) != 0 || list.Projects[0].State != ops.CleanupStateFailed || list.Projects[0].Error != "repo is gone" {
		t.Errorf("list = %+v, %v; want failed with its reason and no rows", list, err)
	}
	if n := r.scans.Load(); n != 1 {
		t.Fatalf("scans = %d, want 1", n)
	}

	if _, err := r.c.scanAll(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the scan from start a scan", func() bool { return r.scans.Load() == 2 })

	r.set(func() { r.now = r.now.Add(61 * time.Minute) })
	r.project(t)
	waitFor(t, "the scan after an hour", func() bool { return r.scans.Load() == 3 })
}

func TestScanStore_TheListMeasuresNoSize(t *testing.T) {
	r := newScanRig(t)
	r.project(t)
	waitFor(t, "the list's scan", func() bool { return r.project(t).State == ops.CleanupStateDone })
	if n := r.sizes.Load(); n != 0 {
		t.Errorf("sizes measured = %d, want 0", n)
	}
}

func TestCleanupList_SizesAreOptInAndOnlyOnWorktreeRows(t *testing.T) {
	r := newScanRig(t)
	r.set(func() {
		r.worktrees = []cleanupscan.WorktreeScan{
			{Branch: "with-wt", Path: "/fake/wt"},
			{Branch: "no-wt"},
		}
	})
	if err := ended(t, r.report()); err != nil {
		t.Fatal(err)
	}
	// The report measured the worktree; drop that, so the list has to.
	waitFor(t, "the report's size", func() bool { return r.sizes.Load() == 1 })
	r.c.Invalidate()

	read := func(query string) map[string]*uint64 {
		t.Helper()
		w := httptest.NewRecorder()
		r.c.read(w, httptest.NewRequest("GET", "/v1/cleanup"+query, nil))
		var list ops.CleanupList
		if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
			t.Fatalf("list = %d %s: %v", w.Code, w.Body, err)
		}
		sizes := map[string]*uint64{}
		for _, row := range list.Rows {
			sizes[row.Name] = row.SizeBytes
		}
		if len(sizes) != 2 {
			t.Fatalf("rows = %+v, want the worktree and the branch", list.Rows)
		}
		return sizes
	}
	read("")
	if got := read("?sizes=1"); got["no-wt"] != nil {
		t.Errorf("branch row size = %d, want none", *got["no-wt"])
	}
	if !testutil.Poll(5*time.Second, time.Millisecond, func() bool { return read("?sizes=1")["with-wt"] != nil }) {
		t.Fatal("timed out waiting for the worktree row's size_bytes")
	}
	got := read("?sizes=1")
	if *got["with-wt"] != 1 || got["no-wt"] != nil {
		t.Errorf("sizes = %v, want 1 on the worktree row only", got)
	}
	if n := r.sizes.Load(); n != 2 {
		t.Errorf("sizes measured = %d, want the report's and one for the list", n)
	}
}

func TestScanStore_ARemovalDuringAScanRunsItAgain(t *testing.T) {
	r := newScanRig(t)
	release := r.holdScans()
	r.project(t)
	waitFor(t, "the held scan", func() bool { return r.scans.Load() == 1 })
	r.c.drop("proj")
	release()
	if err := ended(t, r.report()); err != nil {
		t.Fatal(err)
	}
	if n := r.scans.Load(); n != 2 {
		t.Errorf("scans = %d, want the held one and one after the removal", n)
	}
}
