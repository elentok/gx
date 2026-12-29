package mockresults

import (
	"fmt"
	"strings"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/mocklater"
	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/schema"
)

// Freshness of a unit's recorded result.
const (
	None  = "none"  // no line
	Stale = "stale" // a line, but the sources or the mock changed after it
	Fresh = "fresh"
)

// Key is the state s belongs to.
func (s UnitStatus) Key() mockmisses.StateKey {
	return mockmisses.StateKey{File: s.File, State: s.State}
}

// UnitStatus is one listed unit and what its recorded result is worth.
type UnitStatus struct {
	File, State, Width, Part string
	Freshness                string
	Verdict                  string // of the recorded line; "" when none
	Note                     string // of the recorded line
	Command                  string // what to run again when the result is not fresh
	Unreachable              bool   // only a later part reaches the state: no result is due
	Terminal                 bool   // the recorded line is a terminal mock's
}

// Statuses answers, for each unit body's "## Mock check" lists, whether its
// result is none, stale or fresh against the current ids and mock states. A stale
// result counts as not recorded. addr is the ticket address the command names.
func Statuses(projectDir, addr, body string, ids IDs) []UnitStatus {
	hashes := Hashes{}
	var recorded []Result
	for line := range strings.Lines(schema.Section(body, Heading)) {
		if r, ok := ParseLine(line); ok {
			recorded = append(recorded, r)
		}
	}
	var out []UnitStatus
	units := mockmisses.Units(projectDir, body)
	var later map[mockmisses.StateKey][]string
	if a, err := tickets.ParseAddress(addr, tickets.AddressContext{}); err == nil && len(units) > 0 {
		// Without the sets a result measured on a variant reads as stale, which
		// is the safe side.
		later, _ = mocklater.ForTicket(projectDir, a.Epic, a.ID)
	}
	for _, u := range units {
		leftOut := later[u.Key()]
		unreachable := mockmisses.Unreachable(u.File, u.State, leftOut)
		for _, part := range u.Parts {
			s := UnitStatus{File: u.File, State: u.State, Width: u.Width, Part: part, Freshness: None, Unreachable: unreachable}
			want := Result{File: u.File, State: u.State, Width: u.Width, Part: part}
			for _, r := range recorded {
				if !r.sameUnit(want) {
					continue
				}
				s.Terminal = r.Terminal()
				s.Verdict, s.Note, s.Freshness = r.Verdict, r.Note, Fresh
				if !r.Fresh(ids, hashes, leftOut) {
					s.Freshness = Stale
				}
			}
			if s.Freshness != Fresh {
				s.Command = "gx tickets mock check " + addr
				if s.Terminal {
					s.Command = fmt.Sprintf("gx tickets mock add %s --mock %s --state %s --width %s --part %s --verdict pass --png <mock.png> --png <built.png> --terminal",
						addr, u.File, u.State, u.Width, part)
				}
			}
			out = append(out, s)
		}
	}
	return out
}
