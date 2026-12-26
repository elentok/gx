package brief

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const Retention = 14 * 24 * time.Hour

// LockFile creates and exclusively locks the file at path until unlock.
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

// Sweep removes logs and index files past Retention, ignoring errors.
func Sweep(logDir string, now time.Time) {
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
