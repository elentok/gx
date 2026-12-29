package archive

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
)

func TestBetweenArchives_TheReadOnlyCheckDoesNotWait(t *testing.T) {
	t.Parallel()
	a := New(Deps{TicketStore: t.TempDir()})
	checked := make(chan error, 1)

	err := a.BetweenArchives(func() error {
		go func() {
			_, err := a.DryRun("proj", "epic", nil)
			checked <- err
		}()
		select {
		case err := <-checked:
			return err
		case <-time.After(5 * time.Second):
			return errors.New("timed out waiting for DryRun to return while the archive lock is held")
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestBetweenArchives_AnArchiveWaitsAndThenFindsTheStamp(t *testing.T) {
	t.Parallel()
	a := New(Deps{})
	stamp := filepath.Join(t.TempDir(), "stamp")
	found := make(chan error, 1)

	err := a.BetweenArchives(func() error {
		// An archive takes mu, so a held mu is what makes it wait.
		if a.mu.TryLock() {
			a.mu.Unlock()
			t.Error("fn ran without the archive lock")
		}
		go func() {
			_, err := a.Epics(wire.ArchiveRequest{})
			if err == nil {
				_, err = os.Stat(stamp)
			}
			found <- err
		}()
		return os.WriteFile(stamp, nil, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := <-found; err != nil {
		t.Errorf("the archive ran without finding the stamp: %v", err)
	}
	if !a.mu.TryLock() {
		t.Fatal("the lock is still held after fn")
	}
	a.mu.Unlock()
}
