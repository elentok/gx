package devbuild

import (
	"errors"
	"net/http"
	"time"

	"github.com/elentok/gx/server/lifecycle"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
)

// Routes is the Dev build read, start and cancel, on the web and the CLI socket.
func Routes(builder func() *Builder) []wire.Route {
	return []wire.Route{
		{Pattern: "GET /v1/dev-build", Web: wire.WebRead, Handler: func(w http.ResponseWriter, r *http.Request) {
			b := builder()
			// The target first: its check takes time, and the state must be fresh.
			// A state-only read skips it, and leaves the target fields empty.
			var target Target
			if !r.URL.Query().Has(ops.DevBuildStateOnlyParam) {
				target = b.Target()
			}
			wire.WriteJSON(w, status(b.Snapshot(), target))
		}},
		{Pattern: "POST /v1/dev-build/start", Web: wire.WebWrite, Handler: func(w http.ResponseWriter, _ *http.Request) {
			res, err := startResult(builder().Start())
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			wire.WriteJSON(w, res)
		}},
		{Pattern: "POST /v1/dev-build/cancel", Web: wire.WebWrite, Handler: func(w http.ResponseWriter, _ *http.Request) {
			res, err := cancelResult(builder().Cancel())
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			wire.WriteJSON(w, res)
		}},
	}
}

// cancelResult turns Cancel's refusal into a result.
func cancelResult(err error) (ops.DevBuildCancelResult, error) {
	if errors.Is(err, ErrNoBuild) {
		return ops.DevBuildCancelResult{Refused: true, Reason: ops.ReasonDevBuildNone, Message: "no Dev build is running"}, nil
	}
	return ops.DevBuildCancelResult{}, err
}

// startResult turns Start's refusals into results.
func startResult(err error) (ops.DevBuildStartResult, error) {
	refused := func(reason, message string) (ops.DevBuildStartResult, error) {
		return ops.DevBuildStartResult{Refused: true, Reason: reason, Message: message}, nil
	}
	if off, ok := errors.AsType[*OffError](err); ok {
		return refused(off.Code, off.Reason)
	}
	switch {
	case errors.Is(err, ErrNoCheckout):
		return refused(ops.ReasonDevBuildNoCheckout, "gx has no Dev checkout")
	case errors.Is(err, ErrRunning):
		return refused(ops.ReasonDevBuildRunning, "a Dev build is already running")
	case errors.Is(err, lifecycle.ErrRestartInProgress):
		return refused(ops.ReasonRestartInProgress, "a restart is under way")
	}
	return ops.DevBuildStartResult{}, err
}

func status(s Snapshot, t Target) ops.DevBuildStatus {
	st := ops.DevBuildStatus{
		State: ops.DevBuildState(s.State), BuildID: s.ID, Checkout: s.Checkout,
		ExitCode: s.ExitCode, Reason: s.Reason, LogPath: s.LogPath, Output: s.Output,
		InstallTarget: t.InstallTarget, RestartBinary: t.RestartBinary,
		OffCode: t.Off.Code, OffReason: t.Off.Reason,
	}
	if s.State != StateIdle {
		st.DurationMs = millis(s.Duration)
	}
	if s.EndedAgo != nil {
		st.EndedAgoMs = millis(*s.EndedAgo)
	}
	return st
}

func millis(d time.Duration) *int64 {
	ms := d.Milliseconds()
	return &ms
}
