package claudelogin

import (
	"testing"
	"time"

	wire "github.com/elentok/gx/server/wire/claudelogin"
)

func TestClaudeLoginWarning(t *testing.T) {
	t.Parallel()
	east := time.FixedZone("east", 10*60*60)
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	// endsAt is a logged-in login whose shown date instant is left ahead of now.
	shownIn := func(left time.Duration) Status {
		return Status{State: StateLoggedIn, Known: true, ExpiresAt: now.Add(left + 3*day)}
	}
	in := func(state State, s Status) Status {
		s.State = state
		return s
	}
	warn := func(phase wire.ClaudeWarningPhase, days int, date, text string, loc *time.Location) *Warning {
		start, err := time.ParseInLocation("2006-01-02", date, loc)
		if err != nil {
			t.Fatal(err)
		}
		return &Warning{Phase: phase, DaysLeft: days, ShownDate: date, ShownDateText: text, ShownDateStartsAt: start}
	}
	const before, today, passed = wire.ClaudeWarningPhaseBefore, wire.ClaudeWarningPhaseToday, wire.ClaudeWarningPhasePassed

	for _, c := range []struct {
		name   string
		status Status
		loc    *time.Location
		want   *Warning
	}{
		{"no expiry", Status{State: StateLoggedIn, Known: true}, time.UTC, nil},
		{"more than 10 days", shownIn(7*day + time.Minute), time.UTC, nil},
		{"exactly 10 days", shownIn(7 * day), time.UTC, warn(before, 7, "2026-12-23", "Dec 23", time.UTC)},
		{"10 days minus a minute", shownIn(7*day - time.Minute), time.UTC, warn(before, 7, "2026-12-23", "Dec 23", time.UTC)},
		{"rounds up", shownIn(day + time.Minute), time.UTC, warn(before, 2, "2026-12-17", "Dec 17", time.UTC)},
		{"one day", shownIn(day), time.UTC, warn(before, 1, "2026-12-17", "Dec 17", time.UTC)},
		{"today", shownIn(11 * time.Hour), time.UTC, warn(today, 0, "2026-12-16", "Dec 16", time.UTC)},
		{"today after the shown instant", shownIn(-time.Hour), time.UTC, warn(today, 0, "2026-12-16", "Dec 16", time.UTC)},
		// 12:00 UTC is 22:00 in the east zone, so 3 hours later is already tomorrow there.
		{"time zone: tomorrow", shownIn(3 * time.Hour), east, warn(before, 1, "2026-12-17", "Dec 17", east)},
		{"time zone: same day", shownIn(3 * time.Hour), time.UTC, warn(today, 0, "2026-12-16", "Dec 16", time.UTC)},
		{"passed the next day", shownIn(-13 * time.Hour), time.UTC, warn(passed, 0, "2026-12-15", "Dec 15", time.UTC)},
		{"unclear warns", in(StateUnclear, shownIn(day)), time.UTC, warn(before, 1, "2026-12-17", "Dec 17", time.UTC)},
		{"logged out", in(StateLoggedOut, shownIn(day)), time.UTC, nil},
		{"locked", in(StateLocked, shownIn(day)), time.UTC, nil},
		{"not applicable", in(StateNotApplicable, shownIn(day)), time.UTC, nil},
		{"a new expiry", shownIn(30 * day), time.UTC, nil},
	} {
		got, ok := warning(c.status, now, c.loc)
		switch {
		case c.want == nil:
			if ok {
				t.Errorf("%s: warning %+v, want none", c.name, got)
			}
		case !ok:
			t.Errorf("%s: no warning, want %+v", c.name, *c.want)
		case got.Phase != c.want.Phase || got.DaysLeft != c.want.DaysLeft || got.ShownDate != c.want.ShownDate ||
			got.ShownDateText != c.want.ShownDateText || !got.ShownDateStartsAt.Equal(c.want.ShownDateStartsAt):
			t.Errorf("%s: warning %+v, want %+v", c.name, got, *c.want)
		}
	}
}
