//go:build gxfixture

package cleanup

import (
	"context"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"
)

// heldInFixture reports whether the file GX_HOLD_CLEANUP_SCAN names holds
// project's first scan. An empty file holds every project, and otherwise it
// lists the held ones. Removing it releases them.
func heldInFixture(project string) bool {
	path := os.Getenv("GX_HOLD_CLEANUP_SCAN")
	if path == "" {
		return false
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	names := strings.Fields(string(raw))
	return len(names) == 0 || slices.Contains(names, project)
}

// waitInFixture blocks a scan of project while it is held. A signal ends the
// wait, as a request may be waiting for the scan.
func waitInFixture(project string) {
	waitWhile(func() bool { return heldInFixture(project) })
}

// waitJobInFixture blocks the clean job before it cleans the row id, while the
// file GX_HOLD_CLEANUP_JOB names lists it or is empty.
func waitJobInFixture(id string) {
	waitWhile(func() bool {
		raw, err := os.ReadFile(os.Getenv("GX_HOLD_CLEANUP_JOB"))
		if err != nil {
			return false
		}
		ids := strings.Fields(string(raw))
		return len(ids) == 0 || slices.Contains(ids, id)
	})
}

func waitWhile(held func() bool) {
	if !held() {
		return
	}
	stopping, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	for held() {
		select {
		case <-stopping.Done():
			return
		case <-time.After(100 * time.Millisecond):
		}
	}
}
