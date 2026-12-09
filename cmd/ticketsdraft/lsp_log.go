package ticketsdraft

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/elentok/gx/config"
)

// lspCallLog is the file name, under the logs directory of gx's state dir
// (~/.local/state/gx/logs), that every language-server call (gopls, the
// TypeScript server) of draft, submit and context is appended to as one JSON
// line.
const lspCallLog = "lsp-calls.jsonl"

// errEmptyResult is the "error" of a call that succeeded with no references.
var errEmptyResult = errors.New("empty result")

// lspCall is one line of the log: when the call started, what ran, for how
// long, how it ended, and whether the caller list then came from rg.
type lspCall struct {
	Time       time.Time `json:"time"`
	Tool       string    `json:"tool"`
	Subcommand string    `json:"subcommand"`
	Position   string    `json:"position"`
	DurationMS int64     `json:"duration_ms"`
	// Status is "ok", "error", "timeout" or "empty" (the server answered with no
	// references; rg answered instead).
	Status     string `json:"status"`
	Error      string `json:"error,omitempty"`
	FallbackRg bool   `json:"fallback_rg"`
	Cwd        string `json:"cwd"`
	Commit     string `json:"commit"`
}

// logGoplsCall appends one line to the log. It is best-effort: a failure to
// write never reaches the command.
func (f *callerFinder) logGoplsCall(sub, position string, start time.Time, err error) {
	f.logLSPCall("gopls", sub, position, start, err)
}

// logLSPCall is logGoplsCall for any language server: tool is "gopls" or
// "tsc-lsp", sub the gopls subcommand or the LSP method.
func (f *callerFinder) logLSPCall(tool, sub, position string, start time.Time, err error) {
	call := lspCall{
		Time: start.UTC(), Tool: tool, Subcommand: sub, Position: position,
		DurationMS: time.Since(start).Milliseconds(), Status: "ok",
		Cwd: f.root, Commit: f.commit,
	}
	if err != nil {
		call.Status, call.Error, call.FallbackRg = "error", err.Error(), true
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			call.Status = "timeout"
		case errors.Is(err, errEmptyResult):
			call.Status = "empty"
		}
	}
	line, merr := json.Marshal(call)
	if merr != nil {
		return
	}
	state, serr := config.DirsFrom(f.env).StateDir()
	if serr != nil {
		return
	}
	dir := filepath.Join(state, "logs")
	if os.MkdirAll(dir, 0o755) != nil {
		return
	}
	out, oerr := os.OpenFile(filepath.Join(dir, lspCallLog), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if oerr != nil {
		return
	}
	defer out.Close()
	_, _ = out.Write(append(line, '\n'))
}
