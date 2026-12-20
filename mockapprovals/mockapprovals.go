// Package mockapprovals writes and reads the "## Mock approvals" section of a
// ticket: one line per approved difference of a mock `fail`, each backed by a
// mock.approval log event. A line with no event approves nothing.
package mockapprovals

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// Heading is the section the approval lines live in. Only gx writes it.
const Heading = "Mock approvals"

// ErrDuplicate means the difference already has a line.
var ErrDuplicate = errors.New("that difference is already approved")

// Approval is one approved difference: a part and a property of one mock state,
// and why it may stay.
type Approval struct {
	Mock, State, Part, Property string
	// Citation is what backs the approval, e.g. "ticket proj:epic/03" or
	// "spec docs/specs/x.md#Heading".
	Citation string
	// Question is the seq of the answered question behind the approval, 0 for a
	// citation made before the build.
	Question int
}

// Key names the difference. It is the summary of the approval's log event.
func (a Approval) Key() string {
	return strings.Join([]string{a.Mock, a.State, a.Part, a.Property}, " | ")
}

// Line is a as a section line.
func (a Approval) Line() string { return "- " + a.Key() + " | " + a.Citation }

// parseLine reads a line written by Line; ok is false for any other line.
func parseLine(line string) (Approval, bool) {
	f := strings.SplitN(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "-")), " | ", 5)
	if len(f) != 5 {
		return Approval{}, false
	}
	return Approval{Mock: f[0], State: f[1], Part: f[2], Property: f[3], Citation: strings.TrimSpace(f[4])}, true
}

func (a Approval) validate() error {
	for name, v := range map[string]string{"mock": a.Mock, "state": a.State, "part": a.Part, "property": a.Property, "citation": a.Citation} {
		if strings.TrimSpace(v) == "" {
			return fmt.Errorf("approval has no %s", name)
		}
		if strings.ContainsAny(v, "\n|") {
			return fmt.Errorf("approval %s %q holds a newline or a pipe", name, v)
		}
	}
	return nil
}

// appendEvent is swapped by tests to fail the event write.
var appendEvent = func(ticketPath string, ev ticketlog.LogEvent) error {
	_, err := ticketlog.AppendLog(ticketPath, ev)
	return err
}

// Write adds a's line to the ticket and logs its event, as one operation: the
// event goes first, so a failed event write leaves no line. source is the
// event's Source (a ticketlog.Source* constant).
func Write(ticketPath string, a Approval, source string) error {
	ev := ticketlog.LogEvent{Type: ticketlog.EventMockApproval, By: source, Source: source, Summary: a.Key(), Note: a.Citation, Question: a.Question}
	return put(ticketPath, a, ev)
}

// put adds a's line to the ticket after logging ev, which backs it.
func put(ticketPath string, a Approval, ev ticketlog.LogEvent) error {
	if err := a.validate(); err != nil {
		return err
	}
	raw, err := os.ReadFile(ticketPath)
	if err != nil {
		return err
	}
	if _, dup := find(schema.Section(string(raw), Heading), a); dup {
		return ErrDuplicate
	}
	if err := appendEvent(ticketPath, ev); err != nil {
		return fmt.Errorf("log the approval: %w", err)
	}
	var dup bool
	err = schema.UpdateTicketWithBody(ticketPath, func(_ *schema.Ticket, body *string) {
		section := schema.Section(*body, Heading)
		if _, dup = find(section, a); dup {
			return
		}
		if section != "" {
			section += "\n"
		}
		*body = schema.SetSection(*body, Heading, section+a.Line())
	})
	if err == nil && dup {
		err = ErrDuplicate
	}
	return err
}

// find reports the line of a's difference in section.
func find(section string, a Approval) (Approval, bool) {
	for line := range strings.Lines(section) {
		if got, ok := parseLine(line); ok && got.Key() == a.Key() {
			return got, true
		}
	}
	return Approval{}, false
}

// Used reports whether an event already backs a line for answered question seq.
func Used(events []ticketlog.LogEvent, seq int) bool {
	for _, ev := range events {
		if ev.Type == ticketlog.EventMockApproval && ev.Question == seq && seq != 0 {
			return true
		}
	}
	return false
}

// Approver is the check `gx tickets mock add` uses on a verify ticket: it
// reports whether a backed line of the ticket at ticketPath approves a difference.
func Approver(ticketPath string) func(body, file, state, part, property string) bool {
	return func(body, file, state, part, property string) bool {
		events, err := ticketlog.ReadLog(ticketPath)
		if err != nil {
			return false
		}
		want := Approval{Mock: file, State: state, Part: part, Property: property}.Key()
		return slices.ContainsFunc(Backed(body, events), func(a Approval) bool { return a.Key() == want })
	}
}

// Backed returns the lines of body that a mock.approval event of events backs:
// same difference and same citation. A line added by hand has no event and is
// left out.
func Backed(body string, events []ticketlog.LogEvent) []Approval {
	var out []Approval
	for line := range strings.Lines(schema.Section(body, Heading)) {
		a, ok := parseLine(line)
		if !ok {
			continue
		}
		for _, ev := range events {
			if ev.Type == ticketlog.EventMockApproval && ev.Summary == a.Key() && ev.Note == a.Citation {
				out = append(out, a)
				break
			}
		}
	}
	return out
}
