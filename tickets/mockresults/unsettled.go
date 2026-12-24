package mockresults

import (
	"fmt"
	"strings"

	"github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/schema"
)

// Unsettled returns the refusal text for a finish while a listed state is not
// checked, or "" when every state is checked or the ticket is exempt (no
// listed states, or a project without testutil/gxfixture in its trunk tree).
// worktree "" means the ticket never got a worktree, so nothing can be fresh.
// A non-empty premiseRejected sends the Agent to the Person instead of to
// `mock add`. Only the "## Mock results" lines count, never summary text.
func Unsettled(projectDir, addr, body, worktree, premiseRejected string, approved ApprovedFunc) string {
	units, errMsg := unsettledUnits(projectDir, addr, body, worktree, approved)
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
	return msg + "\nto finish without running these states here, fork a child ticket and hand them over with `gx tickets mock hand-over <this ticket> <child> --mock <file> --state <state>`"
}

// UnsettledCount is how many listed states (distinct mock file and state) have
// an unchecked part, by the rule Unsettled uses. Any failure to judge counts 0.
func UnsettledCount(projectDir, addr, body, worktree string, approved ApprovedFunc) int {
	units, errMsg := unsettledUnits(projectDir, addr, body, worktree, approved)
	if errMsg != "" {
		return 0
	}
	states := map[string]bool{}
	for _, u := range units {
		states[u.File+"|"+u.State] = true
	}
	return len(states)
}

type unsettledUnit struct {
	UnitStatus
	reason string
}

// unsettledUnits lists the parts that are not checked; errMsg is set when the
// tree cannot be read.
func unsettledUnits(projectDir, addr, body, worktree string, approved ApprovedFunc) (units []unsettledUnit, errMsg string) {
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
		if handed[s.File+"|"+s.State] || s.Unreachable {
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

// HandedStates is the set of "<file>|<state>" keys body hands to other tickets.
func HandedStates(body string) map[string]bool {
	out := map[string]bool{}
	for line := range strings.Lines(schema.Section(body, Heading)) {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), HandedPrefix); ok {
			if f := strings.Split(rest, " | "); len(f) == 3 {
				out[f[1]+"|"+strings.TrimSpace(f[2])] = true
			}
		}
	}
	return out
}

// ApprovedFunc reports whether a backed approval covers one difference of a fail.
type ApprovedFunc = func(body, file, state string, d mockreview.Difference) bool

// PartChecked is the one rule for a checked part: a fresh pass or a fresh fail.
// A web fail needs no approval, as the mock review shows it. The review leaves
// terminal states out, so a terminal fail counts only when every difference it
// names is approved. A nil approved approves nothing.
func PartChecked(s UnitStatus, body string, approved ApprovedFunc) bool {
	if s.Freshness != Fresh {
		return false
	}
	if s.Verdict == "fail" && s.Terminal {
		return allApproved(s, body, approved)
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
