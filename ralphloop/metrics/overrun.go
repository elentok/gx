package metrics

import (
	"fmt"

	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketspec"
	"github.com/elentok/gx/transcript"
)

// Overrun is a run whose work passed ticketspec.IsOverrun.
type Overrun struct {
	Work, Expected int
}

func (o Overrun) String() string {
	return fmt.Sprintf("work %d of %d expected (%.1fx)", o.Work, o.Expected, float64(o.Work)/float64(o.Expected))
}

// LiveOverrun measures the largest of sessionIDs from their transcripts, for
// callers that run before merge stamps actual_context_window. Claude
// transcripts are found by id alone; cwd is only needed for a Codex one. It
// reports false when there is no budget or no readable transcript, so a caller
// never acts on a figure it could not measure.
func LiveOverrun(homes SessionHomes, cwd string, sessionIDs []string, expected int) (Overrun, bool) {
	if expected <= 0 {
		return Overrun{}, false
	}
	run, ok := largestRun(sessionIDs, sessionIDs, func(id string) sessionStats {
		return liveStats(homes, cwd, id)
	})
	if !ok {
		return Overrun{}, false
	}
	work, _ := ticketspec.Work(run)
	if !ticketspec.IsOverrun(work, expected) {
		return Overrun{}, false
	}
	return Overrun{Work: work, Expected: expected}, true
}

// largestRun returns the context figures of the session in ids with the most
// work. A ticket's sessions each have their own context, so adding them up or
// taking only the last one would misstate it. recorded is the ticket's
// session_ids, which tells a resumed session apart. A session read cannot
// return is skipped; ok is false when none is readable. Equal work goes to the
// larger peak.
func largestRun(ids, recorded []string, read func(id string) sessionStats) (run tickets.Ticket, ok bool) {
	best := 0
	for _, id := range ids {
		stats := read(id)
		if !stats.ok {
			continue
		}
		candidate := tickets.Ticket{ActualContextWindow: stats.peakOccupancy, PrefixTokens: prefixTokens(stats, recorded, id)}
		work, _ := ticketspec.Work(candidate)
		if !ok || work > best || (work == best && candidate.ActualContextWindow > run.ActualContextWindow) {
			run, best, ok = candidate, work, true
		}
	}
	return run, ok
}

func liveStats(homes SessionHomes, cwd, id string) sessionStats {
	if homes.Claude != "" {
		if matches, err := transcript.FindByID(homes.Claude, id); err == nil && len(matches) == 1 {
			stats, err := readTranscriptStats(matches[0])
			if err != nil {
				return sessionStats{}
			}
			return stats
		}
	}
	if homes.Codex == "" {
		return sessionStats{}
	}
	stats, ok, err := codexsession.ReadStatsIn(homes.Codex, cwd, id)
	if err != nil || !ok {
		return sessionStats{}
	}
	return sessionStats{peakOccupancy: stats.PeakContext, firstOccupancy: stats.FirstContext, ok: true}
}

// prefixTokens is the first call's occupancy, or zero (unknown) for a resumed
// session: it reuses its id, so a repeat in sessionIDs marks one whose first
// call can carry old history. A server-launched resume is recorded once
// (recordLiveSession dedups) and is not seen.
func prefixTokens(stats sessionStats, sessionIDs []string, id string) int {
	if countOf(sessionIDs, id) > 1 {
		return 0
	}
	return stats.firstOccupancy
}
