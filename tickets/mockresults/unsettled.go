package mockresults

import (
	"fmt"
	"strings"
	"time"

	"github.com/elentok/gx/tickets/forkprogress"
	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/schema"
)

// Unsettled returns the refusal text for a finish while a listed state is not
// checked, or "" when every state is checked or the ticket is exempt (no
// listed states, or a project without testutil/gxfixture in its trunk tree).
// worktree "" means the ticket never got a worktree, so nothing can be fresh.
// A non-empty premiseRejected sends the Agent to the Person instead of to
// `mock add`. Only the "## Mock results" lines count, never summary text.
func Unsettled(projectDir, addr, body, worktree, premiseRejected string, approved ApprovedFunc, removed RemovedFunc) string {
	units, errMsg := unsettledUnits(projectDir, addr, body, worktree, approved, removed)
	if errMsg != "" {
		return errMsg
	}
	var lines []string
	for _, u := range units {
		line := fmt.Sprintf("- %s %s %spx part %s: %s", u.File, u.State, u.Width, u.Part, u.reason)
		if premiseRejected == "" && u.Command != "" {
			line += "\n  run: " + u.Command
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return ""
	}
	msg := "these mock states are not checked:\n" + strings.Join(lines, "\n")
	if premiseRejected != "" {
		return msg + "\nthe finish reports a rejected premise: ask the Person in one question with `gx tickets ask`, naming each unit above, that removes the units or names a target ticket"
	}
	var states []mockmisses.StateKey
	for _, u := range units {
		states = append(states, u.Key())
	}
	if forkprogress.Parse(body).MayHandToReview(states) {
		msg += "\nevery inherited state is still unchecked, a second follow-on in a row that checked none: hand them to the mock review with `" +
			forkprogress.HandToReviewCommand(addr) + "` before any fork"
	}
	return msg + "\nto finish without running these states here, fork a child ticket and hand them over with `gx tickets mock hand-over <this ticket> <child> --mock <file> --state <state>`"
}

// UnsettledCount is how many listed states (distinct mock file and state) have
// an unchecked part, by the rule Unsettled uses. Any failure to judge counts 0.
func UnsettledCount(projectDir, addr, body, worktree string, approved ApprovedFunc, removed RemovedFunc) int {
	units, errMsg := unsettledUnits(projectDir, addr, body, worktree, approved, removed)
	if errMsg != "" {
		return 0
	}
	states := map[mockmisses.StateKey]bool{}
	for _, u := range units {
		states[u.Key()] = true
	}
	return len(states)
}

type unsettledUnit struct {
	UnitStatus
	reason string
}

// unsettledUnits lists the parts that are not checked; errMsg is set when the
// tree cannot be read.
func unsettledUnits(projectDir, addr, body, worktree string, approved ApprovedFunc, removed RemovedFunc) (units []unsettledUnit, errMsg string) {
	if exempt, err := NoFixture(projectDir); err == nil && exempt {
		return nil, ""
	}
	var ids IDs
	if worktree != "" {
		var err error
		if ids, err = CurrentIDs(worktree); err != nil {
			return nil, fmt.Sprintf("cannot read the tree of %s to judge the mock results: %v", worktree, err)
		}
	}
	handed := HandedStates(body)
	for _, s := range Statuses(projectDir, addr, body, ids) {
		if handed[s.Key()] || s.Unreachable {
			continue
		}
		if removed != nil && removed(mockreview.Screen{File: s.File, State: s.State, Width: s.Width}, s.Part) {
			continue
		}
		if reason := reasonUnsettled(s, worktree == "", body, approved); reason != "" {
			units = append(units, unsettledUnit{s, reason})
		}
	}
	return units, ""
}

// HandedPrefix starts the "## Mock results" line "- handed to <addr> | <file> |
// <state>" that marks a state as moved to another ticket, which then owns it.
const HandedPrefix = "- handed to "

// ReviewTarget stands in the place of <addr> on a handed line of a state that
// waits for the mock review.
const ReviewTarget = "mock-review"

// ReviewNotesHeading is the section that holds the notes of those hand-overs.
const ReviewNotesHeading = schema.ReviewNotesHeading

// HandedStates is the set of states body hands away, to another ticket or to the
// mock review.
func HandedStates(body string) map[mockmisses.StateKey]bool {
	return handedStates(body, func(string) bool { return true })
}

// HandedToReview is the part of HandedStates that waits for the mock review.
func HandedToReview(body string) map[mockmisses.StateKey]bool {
	return handedStates(body, func(to string) bool { return to == ReviewTarget })
}

func handedStates(body string, keep func(to string) bool) map[mockmisses.StateKey]bool {
	out := map[mockmisses.StateKey]bool{}
	for line := range strings.Lines(schema.Section(body, Heading)) {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), HandedPrefix); ok {
			if f := strings.Split(rest, " | "); len(f) == 3 && keep(f[0]) {
				out[mockmisses.StateKey{File: f[1], State: strings.TrimSpace(f[2])}] = true
			}
		}
	}
	return out
}

// ReviewNote is the newest note body holds for a hand-over of (file, state) to
// the mock review, and the time of that hand-over. ok is false with none.
func ReviewNote(body, file, state string) (note string, at time.Time, ok bool) {
	var entryAt time.Time
	var listed bool
	var quoted []string
	endEntry := func() {
		if listed && !entryAt.Before(at) {
			note, at, ok = strings.Join(quoted, "\n"), entryAt, true
		}
		listed, quoted = false, nil
	}
	for line := range strings.Lines(schema.Section(body, ReviewNotesHeading)) {
		line = strings.TrimRight(line, "\n")
		if stamp, found := strings.CutPrefix(line, "### "); found {
			endEntry()
			// An unreadable time leaves the zero one, so any dated entry beats it.
			entryAt, _ = time.Parse(time.RFC3339, stamp)
		} else if q, found := strings.CutPrefix(line, ">"); found {
			quoted = append(quoted, strings.TrimPrefix(q, " "))
		} else if line == "- "+file+" | "+state {
			listed = true
		}
	}
	endEntry()
	return note, at, ok
}

// RemovedFunc reports whether the Person removed part from screen, which then
// needs no result. A nil RemovedFunc removes nothing.
type RemovedFunc = func(screen mockreview.Screen, part string) bool

// ApprovedFunc reports whether a backed approval covers one difference of a fail.
type ApprovedFunc = func(body, file, state string, d mockreview.Difference) bool

// UnshowableMark starts the stored note of a terminal result that
// `mock add --unshowable` wrote.
const UnshowableMark = "unshowable: "

// InvalidMockReason starts the reason of a part the mock cannot show.
const InvalidMockReason = "the mock part is "

// PartChecked is the one rule for a checked part: a fresh pass or a fresh fail,
// or a fresh unchecked result for a part the mock cannot show, which no Agent
// can change. The mock review settles a web one. A web fail needs no approval,
// as the mock review shows it. The review leaves terminal states out, so a
// terminal fail counts only when every difference it names is approved, and a
// terminal unshowable part needs UnshowableMark. A nil approved approves
// nothing.
func PartChecked(s UnitStatus, body string, approved ApprovedFunc) bool {
	if s.Freshness != Fresh {
		return false
	}
	if s.Verdict == "fail" && s.Terminal {
		return allApproved(s, body, approved)
	}
	if s.Verdict == "unchecked" {
		mark := InvalidMockReason
		if s.Terminal {
			mark = UnshowableMark
		}
		return strings.HasPrefix(s.Note, mark)
	}
	return s.Verdict == "pass" || s.Verdict == "fail"
}

func allApproved(s UnitStatus, body string, approved ApprovedFunc) bool {
	if approved == nil {
		return false
	}
	for _, d := range Differences(s.Note) {
		if d.Part == "" || !approved(body, s.File, s.State, mockreview.Difference{Part: d.Part, Property: d.Property}) {
			return false
		}
	}
	return true
}

func reasonUnsettled(s UnitStatus, noWorktree bool, body string, approved ApprovedFunc) string {
	switch {
	case noWorktree:
		return "no worktree, so no result can be fresh"
	case s.Freshness == None:
		return "no result"
	case s.Freshness == Stale:
		return "stale result (the sources or the mock changed after it)"
	case PartChecked(s, body, approved):
		return ""
	case s.Verdict == "fail":
		return "unapproved difference"
	}
	return "unchecked"
}
