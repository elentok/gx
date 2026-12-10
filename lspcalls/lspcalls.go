// Package lspcalls is the log of language-server calls (gopls, the TypeScript
// server, pyrefly) that `gx tickets draft` and its verbs append to, and that
// `gx evolve inputs` digests.
package lspcalls

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/elentok/gx/server/lifecycle"
)

// FileName is the log's name under the logs directory of gx's state dir
// (~/.local/state/gx/logs).
const FileName = "lsp-calls.jsonl"

// Status values of a Record.
const (
	StatusOK      = "ok"
	StatusError   = "error"
	StatusTimeout = "timeout"
	// StatusEmpty is a call that succeeded with no references; rg answered
	// instead.
	StatusEmpty = "empty"
)

// Record is one line of the log: when the call started, what ran, for how
// long, how it ended, and whether the answer then came from rg.
type Record struct {
	Time       time.Time `json:"time"`
	Tool       string    `json:"tool"`
	Subcommand string    `json:"subcommand"`
	Position   string    `json:"position"`
	DurationMS int64     `json:"duration_ms"`
	Status     string    `json:"status"`
	Error      string    `json:"error,omitempty"`
	FallbackRg bool      `json:"fallback_rg"`
	Cwd        string    `json:"cwd"`
	Commit     string    `json:"commit"`
	// Epic is the project:epic address the command ran for: the Design (map
	// epic) for a Design's drafts. Records written before it existed have none.
	Epic string `json:"epic,omitempty"`
}

// Path is the log file under stateDir.
func Path(stateDir string) string { return filepath.Join(stateDir, "logs", FileName) }

// The log rotates like the server log (lifecycle.RotatingFile): past MaxBytes
// the live file moves to .1, .1 to .2, and the oldest is dropped, so at most
// MaxFiles files (about 15 MB) exist.
const (
	MaxBytes = 5 << 20
	MaxFiles = 3
)

// Append writes r as one line. It is best-effort: any failure is dropped, so a
// log problem never fails the command that made the call.
func Append(stateDir string, r Record) {
	line, err := json.Marshal(r)
	if err != nil {
		return
	}
	appendLine(Path(stateDir), append(line, '\n'), MaxBytes, MaxFiles)
}

// appendLine appends line to path under an exclusive lock on path.lock, so two
// gx processes never rotate at once or interleave a line. Without the lock it
// still appends. When rotation fails (a rename error), it appends to the live
// file unrotated rather than lose the line.
func appendLine(path string, line []byte, maxBytes int64, maxFiles int) {
	if os.MkdirAll(filepath.Dir(path), 0o755) != nil {
		return
	}
	if lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o644); err == nil {
		defer lock.Close()
		if syscall.Flock(int(lock.Fd()), syscall.LOCK_EX) == nil {
			defer func() { _ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN) }()
		}
	}
	if f, err := lifecycle.OpenRotatingFile(path, maxBytes, maxFiles); err == nil {
		_, werr := f.Write(line)
		_ = f.Close()
		if werr == nil {
			return
		}
	}
	out, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer out.Close()
	_, _ = out.Write(line)
}

// Read returns every record of the log, rotated files first (oldest first), and
// how many lines were not valid records. An unreadable rotated file is
// skipped. It is an error the caller can test with os.IsNotExist when no log
// file exists at all.
func Read(stateDir string) (records []Record, bad int, err error) {
	path := Path(stateDir)
	found := false
	for i := MaxFiles - 1; i >= 0; i-- {
		name := path
		if i > 0 {
			name = fmt.Sprintf("%s.%d", path, i)
		}
		recs, b, rerr := readFile(name)
		switch {
		case os.IsNotExist(rerr):
			continue
		case rerr != nil && i > 0:
			found = true
			continue
		case rerr != nil:
			return nil, 0, rerr
		}
		found = true
		records, bad = append(records, recs...), bad+b
	}
	if !found {
		return nil, 0, &os.PathError{Op: "open", Path: path, Err: os.ErrNotExist}
	}
	return records, bad, nil
}

func readFile(name string) (records []Record, bad int, err error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		var r Record
		if json.Unmarshal(sc.Bytes(), &r) != nil || r.Time.IsZero() {
			bad++
			continue
		}
		records = append(records, r)
	}
	return records, bad, sc.Err()
}
