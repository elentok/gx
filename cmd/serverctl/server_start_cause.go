package serverctl

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
)

// startError is msg with the cause after sep. pointToLogs keeps the pointer to
// the log when there is no cause to name.
func startError(msg, sep, cause string, pointToLogs bool) error {
	if cause != "" {
		msg += sep + cause
	}
	if cause != "" || pointToLogs {
		msg += ", see gx server logs"
	}
	return errors.New(msg)
}

func isClosed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

// fileSize is 0 for a file that cannot be read.
func fileSize(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

// startFailureCause is the last error logged after offset, else the last line
// logged after it, else empty.
func startFailureCause(logPath string, offset int64) string {
	f, err := os.Open(logPath)
	if err != nil {
		return ""
	}
	defer f.Close()
	// A shorter file was rotated since offset was read, so all of it is new.
	if fileSize(logPath) < offset {
		offset = 0
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return ""
	}
	added, err := io.ReadAll(f)
	if err != nil {
		return ""
	}
	var cause, last string
	for line := range strings.Lines(string(added)) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		last = line
		var rec struct{ Level, Msg, Err string }
		if json.Unmarshal([]byte(line), &rec) != nil || rec.Level != "ERROR" {
			continue
		}
		cause = rec.Err
		if cause == "" {
			cause = rec.Msg
		}
	}
	if cause == "" {
		return last
	}
	return cause
}
