// Package progress holds the wire types of a chat's Progress list and the
// limits the CLI and the server both check. They sit in a package of their own
// because server/wire is at its size limit.
package progress

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// ProgressState is where one step stands.
type ProgressState string

const (
	ProgressStateTodo    ProgressState = "todo"
	ProgressStateCurrent ProgressState = "current"
	ProgressStateDone    ProgressState = "done"
	ProgressStateSkipped ProgressState = "skipped"
	ProgressStateStopped ProgressState = "stopped"
)

// ProgressItem is one step of a list. Detail goes with the step's state.
type ProgressItem struct {
	Name   string        `json:"name"`
	State  ProgressState `json:"state"`
	Detail string        `json:"detail,omitempty"`
}

// ProgressList is a skill's steps and where the agent is in them.
type ProgressList struct {
	Steps    []ProgressItem `json:"steps"`
	Finished bool           `json:"finished,omitempty"`
	// ConversationID is the conversation that declared the list.
	ConversationID string `json:"conversation_id,omitempty"`
	// RunID is the Small task run that records the list; empty for other lists.
	RunID string `json:"run_id,omitempty"`
}

// ProgressStartRequest is the body of `gx agent progress start`.
type ProgressStartRequest struct {
	ID             string   `json:"id"`
	Steps          []string `json:"steps"`
	Replace        bool     `json:"replace,omitempty"`
	ConversationID string   `json:"conversation_id,omitempty"`
	// SmallTask is the delivery of a Small task, one of SmallTaskMerge and
	// SmallTaskPR; empty for any other list.
	SmallTask string `json:"small_task,omitempty"`
}

// The values of ProgressStartRequest.SmallTask.
const (
	SmallTaskMerge = "merge"
	SmallTaskPR    = "pr"
)

// CheckSmallTask refuses a delivery that is no value of --small-task.
func CheckSmallTask(delivery string) error {
	if delivery != SmallTaskMerge && delivery != SmallTaskPR {
		return fmt.Errorf("--small-task is %s or %s, not %q", SmallTaskMerge, SmallTaskPR, delivery)
	}
	return nil
}

// ProgressStepRequest is the body of `gx agent progress step`.
type ProgressStepRequest struct {
	ID     string `json:"id"`
	Step   string `json:"step"`
	Detail string `json:"detail,omitempty"`
}

// ProgressSkipRequest is the body of `gx agent progress skip`.
type ProgressSkipRequest struct {
	ID   string `json:"id"`
	Step string `json:"step"`
}

// ProgressStopRequest is the body of `gx agent progress stop`.
type ProgressStopRequest struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// SessionStartRequest is the body of `gx agent session-start`: the chat and what
// its harness's SessionStart hook said.
type SessionStartRequest struct {
	ID             string `json:"id"`
	ConversationID string `json:"conversation_id,omitempty"`
	Source         string `json:"source,omitempty"`
}

// ReasonProgressNone refuses a report on a chat that declared no list.
const ReasonProgressNone = "no-step-list"

// ReasonProgressFinished refuses a stop of a finished list.
const ReasonProgressFinished = "step-list-finished"

const (
	maxSteps  = 12
	maxName   = 40
	maxDetail = 120
)

// CheckNames refuses a list of step names that breaks a limit.
func CheckNames(names []string) error {
	if len(names) < 1 || len(names) > maxSteps {
		return fmt.Errorf("a list has 1 to %d steps, not %d", maxSteps, len(names))
	}
	seen := map[string]bool{}
	for _, name := range names {
		if n := utf8.RuneCountInString(name); n < 1 || n > maxName {
			return fmt.Errorf("a step name has 1 to %d characters: %q has %d", maxName, name, n)
		}
		if seen[name] {
			return fmt.Errorf("no two step names are the same: %q is named twice", name)
		}
		seen[name] = true
	}
	return nil
}

// CheckDetail refuses a detail that breaks a limit.
func CheckDetail(detail string) error { return checkLine("detail", detail) }

// CheckReason refuses a stop reason that is empty or breaks a limit.
func CheckReason(reason string) error {
	if reason == "" {
		return errors.New("a reason is not empty")
	}
	return checkLine("reason", reason)
}

func checkLine(what, text string) error {
	if strings.ContainsAny(text, "\r\n") {
		return fmt.Errorf("a %s is one line", what)
	}
	if n := utf8.RuneCountInString(text); n > maxDetail {
		return fmt.Errorf("a %s has at most %d characters, not %d", what, maxDetail, n)
	}
	return nil
}
