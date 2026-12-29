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

	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/schema"
)

// Heading is the child section gx writes to record what the next add needs.
const Heading = "Fork progress"

// RecoveryHeading is the section of a fork body that allows one no-progress link.
const RecoveryHeading = "Recovery plan"

// Marker is what a child records for the next add.
type Marker struct {
	// Inherited holds the states the child got from its parent.
	Inherited []mockmisses.StateKey
	// NoProgress is how many links in a row checked nothing.
	NoProgress int
	// Linked is when the child was made.
	Linked time.Time
	// OpenDifferences marks the one follow-on of a chain that was added for the
	// parent's open differences; it may finish with no commits.
	OpenDifferences bool
}

// Input is everything one fork add judges.
type Input struct {
	// Addr is the address of the ticket being forked.
	Addr string
	// Parent is the marker of the ticket being forked: no Inherited means the
	// add is the first link of a chain.
	Parent Marker
	// Unsettled holds the parent's states that are still unchecked now.
	Unsettled []mockmisses.StateKey
	// Body is the fork body.
	Body string
}

// Check returns the marker for the child (without Inherited and Linked, which
// the caller sets) or the refusal text.
func Check(in Input) (Marker, error) {
	if len(in.Parent.Inherited) == 0 {
		return Marker{}, nil
	}
	for _, s := range in.Parent.Inherited {
		if !slices.Contains(in.Unsettled, s) {
			return Marker{}, nil
		}
	}
	if in.Parent.MayHandToReview(in.Unsettled) {
		return Marker{}, errors.New("a second link in a row checked no inherited mock state: hand the states to the mock review (`" +
			HandToReviewCommand(in.Addr) + "`), then run the same add")
	}
	if strings.TrimSpace(schema.Section(in.Body, RecoveryHeading)) == "" {
		return Marker{}, errors.New("the parent checked none of the mock states it inherited: add a non-empty `## " +
			RecoveryHeading + "` section to the fork body (why the parent checked nothing, what the child does first)")
	}
	return Marker{NoProgress: 1}, nil
}

// Section is the "## Fork progress" text for m.
func Section(m Marker) string {
	var b strings.Builder
	for _, s := range m.Inherited {
		fmt.Fprintf(&b, "- inherited: %s\n", s)
	}
	fmt.Fprintf(&b, "- no-progress: %d\n- linked: %s\n", m.NoProgress, m.Linked.UTC().Format(time.RFC3339))
	if m.OpenDifferences {
		b.WriteString("- open-differences: true\n")
	}
	return b.String()
}

// MayHandToReview reports whether a ticket with this marker may hand its states
// to the mock review: the chain has a no-progress link, and every state it
// inherited is still unsettled.
func (m Marker) MayHandToReview(unsettled []mockmisses.StateKey) bool {
	return m.NoProgress > 0 && len(m.Inherited) > 0 &&
		!slices.ContainsFunc(m.Inherited, func(s mockmisses.StateKey) bool { return !slices.Contains(unsettled, s) })
}

// HandToReviewCommand is the command that hands the states of the ticket at addr
// to the mock review.
func HandToReviewCommand(addr string) string {
	return "gx tickets mock hand-over " + addr + ` mock-review --note "<text>"`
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
			m.Inherited = append(m.Inherited, mockmisses.ParseStateKey(val))
		case "no-progress":
			m.NoProgress, _ = strconv.Atoi(val)
		case "linked":
			m.Linked, _ = time.Parse(time.RFC3339, val)
		case "open-differences":
			m.OpenDifferences = val == "true"
		}
	}
	return m
}
