package metrics

import (
	"time"

	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/transcript"
)

// SessionSpan is the first and last timestamp of the session with the given id,
// found by id alone under the Claude home and then the Codex home. ok is false
// when the transcript is missing, unreadable, ambiguous or has no timestamps.
func SessionSpan(homes SessionHomes, id string) (start, end time.Time, ok bool) {
	if homes.Claude != "" {
		if matches, err := transcript.FindByID(homes.Claude, id); err == nil && len(matches) == 1 {
			stats, err := readTranscriptStats(matches[0])
			if err != nil || !stats.ok || stats.start.IsZero() {
				return time.Time{}, time.Time{}, false
			}
			return stats.start, stats.end, true
		}
	}
	if homes.Codex == "" {
		return time.Time{}, time.Time{}, false
	}
	start, end, ok, err := codexsession.ReadSpan(homes.Codex, id)
	if err != nil {
		return time.Time{}, time.Time{}, false
	}
	return start, end, ok
}
