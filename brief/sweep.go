package brief

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Retention is how long logs and index lines are kept.
const Retention = 14 * 24 * time.Hour

const indexName = "index.jsonl"

// lockIndex takes an exclusive lock that appenders and the sweep share, so a
// rewrite never drops a line appended while it runs.
func lockIndex(logDir string) (unlock func(), err error) {
	return LockFile(filepath.Join(logDir, indexName+".lock"))
}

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

// sweep removes logs and index lines older than Retention. Errors are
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

func sweepIndex(logDir string, cutoff time.Time) {
	unlock, err := lockIndex(logDir)
	if err != nil {
		return
	}
	defer unlock()

	path := filepath.Join(logDir, indexName)
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var kept bytes.Buffer
	dropped := false
	// No bufio.Scanner: its line cap would cut off the rest of the index.
	for line := range bytes.Lines(data) {
		var e indexEntry
		if json.Unmarshal(line, &e) == nil {
			if t, err := time.Parse(time.RFC3339, e.Time); err == nil && t.Before(cutoff) {
				dropped = true
				continue
			}
		}
		kept.Write(line)
		// An unterminated last line would swallow the next append.
		if !bytes.HasSuffix(line, []byte("\n")) {
			kept.WriteByte('\n')
		}
	}
	if !dropped {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, kept.Bytes(), 0o644); err != nil {
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
	}
}
