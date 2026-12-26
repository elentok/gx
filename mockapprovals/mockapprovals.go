// Package mockapprovals writes and reads the "## Mock approvals" section of a
// ticket: one line per approved difference of a mock `fail`, each backed by a
// mock.approval log event. A line with no event approves nothing.
package mockapprovals

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/tickets/mockresults"
	"github.com/elentok/gx/tickets/mockreview"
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
	// MockValue and BuiltValue are what the Person saw. Both are empty on an
	// approval made before the build, which then covers any values.
	MockValue, BuiltValue string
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

func (a Approval) hasValues() bool { return a.MockValue != "" || a.BuiltValue != "" }

// same reports whether a and b are an exact repeat.
func (a Approval) same(b Approval) bool {
	return a.Key() == b.Key() && a.MockValue == b.MockValue && a.BuiltValue == b.BuiltValue
}

// backedBy reports whether ev records this difference, these values and this
// citation. The event type is the caller's to check.
func (a Approval) backedBy(ev ticketlog.LogEvent) bool {
	return ev.Summary == a.Key() && ev.Note == a.Citation && ev.MockValue == a.MockValue && ev.BuiltValue == a.BuiltValue
}

// Line is a as a section line.
func (a Approval) Line() string {
	line := "- " + a.Key()
	if a.hasValues() {
		line += " | " + quoteValue(a.MockValue) + " | " + quoteValue(a.BuiltValue)
	}
	return line + " | " + a.Citation
}

// quoteValue quotes v so that it holds no pipe and no newline; strconv.Unquote
// reads it back.
func quoteValue(v string) string { return strings.ReplaceAll(strconv.Quote(v), "|", `\x7c`) }

// parseLine reads a line written by Line; ok is false for any other line.
func parseLine(line string) (Approval, bool) {
	f := strings.Split(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "-")), " | ")
	if len(f) != 5 && len(f) != 7 {
		return Approval{}, false
	}
	a := Approval{Mock: f[0], State: f[1], Part: f[2], Property: f[3], Citation: strings.TrimSpace(f[len(f)-1])}
	if len(f) == 7 {
		var mockErr, builtErr error
		a.MockValue, mockErr = strconv.Unquote(f[4])
		a.BuiltValue, builtErr = strconv.Unquote(f[5])
		if mockErr != nil || builtErr != nil {
			return Approval{}, false
		}
	}
	return a, true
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
	ev := ticketlog.LogEvent{Type: ticketlog.EventMockApproval, By: source, Source: source, Summary: a.Key(), Note: a.Citation, Question: a.Question, MockValue: a.MockValue, BuiltValue: a.BuiltValue}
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

// find reports the line that section holds with a's difference and values.
func find(section string, a Approval) (Approval, bool) {
	for line := range strings.Lines(section) {
		if got, ok := parseLine(line); ok && got.same(a) {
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
func Approver(ticketPath string) mockresults.ApprovedFunc {
	return func(body, file, state string, d mockreview.Difference) bool {
		events, err := ticketlog.ReadLog(ticketPath)
		if err != nil {
			return false
		}
		return approverOf(Backed(body, events))(body, file, state, d)
	}
}

// AcceptedApprover is Approver that also counts the approvals copied from
// another ticket, as a fork or a hand-over leaves them.
func AcceptedApprover(ticketPath string, read ReadSource) mockresults.ApprovedFunc {
	return func(body, file, state string, d mockreview.Difference) bool {
		events, err := ticketlog.ReadLog(ticketPath)
		if err != nil {
			return false
		}
		return approverOf(Accepted(body, events, read))(body, file, state, d)
	}
}

// approverOf answers from a list of approvals.
func approverOf(approved []Approval) mockresults.ApprovedFunc {
	return func(_, file, state string, d mockreview.Difference) bool {
		return slices.ContainsFunc(approved, func(a Approval) bool { return a.Covers(file, state, d) })
	}
}

// Kept reports whether the Person kept difference d of screen in a mock review:
// the approvals an epic's review data holds, as against those of its tickets.
// One answer covers d on every screen, unless the Person also asked to fix it
// somewhere: then each answer holds only for its own screen.
func Kept(review mockreview.Data, screen mockreview.Screen, d mockreview.Difference) bool {
	elsewhere := false
	for _, a := range review.Approvals {
		kept := mockreview.Difference{Part: a.Part, Property: a.Property, MockValue: a.MockValue, BuiltValue: a.BuiltValue}
		if !mockcapture.SameDifference(kept, d) {
			continue
		}
		if a.Screen == screen {
			return true
		}
		elsewhere = true
	}
	return elsewhere && !askedToFix(review, d)
}

// askedToFix reports whether a finished round answered "Fix the build" for d on
// any screen. An unfinished round's answers can still change.
func askedToFix(review mockreview.Data, d mockreview.Difference) bool {
	same := func(o mockreview.Difference) bool { return mockcapture.SameDifference(o, d) }
	for _, round := range review.Rounds {
		if !round.Finished {
			continue
		}
		for _, g := range round.Groups {
			for _, s := range g.Screens {
				a := round.AnswerFor(g.ID, s.Screen)
				if a != nil && a.Choice == mockreview.FixBuild && slices.ContainsFunc(s.Differences, same) {
					return true
				}
			}
		}
	}
	return false
}

// Covers reports whether a approves difference d of one mock state.
func (a Approval) Covers(file, state string, d mockreview.Difference) bool {
	if a.Mock != file || a.State != state {
		return false
	}
	if !a.hasValues() {
		return a.Part == d.Part && a.Property == d.Property
	}
	return mockcapture.SameDifference(mockreview.Difference{Part: a.Part, Property: a.Property, MockValue: a.MockValue, BuiltValue: a.BuiltValue}, d)
}

// Backed returns the lines of body that a mock.approval event of events backs:
// same difference, same values and same citation. A line added by hand has no event and is
// left out.
func Backed(body string, events []ticketlog.LogEvent) []Approval {
	var out []Approval
	for line := range strings.Lines(schema.Section(body, Heading)) {
		a, ok := parseLine(line)
		if !ok {
			continue
		}
		for _, ev := range events {
			if ev.Type == ticketlog.EventMockApproval && a.backedBy(ev) {
				out = append(out, a)
				break
			}
		}
	}
	return out
}
