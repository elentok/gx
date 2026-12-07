package brief

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const Retention = 14 * 24 * time.Hour

// LockFile takes an exclusive lock on the file at path, creating it, until
// unlock is called.
func LockFile(path string) (unlock func(), err error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()
		return nil, err
	}
	return func() { f.Close() }, nil
}

// sweep removes logs and index files older than Retention. Errors are
// ignored: a failed sweep must never fail a run.
func sweep(logDir string, now time.Time) {
	cutoff := now.Add(-Retention)
	entries, err := os.ReadDir(logDir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() || !(strings.HasSuffix(e.Name(), ".log") || strings.HasSuffix(e.Name(), ".json")) {
			continue
		}
		if info, err := e.Info(); err == nil && info.ModTime().Before(cutoff) {
			_ = os.Remove(filepath.Join(logDir, e.Name()))
		}
	}
	sweepIndex(logDir, cutoff)
}
