package ticketsdraft

import (
	"context"
	"errors"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/lspcalls"
)

// errEmptyResult is the "error" of a call that succeeded with no references.
var errEmptyResult = errors.New("empty result")

// logGoplsCall appends one line to the log. It is best-effort: a failure to
// write never reaches the command.
func (f *callerFinder) logGoplsCall(sub, position string, start time.Time, err error) {
	f.logLSPCall("gopls", sub, position, start, err)
}

// logLSPCall is logGoplsCall for any language server: tool is "gopls",
// "tsc-lsp" or "pyrefly-lsp", sub the gopls subcommand or the LSP method.
func (f *callerFinder) logLSPCall(tool, sub, position string, start time.Time, err error) {
	call := lspcalls.Record{
		Time: start.UTC(), Tool: tool, Subcommand: sub, Position: position,
		DurationMS: time.Since(start).Milliseconds(), Status: lspcalls.StatusOK,
		Cwd: f.root, Commit: f.commit, Epic: f.epic,
	}
	if err != nil {
		call.Status, call.Error, call.FallbackRg = lspcalls.StatusError, err.Error(), true
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			call.Status = lspcalls.StatusTimeout
		case errors.Is(err, errEmptyResult):
			call.Status = lspcalls.StatusEmpty
		}
	}
	state, err := config.DirsFrom(f.env).StateDir()
	if err != nil {
		return
	}
	lspcalls.Append(state, call)
}
