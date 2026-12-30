package checklock

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAcquireFullLock_OpensReadOnlyLockFiles(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root opens read-only files for writing")
	}
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, checkWaitingDir), 0o755); err != nil {
		t.Fatal(err)
	}
	names := append([]string{checkLockName, checkIntentName}, sharedSlotNames[:]...)
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o444); err != nil {
			t.Fatal(err)
		}
	}
	mustAcquire(t, dir, LockExclusive).Release()
	// Two shared holders at once lock both slot files.
	first, second := mustAcquire(t, dir, LockShared), mustAcquire(t, dir, LockShared)
	first.Release()
	second.Release()
	for _, name := range names {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil || info.Mode().Perm() != 0o444 {
			t.Errorf("%s = %v, %v; want mode 0444 kept", name, info, err)
		}
	}
}

func TestAcquireFullLock_CreatesMissingLockFiles(t *testing.T) {
	dir := t.TempDir()
	mustAcquire(t, dir, LockExclusive).Release()
	for _, name := range []string{checkLockName, checkIntentName} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("%s not created: %v", name, err)
		}
	}
}

func TestEnsureFullLockFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	for range 2 {
		if err := EnsureFullLockFiles(dir); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{checkLockName, checkIntentName, checkWaitingDir, "check-waiting/slot-0", "check-waiting/slot-1"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("%s missing: %v", name, err)
		}
	}
	if WaitingDir(dir) != filepath.Join(dir, checkWaitingDir) {
		t.Errorf("WaitingDir = %s", WaitingDir(dir))
	}
}
