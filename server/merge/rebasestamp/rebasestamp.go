// Package rebasestamp writes the rebase fields of an epic.
package rebasestamp

import "github.com/elentok/gx/tickets/epicstamp"

// The epic frontmatter keys of the rebase fields.
const (
	fieldState  = "rebase_state"
	fieldReason = "rebase_reason"
	fieldPush   = "rebase_push"
)

// State sets the rebase state and its reason; an empty state clears both.
func State(epicPath, state, reason string) error {
	if state == "" {
		return epicstamp.ClearEpicFields(epicPath, fieldState, fieldReason)
	}
	return epicstamp.OverwriteEpicFields(epicPath, map[string]any{fieldState: state, fieldReason: reason})
}

// Push sets rebase_push; an empty push clears it.
func Push(epicPath, push string) error {
	if push == "" {
		return epicstamp.ClearEpicFields(epicPath, fieldPush)
	}
	return epicstamp.OverwriteEpicFields(epicPath, map[string]any{fieldPush: push})
}
