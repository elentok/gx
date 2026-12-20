package mockresults

import (
	"fmt"
	"strings"

	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/schema"
)

// Freshness of a unit's recorded result.
const (
	None  = "none"  // no line
	Stale = "stale" // a line, but the sources or the mock changed after it
	Fresh = "fresh"
)

// UnitStatus is one listed unit and what its recorded result is worth.
type UnitStatus struct {
	File, State, Width, Part string
	Freshness                string
	Verdict                  string // of the recorded line; "" when none
	Note                     string // of the recorded line
	Command                  string // what to run again when the result is not fresh
}

// Statuses answers, for each unit body's "## Mock check" lists, whether its
// result is none, stale or fresh against the current ids and mock hashes (by mock
// file path). A stale result counts as not recorded. addr is the ticket address
// the command names.
func Statuses(projectDir, addr, body string, ids IDs, hashes map[string]string) []UnitStatus {
	var recorded []Result
	for line := range strings.Lines(schema.Section(body, Heading)) {
		if r, ok := ParseLine(line); ok {
			recorded = append(recorded, r)
		}
	}
	var out []UnitStatus
	for _, u := range mockmisses.Units(projectDir, body) {
		for _, part := range u.Parts {
			s := UnitStatus{File: u.File, State: u.State, Width: u.Width, Part: part, Freshness: None}
			want := Result{File: u.File, State: u.State, Width: u.Width, Part: part}
			terminal := false
			for _, r := range recorded {
				if !r.sameUnit(want) {
					continue
				}
				terminal = strings.HasPrefix(r.Binding, treeKind+":")
				s.Verdict, s.Note, s.Freshness = r.Verdict, r.Note, Fresh
				if !r.Fresh(ids, hashes[r.File]) {
					s.Freshness = Stale
				}
			}
			if s.Freshness != Fresh {
				s.Command = fmt.Sprintf("gx tickets mock add %s --mock %s --state %s --width %s --part %s --verdict pass --png <mock.png> --png <built.png>",
					addr, u.File, u.State, u.Width, part)
				if terminal {
					s.Command += " --terminal"
				}
			}
			out = append(out, s)
		}
	}
	return out
}
