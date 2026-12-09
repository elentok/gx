// Package lspcalls is the log of language-server calls (gopls, the TypeScript
// server) that `gx tickets draft` and its verbs append to, and that
// `gx evolve inputs` digests.
package lspcalls

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"time"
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

// Append writes r as one line. It is best-effort: any failure is dropped, so a
// log problem never fails the command that made the call.
func Append(stateDir string, r Record) {
	line, err := json.Marshal(r)
	if err != nil {
		return
	}
	path := Path(stateDir)
	if os.MkdirAll(filepath.Dir(path), 0o755) != nil {
		return
	}
	out, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer out.Close()
	_, _ = out.Write(append(line, '\n'))
}

// Read returns every record of the log and how many lines were not valid
// records. A missing file is an error the caller can test with os.IsNotExist.
func Read(stateDir string) (records []Record, bad int, err error) {
	f, err := os.Open(Path(stateDir))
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
