// Package progress keeps a chat's Progress list.
package progress

import (
	"slices"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/harness"
	wireprogress "github.com/elentok/gx/server/wire/progress"
)

// Advance returns list with the step called name started. ok is false, and
// list is unchanged, when no step has that name. A detail belongs to the state
// it came with, so it goes when the state does.
func Advance(list wireprogress.ProgressList, name, detail string) (wireprogress.ProgressList, bool) {
	at := named(list, name)
	if at < 0 {
		return list, false
	}
	list.Steps = slices.Clone(list.Steps)
	for i := range list.Steps {
		step := &list.Steps[i]
		state := wireprogress.ProgressStateTodo
		if i < at {
			state = wireprogress.ProgressStateDone
			if step.State == wireprogress.ProgressStateSkipped {
				state = wireprogress.ProgressStateSkipped
			}
		}
		if i == at {
			step.State, step.Detail = wireprogress.ProgressStateCurrent, detail
		} else if step.State != state {
			step.State, step.Detail = state, ""
		}
	}
	list.Finished = false
	return list, true
}

// Skip marks the step called name skipped. ok is false, and list is unchanged,
// when no step has that name.
func Skip(list wireprogress.ProgressList, name string) (wireprogress.ProgressList, bool) {
	at := named(list, name)
	if at < 0 {
		return list, false
	}
	list.Steps = slices.Clone(list.Steps)
	list.Steps[at].State, list.Steps[at].Detail = wireprogress.ProgressStateSkipped, ""
	return list, true
}

// Stop marks the step the agent stopped at: the one already stopped or current,
// else the first to do, else the last. list has at least one step.
func Stop(list wireprogress.ProgressList, reason string) wireprogress.ProgressList {
	at := len(list.Steps) - 1
	for _, state := range []wireprogress.ProgressState{
		wireprogress.ProgressStateStopped, wireprogress.ProgressStateCurrent, wireprogress.ProgressStateTodo,
	} {
		if i := slices.IndexFunc(list.Steps, func(s wireprogress.ProgressItem) bool { return s.State == state }); i >= 0 {
			at = i
			break
		}
	}
	list.Steps = slices.Clone(list.Steps)
	list.Steps[at].State, list.Steps[at].Detail = wireprogress.ProgressStateStopped, reason
	return list
}

// Finish makes every step that is not skipped done.
func Finish(list wireprogress.ProgressList) wireprogress.ProgressList {
	list.Steps = slices.Clone(list.Steps)
	for i := range list.Steps {
		step := &list.Steps[i]
		if step.State != wireprogress.ProgressStateSkipped {
			step.State = wireprogress.ProgressStateDone
		}
		step.Detail = ""
	}
	list.Finished = true
	return list
}

func named(list wireprogress.ProgressList, name string) int {
	return slices.IndexFunc(list.Steps, func(s wireprogress.ProgressItem) bool { return s.Name == name })
}

// ClearedBy reports whether a conversation that started in a harness for source
// takes list off the chat. It goes by why the conversation started, never by its
// id having changed: resume and compaction may change the id too. The declaring
// conversation's own event is late or repeated, so it removes nothing.
func ClearedBy(list wireprogress.ProgressList, kind agentrunner.Kind, source, conversationID string) bool {
	if list.ConversationID != "" && list.ConversationID == conversationID {
		return false
	}
	switch kind {
	case harness.Claude:
		return source == "clear"
	case harness.Codex:
		// Codex reports a /new chat as a startup.
		return source == "clear" || source == "startup"
	}
	return false
}

// unfinished reports whether a new list may only replace list on request.
func unfinished(list wireprogress.ProgressList) bool {
	return !list.Finished && !slices.ContainsFunc(list.Steps, func(s wireprogress.ProgressItem) bool {
		return s.State == wireprogress.ProgressStateStopped
	})
}
