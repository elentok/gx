package nativerunner

import (
	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner/holder"
)

// watchedStatus maps a harness watcher's status, for a harness with no pid
// status file. Working with a background task stays Working: the server reads
// Background off the holder's watch stream. The session id is the one the
// harness reports, not gx's start id, until the harness reports one.
func watchedStatus(st agentrunner.Status, w holder.WatchedStatus) agentrunner.Status {
	if w.ConversationID != "" {
		st.SessionID = w.ConversationID
	}
	st.Background = w.Status.Background
	switch w.Status.State {
	case harness.Idle:
		st.State = agentrunner.StateIdle
	case harness.Blocked:
		st.State, st.BlockedKind = agentrunner.StateBlocked, string(w.Status.Blocked)
		if w.Status.Blocked == harness.BlockedError {
			st.Error = w.Status.Message
		} else {
			st.BlockedReason = w.Status.Message
		}
	}
	return st
}

// effectiveProgram is the reply's OSC program state, or for a watched harness
// the state its watcher stands for.
func effectiveProgram(resp holder.StatusResponse) string {
	if w := resp.WatchedView(); w != nil {
		return watchedProgram(w.Status)
	}
	return resp.Program
}

// watchedProgram maps a watched harness's status to the OSC state names the
// pid-file paths use: a background terminal alone is idle.
func watchedProgram(st harness.Status) string {
	switch {
	case st.State == harness.Blocked:
		return "blocked"
	case st.State == harness.Working && !st.Background:
		return "working"
	}
	return "idle"
}
