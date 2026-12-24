// Package forkprogress decides whether a fork add moves a chain of fork
// children forward: a link counts as progress only when the parent checked at
// least one mock state it inherited.
package forkprogress

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// Heading is the child section gx writes to record what the next add needs.
const Heading = "Fork progress"

// RecoveryHeading is the section of a fork body that allows one no-progress link.
const RecoveryHeading = "Recovery plan"

// Options of the fork-chain question (a gx-question block with `fork: chain`).
const (
	OptionApprove = "approve"
	OptionRemove  = "remove"
	OptionTarget  = "target"
	OptionReach   = "reach"
)

// Marker is what a child records for the next add.
type Marker struct {
	// Inherited holds the "<file>|<state>" keys the child got from its parent.
	Inherited []string
	// NoProgress is how many links in a row checked nothing.
	NoProgress int
	// Answer is the seq of the last fork-chain question whose answer an add used.
	Answer int
	// Linked is when the child was made.
	Linked time.Time
	// OpenDifferences marks the one follow-on of a chain that was added for the
	// parent's open differences; it may finish with no commits.
	OpenDifferences bool
}

// Input is everything one fork add judges.
type Input struct {
	// Parent is the marker of the ticket being forked: no Inherited means the
	// add is the first link of a chain.
	Parent Marker
	// Unsettled holds the parent's states that are still unchecked now.
	Unsettled []string
	// Body is the fork body.
	Body string
	// Events is the parent's log, where the Person answers.
	Events []ticketlog.LogEvent
}

const askHint = "run `gx tickets ask` with a gx-question block that holds `fork: chain` and the options " +
	OptionApprove + " (approve a named difference), " + OptionRemove + " (remove a unit), " +
	OptionTarget + " (name another open ticket) and " + OptionReach + " (say how to reach the state)"

// Check returns the marker for the child (without Inherited and Linked, which
// the caller sets) or the refusal text.
func Check(in Input) (Marker, error) {
	next := Marker{NoProgress: in.Parent.NoProgress, Answer: in.Parent.Answer}
	if len(in.Parent.Inherited) == 0 {
		return Marker{}, nil
	}
	resets, reach := answers(in)
	if len(resets) > 0 {
		next.NoProgress, next.Answer = 0, resets[len(resets)-1]
		return next, nil
	}
	for _, s := range in.Parent.Inherited {
		if !slices.Contains(in.Unsettled, s) {
			next.NoProgress = 0
			return next, nil
		}
	}
	if in.Parent.NoProgress == 0 {
		if strings.TrimSpace(schema.Section(in.Body, RecoveryHeading)) == "" {
			return Marker{}, errors.New("the parent checked none of the mock states it inherited: add a non-empty `## " +
				RecoveryHeading + "` section to the fork body (why the parent checked nothing, what the child does first)")
		}
		next.NoProgress = 1
		return next, nil
	}
	if len(reach) == 0 {
		return Marker{}, errors.New("a second link in a row checked no inherited mock state: " + askHint)
	}
	next.NoProgress++
	next.Answer = reach[0]
	return next, nil
}

// answers returns the seqs of the unused fork-chain questions the Person
// answered since the last link: resets (approve, remove, target; web only) and
// reach answers (web or tui). A cli answer never counts.
func answers(in Input) (resets, reach []int) {
	for _, r := range ticketlog.Rounds(in.Events) {
		if r.End == nil || r.End.Type != ticketlog.EventPauseAnswer || r.End.Huh || r.Question.Seq <= in.Parent.Answer {
			continue
		}
		if !ticketlog.QuestionOfEvent(r.Question).Fork || r.End.TS.Before(in.Parent.Linked) {
			continue
		}
		web := r.End.Source == ticketlog.SourceWeb
		switch r.End.Choice {
		case OptionApprove, OptionRemove, OptionTarget:
			if web {
				resets = append(resets, r.Question.Seq)
			}
		case OptionReach:
			if web || r.End.Source == ticketlog.SourceTUI {
				reach = append(reach, r.Question.Seq)
			}
		}
	}
	return resets, reach
}

// Section is the "## Fork progress" text for m.
func Section(m Marker) string {
	var b strings.Builder
	for _, s := range m.Inherited {
		fmt.Fprintf(&b, "- inherited: %s\n", s)
	}
	fmt.Fprintf(&b, "- no-progress: %d\n- answer: %d\n- linked: %s\n", m.NoProgress, m.Answer, m.Linked.UTC().Format(time.RFC3339))
	if m.OpenDifferences {
		b.WriteString("- open-differences: true\n")
	}
	return b.String()
}

// Parse reads the marker of a ticket body; a body without one gives the zero Marker.
func Parse(body string) Marker {
	var m Marker
	for line := range strings.Lines(schema.Section(body, Heading)) {
		key, val, ok := strings.Cut(strings.TrimPrefix(strings.TrimSpace(line), "- "), ": ")
		if !ok {
			continue
		}
		switch key {
		case "inherited":
			m.Inherited = append(m.Inherited, val)
		case "no-progress":
			m.NoProgress, _ = strconv.Atoi(val)
		case "answer":
			m.Answer, _ = strconv.Atoi(val)
		case "linked":
			m.Linked, _ = time.Parse(time.RFC3339, val)
		case "open-differences":
			m.OpenDifferences = val == "true"
		}
	}
	return m
}
