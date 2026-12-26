package mockapprovals

import (
	"os"
	"slices"
	"strings"

	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// RemovesPart returns the state and part a question asks to remove from a mock.
// Only a unit key with both set does: a whole state is not a part.
func RemovesPart(q ticketlog.Question) (state, part string, ok bool) {
	state, part, _ = strings.Cut(q.Unit, " | ")
	if state == "" || part == "" {
		return "", "", false
	}
	return state, part, true
}

// RemovalAnswered reports whether the Person approved a question of events that
// removes part from state. An answer another removal used still counts.
func RemovalAnswered(events []ticketlog.LogEvent, state, part string) bool {
	return state != "" && part != "" && unitRemovalAnswered(events, state+" | "+part)
}

// unitRemovalAnswered is RemovalAnswered for a whole unit key.
func unitRemovalAnswered(events []ticketlog.LogEvent, unit string) bool {
	return slices.ContainsFunc(ticketlog.Rounds(events), func(r ticketlog.PauseRound) bool {
		if r.End == nil || r.End.Type != ticketlog.EventPauseAnswer {
			return false
		}
		q := ticketlog.QuestionOfEvent(r.Question)
		return q.Unit == unit && approves(q, *r.End) && fromPerson(*r.End)
	})
}

// storedPart reports whether a mock the units name has part in state. Every part
// of a stored state can be asked about, listed or not.
func storedPart(units []mockmisses.Unit, state, part string) bool {
	return slices.ContainsFunc(units, func(u mockmisses.Unit) bool {
		parts, err := mockmisses.StateParts(u.File, state)
		return err == nil && slices.Contains(parts, part)
	})
}

// Remove takes the line of a's difference out of the ticket. The event that
// backed it stays in the log, where without a line it approves nothing.
func Remove(ticketPath string, a Approval) error {
	// A ticket without the line is not rewritten.
	raw, err := os.ReadFile(ticketPath)
	if err != nil {
		return err
	}
	holds := false
	for line := range strings.Lines(schema.Section(schema.ParseBody(string(raw)), Heading)) {
		got, ok := parseLine(line)
		holds = holds || ok && got.Key() == a.Key()
	}
	if !holds {
		return nil
	}
	return schema.UpdateTicketWithBody(ticketPath, func(_ *schema.Ticket, body *string) {
		var kept []string
		removed := false
		for line := range strings.Lines(schema.Section(*body, Heading)) {
			if got, ok := parseLine(line); ok && got.Key() == a.Key() {
				removed = true
				continue
			}
			kept = append(kept, strings.TrimRight(line, "\n"))
		}
		if removed {
			*body = schema.SetSection(*body, Heading, strings.Join(kept, "\n"))
		}
	})
}
