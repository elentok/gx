package merge

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestRebaseMarker_RoundTripAndStaysApartFromTheMergeMarker(t *testing.T) {
	dir := t.TempDir()
	if m, err := ReadRebaseMarker(dir); err != nil || m != nil {
		t.Fatalf("empty read = %v, %v", m, err)
	}
	want := RebaseMarker{
		Epic:             "e",
		TicketTips:       map[string]string{"01": "aaa", "02": "bbb"},
		FeatureTipBefore: "f1",
		FeatureTipAfter:  "f2",
		RemoteTip:        "r1",
	}
	if err := AcquireMergeLock(dir); err != nil {
		t.Fatal(err)
	}
	if err := WriteRebaseMarker(dir, want); err != nil {
		t.Fatal(err)
	}
	got, err := ReadRebaseMarker(dir)
	if err != nil || !reflect.DeepEqual(got, &want) {
		t.Fatalf("got %+v, %v; want %+v", got, err, want)
	}
	if m, err := ReadMergeMarker(dir); err != nil || m != nil {
		t.Errorf("ReadMergeMarker = %v, %v; want nil", m, err)
	}
	if o, err := OrphanMergeLock(dir); err != nil || o == nil {
		t.Errorf("OrphanMergeLock = %v, %v; want the lock owner", o, err)
	}
	if err := ClearMerge(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, rebaseMarkerFile)); err != nil {
		t.Errorf("ClearMerge removed the rebase marker: %v", err)
	}
	if rebasing, _ := RebaseInProgress(dir); !rebasing {
		t.Error("RebaseInProgress = false with a marker")
	}
	if err := ClearRebaseMarker(dir); err != nil {
		t.Fatal(err)
	}
	if rebasing, _ := RebaseInProgress(dir); rebasing {
		t.Error("RebaseInProgress = true after clearing")
	}
}

func TestMergeDeferCap_IsSeventyMinutes(t *testing.T) {
	if MergeDeferCap != 70*time.Minute {
		t.Errorf("MergeDeferCap = %v, want 70m", MergeDeferCap)
	}
}

func fakeWait(cap time.Duration, onSleep func(slept time.Duration)) RebaseLockWait {
	var slept time.Duration
	return RebaseLockWait{Cap: cap, Poll: time.Minute, Sleep: func(d time.Duration) {
		slept += d
		if onSleep != nil {
			onSleep(slept)
		}
	}}
}

func TestAcquireForRebase_WaitsForReleaseThenHoldsTheLock(t *testing.T) {
	dir := t.TempDir()
	if err := AcquireMergeLockFor(dir, "e", "01"); err != nil { // our own pid: alive
		t.Fatal(err)
	}
	w := fakeWait(MergeDeferCap, func(slept time.Duration) {
		if slept == 3*time.Minute {
			if err := ReleaseMergeLock(dir); err != nil {
				t.Error(err)
			}
		}
	})
	if err := AcquireForRebase(dir, "e", w); err != nil {
		t.Fatal(err)
	}
	if err := AcquireMergeLock(dir); !errors.Is(err, ErrMergeLocked) {
		t.Errorf("second acquire = %v, want ErrMergeLocked (rebase holds it)", err)
	}
	if o, _ := ReadMergeLock(dir); o == nil || o.Ticket != "" || o.Epic != "e" {
		t.Errorf("owner = %+v, want epic e and no ticket", o)
	}
}

func TestAcquireForRebase_TimesOutOnALiveOwner(t *testing.T) {
	dir := t.TempDir()
	if err := AcquireMergeLockFor(dir, "e", "01"); err != nil {
		t.Fatal(err)
	}
	err := AcquireForRebase(dir, "e", fakeWait(5*time.Minute, nil))
	if !errors.Is(err, ErrRebaseLockTimeout) || !strings.Contains(err.Error(), "Timed out waiting for a ticket merge") {
		t.Fatalf("err = %v, want the timeout", err)
	}
	if o, _ := ReadMergeLock(dir); o == nil || o.Ticket != "01" {
		t.Errorf("the live owner's lock was touched: %+v", o)
	}
}

func TestAcquireForRebase_ClearsADeadOwnersLockAtOnce(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, mergeLockFile), []byte(`{"pid":2147483646,"epic":"e","ticket":"01"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	w := fakeWait(MergeDeferCap, func(time.Duration) { t.Error("slept on a dead owner's lock") })
	if err := AcquireForRebase(dir, "e", w); err != nil {
		t.Fatal(err)
	}
	if o, _ := ReadMergeLock(dir); o == nil || o.Ticket != "" || !o.Alive() {
		t.Errorf("owner = %+v, want ours", o)
	}
}
