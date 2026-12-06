package evolve

import (
	"time"

	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/tickets/ticketlog"
)

// pauseWait is the time the ticket's measured session (the last of sessionIDs,
// the one elapsed time is read from) sat in pause rounds of the ticket log.
// A round waits from its pause.question or pause.repair to the first
// pause.prompted naming it, or else to the answer or close; a round with
// neither counts nothing. Only the part inside the session's transcript span
// counts. Without a readable transcript nothing is subtracted.
func pauseWait(homes metrics.SessionHomes, ticketPath string, sessionIDs []string) int {
	if len(sessionIDs) == 0 {
		return 0
	}
	evs, err := ticketlog.ReadLog(ticketPath)
	if err != nil || len(evs) == 0 {
		return 0
	}
	rounds := ticketlog.AllRounds(evs)
	if len(rounds) == 0 {
		return 0
	}
	from, to, ok := metrics.SessionSpan(homes, sessionIDs[len(sessionIDs)-1])
	if !ok {
		return 0
	}
	firstPrompt := map[int]time.Time{}
	for _, ev := range evs {
		if _, seen := firstPrompt[ev.Question]; ev.Type == ticketlog.EventPausePrompted && !seen {
			firstPrompt[ev.Question] = ev.TS
		}
	}
	var total time.Duration
	for _, r := range rounds {
		start, end := r.Question.TS, time.Time{}
		if r.End != nil {
			end = r.End.TS
		}
		if p, ok := firstPrompt[r.Question.Seq]; ok && p.After(start) && (end.IsZero() || p.Before(end)) {
			end = p
		}
		if end.IsZero() {
			continue
		}
		start, end = laterOf(start, from), earlierOf(end, to)
		if end.After(start) {
			total += end.Sub(start)
		}
	}
	return int(total / time.Second)
}

func laterOf(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func earlierOf(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
