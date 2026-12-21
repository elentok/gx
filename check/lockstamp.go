package check

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// LockStamp returns an Options.OnLockWait hook that keeps the lock wait state
// in the file at path: "waiting" while blocked, then "held <waited-ms>". Each
// write replaces the file whole. An empty path returns nil.
func LockStamp(path string) func(bool, time.Duration) {
	if path == "" {
		return nil
	}
	return func(waiting bool, waited time.Duration) {
		line := "waiting\n"
		if !waiting {
			line = fmt.Sprintf("held %d\n", waited.Milliseconds())
		}
		tmp := path + ".tmp"
		if os.WriteFile(tmp, []byte(line), 0o644) == nil {
			_ = os.Rename(tmp, path)
		}
	}
}

// ReadLockStamp parses a stamp file. waiting is true while the run is blocked;
// held reports a taken lock with the time waited. A missing, empty or
// unparsable file is neither.
func ReadLockStamp(path string) (waiting, held bool, waited time.Duration) {
	data, err := os.ReadFile(path)
	if err != nil {
		return false, false, 0
	}
	text := strings.TrimSpace(string(data))
	if text == "waiting" {
		return true, false, 0
	}
	ms, ok := strings.CutPrefix(text, "held ")
	n, err := strconv.ParseInt(ms, 10, 64)
	if !ok || err != nil || n < 0 {
		return false, false, 0
	}
	return false, true, time.Duration(n) * time.Millisecond
}
