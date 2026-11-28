package ticketlog

import (
	"github.com/elentok/gx/tickets/schema"
)

// Answered is the derived "answered" flag: the ticket is open and its latest
// question has an answer, so it waits for gx to claim it again. It is never
// stored; claiming clears it because the status leaves open.
func Answered(status schema.Status, events []LogEvent) bool {
	return status == schema.StatusOpen && AnsweredLatest(events)
}

// AnsweredLatest reports whether the latest question has an answer.
func AnsweredLatest(events []LogEvent) bool {
	rounds := Rounds(events)
	n := len(rounds)
	return n > 0 && rounds[n-1].End != nil && rounds[n-1].End.Type == EventPauseAnswer
}
