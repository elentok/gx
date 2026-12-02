package claudelogin

import (
	"time"

	wire "github.com/elentok/gx/server/wire/claudelogin"
)

// Warning is the early warning, as the snapshot carries it.
type Warning = wire.ClaudeWarning

const (
	day = 24 * time.Hour
	// warnWithin is how close the login's end must be, and shownLead how far
	// before that end the shown date lies.
	warnWithin = 10 * day
	shownLead  = 3 * day
)

// warning is the early warning for s at now, with dates in loc.
func warning(s Status, now time.Time, loc *time.Location) (Warning, bool) {
	watched := s.State == StateLoggedIn || s.State == StateUnclear
	if !watched || s.ExpiresAt.IsZero() || s.ExpiresAt.Sub(now) > warnWithin {
		return Warning{}, false
	}
	shown := s.ExpiresAt.Add(-shownLead)
	y, m, d := shown.In(loc).Date()
	start := time.Date(y, m, d, 0, 0, 0, 0, loc)
	w := Warning{
		Phase:     wire.ClaudeWarningPhaseToday,
		ShownDate: start.Format(time.DateOnly), ShownDateText: start.Format("Jan 2"), ShownDateStartsAt: start,
	}
	switch {
	case now.Before(start):
		w.Phase = wire.ClaudeWarningPhaseBefore
		w.DaysLeft = int((shown.Sub(now) + day - 1) / day)
	case !now.Before(start.AddDate(0, 0, 1)):
		w.Phase = wire.ClaudeWarningPhasePassed
	}
	return w, true
}

// Warning is the early warning, if there is one now.
func (l *Login) Warning() (Warning, bool) {
	return warning(l.Status(), l.clock.Now(), l.opts.Location)
}
