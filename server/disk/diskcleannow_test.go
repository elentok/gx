package disk_test

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/projectlock"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
)

const cleanDisk = "d1"

func (r *cleanRig) cleanNow(t *testing.T) wire.CleanNowResult {
	t.Helper()
	res, err := r.h.Client.Admin.CleanDisk(context.Background(), cleanDisk)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// cleanNowAsync starts a "clean now" that blocks on the runner.
func (r *cleanRig) cleanNowAsync() <-chan wire.CleanNowResult {
	done := make(chan wire.CleanNowResult, 1)
	go func() {
		res, _ := r.h.Client.Admin.CleanDisk(context.Background(), cleanDisk)
		done <- res
	}()
	return done
}

// known waits for the watcher to have read the disk once.
func (r *cleanRig) known(t *testing.T) {
	t.Helper()
	servertest.Await(t, func() bool {
		rep, err := r.h.Client.Admin.DiskStatus(context.Background())
		if err != nil {
			return false
		}
		for _, d := range rep.Disks {
			if d.ID == cleanDisk {
				return true
			}
		}
		return false
	})
}

func (r *cleanRig) afterEachRun(f func()) {
	r.clean.mu.Lock()
	r.clean.after = f
	r.clean.mu.Unlock()
}

// Story 37.
func TestDiskCleanNow_RunsTheSameWorkAndStaysArmed(t *testing.T) {
	t.Parallel()
	r := startCleanRig(t, map[string]string{"plain": "", "custom": overrideCmd}, 0, 10*gb)
	r.known(t)
	res := r.cleanNow(t)
	if res.Refused || res.Held || res.NoCleanupCommand {
		t.Fatalf("result = %+v", res)
	}
	want := []string{"go clean -cache @ " + r.repos["plain"], "make tidy @ " + r.repos["custom"]}
	got := r.clean.recorded()
	if len(got) != 2 || !(got[0] == want[0] && got[1] == want[1] || got[0] == want[1] && got[1] == want[0]) {
		t.Fatalf("calls = %v, want %v", got, want)
	}
	r.setFree(3 * gb)
	r.waitCalls(t, 4)
}

// Story 38, held disk.
func TestDiskCleanNow_HoldEndsInTheResponse(t *testing.T) {
	t.Parallel()
	r := startCleanRig(t, map[string]string{"proj": ""}, 0, 10*gb)
	r.setFree(3 * gb)
	r.waitClean(t, 1)
	r.disksWhen(t, "held", func(d []wire.DiskStatus) bool { return len(d) == 1 && d[0].Held && !d[0].Cleaning })
	r.afterEachRun(func() { r.setFree(50 * gb) })
	res := r.cleanNow(t)
	if res.Refused || res.Held || res.FreeBytes != 50*gb || res.FreedBytes != 47*gb {
		t.Fatalf("result = %+v", res)
	}
	snap, err := r.h.Client.Snapshot(context.Background())
	if err != nil || len(snap.Disks) != 0 {
		t.Errorf("snapshot disks = %+v, %v; want none", snap.Disks, err)
	}
	r.waitClean(t, 2)
	r.letWatcherRead(t)
	if n := r.countBodies("Disk clean"); n != 2 {
		t.Errorf("clean notices = %d, want 2", n)
	}
	if r.countBodies("Dispatch resumed") != 0 {
		t.Error("a resume notice was sent")
	}
}

// Story 38, warned disk.
func TestDiskCleanNow_UnheldDiskKeepsDispatching(t *testing.T) {
	t.Parallel()
	r := startCleanRig(t, map[string]string{"proj": ""}, 20*gb, 10*gb)
	r.setFree(15 * gb)
	r.known(t)
	r.clean.blockUntilCleanup(t)
	done := r.cleanNowAsync()
	r.waitCalls(t, 1)
	r.queue(t, "proj:epic-a/01")
	servertest.Await(t, func() bool { return len(r.start()) >= 1 })
	r.clean.release()
	if res := <-done; res.Refused || res.Held {
		t.Fatalf("result = %+v", res)
	}
	body := r.waitClean(t, 1)
	if !strings.Contains(body, "Dispatch is not held.") {
		t.Errorf("notice = %s, want not held", body)
	}
	if r.countBodies("Dispatch resumed") != 0 {
		t.Error("a resume notice was sent")
	}
}

// Story 39.
func TestDiskCleanNow_NoCleanupWorkOnlyReadsAgain(t *testing.T) {
	t.Parallel()
	r := startCleanRig(t, map[string]string{"proj": noCmd}, 0, 10*gb)
	r.setFree(3 * gb)
	r.waitClean(t, 1)
	r.setFree(50 * gb)
	res := r.cleanNow(t)
	if res.Refused || res.Held || res.FreeBytes != 50*gb || !res.NoCleanupCommand {
		t.Fatalf("result = %+v", res)
	}
	r.wantCalls(t, 0)
	if body := r.waitClean(t, 2); !strings.Contains(body, "No cleanup command set") || strings.Contains(body, "Freed") {
		t.Errorf("notice = %s, want no cleanup command set", body)
	}
}

func TestDiskCleanNow_RemovesOldLockFiles(t *testing.T) {
	t.Parallel()
	for name, extra := range map[string]string{"with a cleanup command": "", "with none": noCmd} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := startCleanRig(t, map[string]string{"proj": extra}, 0, 10*gb)
			r.known(t)
			locks := projectlock.Dir(r.h.StateDir)
			if err := os.MkdirAll(locks, 0o700); err != nil {
				t.Fatal(err)
			}
			stale := filepath.Join(locks, "gx-project-stale.lock")
			if err := os.WriteFile(stale, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			old := time.Now().AddDate(0, 0, -30)
			if err := os.Chtimes(stale, old, old); err != nil {
				t.Fatal(err)
			}
			r.cleanNow(t)
			if _, err := os.Stat(stale); !os.IsNotExist(err) {
				t.Errorf("old lock file is still there: %v", err)
			}
		})
	}
}

func TestDiskCleanNow_RemovesCheckoutBuildsNobodyHolds(t *testing.T) {
	t.Parallel()
	r := startCleanRig(t, map[string]string{"proj": noCmd}, 0, 10*gb)
	r.known(t)
	bins := filepath.Join(r.h.StateDir, "checkout-bin")
	idle := filepath.Join(bins, "0123456789abcdef")
	held := filepath.Join(bins, "fedcba9876543210")
	for _, dir := range []string{idle, held} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	f, err := os.Open(held)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH); err != nil {
		t.Fatal(err)
	}
	r.cleanNow(t)
	if _, err := os.Stat(idle); !os.IsNotExist(err) {
		t.Errorf("idle build is still there: %v", err)
	}
	if _, err := os.Stat(held); err != nil {
		t.Errorf("held build is gone: %v", err)
	}
}

// Story 41.
func TestDiskCleanNow_Refusals(t *testing.T) {
	t.Parallel()
	t.Run("automatic clean running", func(t *testing.T) {
		t.Parallel()
		r := startCleanRig(t, map[string]string{"proj": ""}, 0, 10*gb)
		r.clean.blockUntilCleanup(t)
		r.setFree(3 * gb)
		r.waitCalls(t, 1)
		res := r.cleanNow(t)
		if !res.Refused || res.Reason != wire.CleanNowReasonCleanRunning || res.Message != "clean already running" {
			t.Errorf("result = %+v", res)
		}
		r.clean.release()
	})
	t.Run("clean now running", func(t *testing.T) {
		t.Parallel()
		r := startCleanRig(t, map[string]string{"proj": ""}, 0, 10*gb)
		r.known(t)
		r.clean.blockUntilCleanup(t)
		done := r.cleanNowAsync()
		r.waitCalls(t, 1)
		res := r.cleanNow(t)
		if !res.Refused || res.Message != "clean already running" {
			t.Errorf("result = %+v", res)
		}
		r.clean.release()
		if first := <-done; first.Refused {
			t.Errorf("first = %+v", first)
		}
	})
	t.Run("unknown disk", func(t *testing.T) {
		t.Parallel()
		r := startCleanRig(t, map[string]string{"proj": ""}, 0, 10*gb)
		res, err := r.h.Client.Admin.CleanDisk(context.Background(), "nope")
		if err != nil || !res.Refused || res.Reason != wire.CleanNowReasonUnknownDisk {
			t.Errorf("result = %+v, %v", res, err)
		}
	})
}

// Story 41: a "clean now" never changes armed or spent.
func TestDiskCleanNow_ArmedStaysArmed(t *testing.T) {
	t.Parallel()
	r := startCleanRig(t, map[string]string{"proj": ""}, 0, 10*gb)
	r.known(t)
	r.clean.blockUntilCleanup(t)
	done := r.cleanNowAsync()
	r.waitCalls(t, 1)
	r.setFree(3 * gb)
	r.disksWhen(t, "held", func(d []wire.DiskStatus) bool { return len(d) == 1 && d[0].Held })
	r.wantCalls(t, 1)
	r.clean.release()
	if res := <-done; !res.Held {
		t.Fatalf("result = %+v, want held", res)
	}
	r.waitCalls(t, 2)
}

func TestDiskCleanNow_FailureIsAnAnswer(t *testing.T) {
	t.Parallel()
	r := startCleanRig(t, map[string]string{"proj": ""}, 0, 10*gb)
	r.known(t)
	r.clean.err = errors.New("boom")
	res := r.cleanNow(t)
	if res.Refused || !strings.Contains(res.Failure, "go clean -cache") {
		t.Fatalf("result = %+v", res)
	}
	if body := r.waitClean(t, 1); !strings.Contains(body, "failed") {
		t.Errorf("notice = %s, want failed", body)
	}
}

func TestWebDiskClean_PostReachesTheHandler(t *testing.T) {
	t.Parallel()
	h, base := servertest.StartWeb(t)
	cookie := servertest.Login(t, h.StateDir, base)
	code, body := servertest.WebPostJSON(t, base+"/v1/disk/clean", `{"disk":"nope"}`, cookie, "", servertest.JSONPost(base))
	if code != http.StatusOK || servertest.ReasonOf(t, body) != wire.CleanNowReasonUnknownDisk {
		t.Errorf("web disk clean = %d %s", code, body)
	}
}
