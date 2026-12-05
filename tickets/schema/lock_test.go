package schema

import (
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLockTicket_LeftoverFileOfADeadHolderDoesNotBlock(t *testing.T) {
	defer SetLockTimeoutForTest(100 * time.Millisecond)()
	path := filepath.Join(t.TempDir(), "01.md")
	// What a SIGKILLed holder leaves behind.
	if err := os.WriteFile(path+".lock", nil, 0o644); err != nil {
		t.Fatal(err)
	}

	unlock, err := LockTicket(path)
	if err != nil {
		t.Fatalf("lock over a leftover file: %v", err)
	}
	if second, err := LockTicket(path); err == nil {
		second()
		t.Fatal("locked a ticket that is already held")
	}
	unlock()
	if _, err := os.Stat(path + ".lock"); !os.IsNotExist(err) {
		t.Errorf("lock file after unlock: %v, want removed", err)
	}
}

// Unlock removes the file, so a waiter can end up locking an unlinked inode.
func TestLockTicket_ExcludesAcrossUnlocks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "01.md")
	var (
		wg             sync.WaitGroup
		held, overlaps atomic.Int32
	)
	for range 8 {
		wg.Go(func() {
			for range 50 {
				unlock, err := LockTicket(path)
				if err != nil {
					t.Error(err)
					return
				}
				if held.Add(1) != 1 {
					overlaps.Add(1)
				}
				held.Add(-1)
				unlock()
			}
		})
	}
	wg.Wait()
	if n := overlaps.Load(); n != 0 {
		t.Errorf("%d overlapping holds", n)
	}
}
