// Package mockgate decides whether a Slice verify ticket may finish while its
// Mock rows are open. Unsettled and BlockMessage are pure; Check reads the
// tickets and feeds them.
package mockgate

import (
	"fmt"
	"slices"
	"strings"
)

// Recorded is one "## Mock results" line of a part, read from Ticket.
type Recorded struct {
	Ticket  string // address of the ticket that recorded it
	Part    string
	Verdict string // pass, fail or unchecked
	Fresh   bool   // has the current tree id and mock file hash
	Diffs   []string
}

// Approval is one approved difference ("<part> <property>") stored in Ticket.
type Approval struct {
	Ticket string
	Diff   string
}

// Row is one mock file, state and width.
type Row struct {
	Label string
	// Allowed are the parts the Slice's implement tickets list for the row. None
	// means the Person removed their units.
	Allowed  []string
	Recorded []Recorded
}

// Input is everything the gate decides on.
type Input struct {
	// HasChild is true when a non-cancelled ticket has the finishing ticket as parent.
	HasChild bool
	Rows     []Row
	// Implement holds the addresses of implement tickets: nothing they carry settles a row.
	Implement map[string]bool
	Approvals []Approval
}

// Open is a row that blocks the finish.
type Open struct {
	Label   string
	Reasons []string
	// Unapproved is true when a fail needs the Person's decision.
	Unapproved bool
}

// Verdict is the gate's answer.
type Verdict struct {
	Open    []Open
	Removed []string // one line per dropped row
}

// Unsettled returns the rows that keep the finish refused. A round that opened a
// child ticket skips the gate.
func Unsettled(in Input) Verdict {
	var v Verdict
	if in.HasChild {
		return v
	}
	for _, row := range in.Rows {
		if len(row.Allowed) == 0 {
			v.Removed = append(v.Removed, fmt.Sprintf("%s: dropped, the Person removed its units from the implement tickets", row.Label))
			continue
		}
		o := Open{Label: row.Label}
		for _, part := range row.Allowed {
			if reason, unapproved := partReason(in, row, part); reason != "" {
				o.Reasons = append(o.Reasons, part+": "+reason)
				o.Unapproved = o.Unapproved || unapproved
			}
		}
		if len(o.Reasons) > 0 {
			v.Open = append(v.Open, o)
		}
	}
	return v
}

// partReason is why part leaves the row open, "" when it is settled. A fresh
// result settles the part; a stale one counts as none.
func partReason(in Input, row Row, part string) (reason string, unapproved bool) {
	var got *Recorded
	stale := false
	for i, r := range row.Recorded {
		if r.Part != part || in.Implement[r.Ticket] {
			continue
		}
		if !r.Fresh {
			stale = true
			continue
		}
		got = &row.Recorded[i]
	}
	switch {
	case got == nil && stale:
		return "stale result (the sources or the mock changed after it)", false
	case got == nil:
		return "no result", false
	case got.Verdict == "pass":
		return "", false
	case got.Verdict == "fail":
		var open []string
		for _, d := range got.Diffs {
			if !slices.Contains(in.Approvals, Approval{Ticket: got.Ticket, Diff: d}) {
				open = append(open, d)
			}
		}
		if len(open) == 0 {
			return "", false
		}
		return "unapproved fail: " + strings.Join(open, "; "), true
	}
	return "unchecked", false
}

// BlockMessage is the text sent to the Agent. The `gx tickets ask` line is there
// on every block, not only the last.
func BlockMessage(v Verdict, addr string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "You reported finished, but %d Mock rows are not settled (a row is settled when every allowed part is a fresh pass or an approved fail):\n", len(v.Open))
	for _, o := range v.Open {
		fmt.Fprintf(&b, "- %s\n", o.Label)
		for _, r := range o.Reasons {
			fmt.Fprintf(&b, "  - %s\n", r)
		}
	}
	for _, r := range v.Removed {
		fmt.Fprintf(&b, "Note: %s\n", r)
	}
	fmt.Fprintf(&b, "Settle each row with `gx tickets mock add %s --mock <file> --state <state> --width <width> --part <part> --verdict <verdict> --png <mock.png> --png <built.png>`.\n", addr)
	b.WriteString("For each unapproved fail, run `gx tickets ask` now so the Person decides on a question card; do not wait for a later block. ")
	b.WriteString("A state you cannot reach gets a fix ticket whose `## Mock check` makes it reachable; the clean round stays refused until then. Then report finished again.")
	return b.String()
}
