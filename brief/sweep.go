package brief

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

const Retention = 14 * 24 * time.Hour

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
