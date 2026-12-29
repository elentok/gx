package schema

import (
	"slices"
	"strings"

	"github.com/elentok/gx/events"
)

// Enums lists every closed value set of the ticket schema, sorted, keyed by
// the frontmatter field. The migration schema guard snapshots it: a change here
// needs a new migration step (see the migrations package).
func Enums() map[string][]string {
	out := map[string][]string{
		"status":            keys(validStatuses),
		"type":              keys(validTypes),
		"iteration_status":  keys(validIterationStatuses),
		"category":          {string(CategoryBug), string(CategoryIdea)},
		"pause_reason":      keys(pauseClasses),
		"pause_kind":        events.KindNames(),
		"judge_state":       keys(validJudgeStates),
		"judge_result":      keys(validJudgeResults),
		"urgent_mark.state": keys(validUrgentStates),
		"urgent_mark.by":    keys(validUrgentSetters),
	}
	return out
}

func keys[K ~string, V any](m map[K]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, string(k))
	}
	slices.Sort(out)
	return out
}

// UrgentState is what a follow-up's urgent mark says. The empty value is
// "never marked". Off reads as normal for ordering like never marked, but an
// agent may not turn the mark on again.
type UrgentState string

const (
	UrgentStateUrgent UrgentState = "urgent"
	// UrgentStateOff is the Person's turned-off mark. Only the Person records
	// it, so it holds no setter or reason.
	UrgentStateOff UrgentState = "off"
)

var validUrgentStates = map[UrgentState]bool{
	UrgentStateUrgent: true,
	UrgentStateOff:    true,
}

// Valid accepts the empty state, which is never marked.
func (s UrgentState) Valid() bool { return s == "" || validUrgentStates[s] }

// UrgentSetter is who set an urgent mark.
type UrgentSetter string

const (
	UrgentByAgent  UrgentSetter = "agent"
	UrgentByPerson UrgentSetter = "person"
)

var validUrgentSetters = map[UrgentSetter]bool{
	UrgentByAgent:  true,
	UrgentByPerson: true,
}

// Valid accepts the empty setter, which a state other than urgent holds.
func (s UrgentSetter) Valid() bool { return s == "" || validUrgentSetters[s] }

// UrgentMark is a follow-up's whole urgent mark; the zero value is never
// marked. Replace it with one of the constructors, never field by field, so no
// earlier agent reason stays behind.
type UrgentMark struct {
	State  UrgentState  `yaml:"state,omitempty"`
	By     UrgentSetter `yaml:"by,omitempty"`
	Reason string       `yaml:"reason,omitempty"`
}

// NewAgentUrgentMark is an agent's mark with reason trimmed, or the zero mark
// and false when the reason is blank.
func NewAgentUrgentMark(reason string) (UrgentMark, bool) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return UrgentMark{}, false
	}
	return UrgentMark{State: UrgentStateUrgent, By: UrgentByAgent, Reason: reason}, true
}

// AgentUrgentMark is NewAgentUrgentMark for the fixed reasons of tests and
// fixture seeds: it panics on a blank one. Product code does not call it.
func AgentUrgentMark(reason string) UrgentMark {
	mark, ok := NewAgentUrgentMark(reason)
	if !ok {
		panic("an agent's urgent mark needs a reason")
	}
	return mark
}

// CompareUrgent sorts urgent first.
func CompareUrgent(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return -1
	}
	return 1
}

// PersonUrgentMark is the Person's mark.
func PersonUrgentMark() UrgentMark {
	return UrgentMark{State: UrgentStateUrgent, By: UrgentByPerson}
}

// PersonOffMark is the mark the Person turned off.
func PersonOffMark() UrgentMark { return UrgentMark{State: UrgentStateOff} }

// Urgent reports whether the follow-up is marked urgent now.
func (t Ticket) Urgent() bool { return t.UrgentMark.State == UrgentStateUrgent }

// UrgentOffByPerson reports whether the Person turned the mark off.
func (t Ticket) UrgentOffByPerson() bool { return t.UrgentMark.State == UrgentStateOff }

// UrgentSetBy is who set the current urgent mark, empty when not urgent.
func (t Ticket) UrgentSetBy() UrgentSetter {
	if !t.Urgent() {
		return ""
	}
	return t.UrgentMark.By
}

// UrgentReason is the agent's reason for the current urgent mark, empty when
// there is none.
func (t Ticket) UrgentReason() string {
	if !t.Urgent() {
		return ""
	}
	return t.UrgentMark.Reason
}
