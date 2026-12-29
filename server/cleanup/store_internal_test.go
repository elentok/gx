package cleanup

import (
	"context"
	"errors"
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

	mu   sync.Mutex
	now  time.Time
	err  error
	hold chan struct{} // a scan waits for it when set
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
			hold, err := r.hold, r.err
			r.mu.Unlock()
			if hold != nil {
				<-hold
			}
			return cleanupscan.Result{AtticRefs: []string{}}, err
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
