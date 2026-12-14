package limits

import (
	"slices"
	"time"

	"github.com/elentok/gx/server/wire"
)

// spendWindow is one spend total. Short is set only when the ledger starts
// after the window's start day; the caller then writes "since <First>".
type spendWindow struct {
	Total float64
	Short bool
}

// spendWindows are the spend totals over the budget ledger. First is the first
// day the ledger has, empty when the ledger is empty.
type spendWindows struct {
	First string
	Today spendWindow
	Week  spendWindow // since the most recent Sunday, today when today is Sunday
	Month spendWindow // since the 1st of the month
}

// computeSpendWindows sums the ledger's day keys (DayLayout, in now's
// zone) from each window's start day through today. Keys are fixed-width
// dates, so string order is date order. Window starts use calendar
// arithmetic, never a 24h subtraction, so a daylight-saving week is exact.
func computeSpendWindows(now time.Time, days map[string]float64) spendWindows {
	y, m, d := now.Date()
	loc := now.Location()
	key := func(t time.Time) string { return t.Format(DayLayout) }

	today := key(now)
	weekStart := key(time.Date(y, m, d-int(now.Weekday()), 0, 0, 0, 0, loc))
	monthStart := key(time.Date(y, m, 1, 0, 0, 0, 0, loc))

	var w spendWindows
	var week, month, tod float64
	for k, v := range days {
		if k > today {
			continue
		}
		if w.First == "" || k < w.First {
			w.First = k
		}
		if k >= monthStart {
			month += v
		}
		if k >= weekStart {
			week += v
		}
		if k == today {
			tod += v
		}
	}
	w.Today = spendWindow{Total: tod}
	w.Week = spendWindow{Total: week, Short: isShort(w.First, weekStart)}
	w.Month = spendWindow{Total: month, Short: isShort(w.First, monthStart)}
	return w
}

// isShort reports whether the ledger starts after the window start.
func isShort(first, start string) bool {
	return first != "" && first > start
}

const (
	limitFiveHourSpan = 5 * time.Hour
	limitWeeklySpan   = 7 * 24 * time.Hour
	limitFiveHourBar  = 15 * time.Minute
	limitWeeklyBar    = time.Hour
	// limitResetMergeSeconds: reset times closer than this are one window.
	limitResetMergeSeconds = 5 * 60
	// limitOutage is the reading silence that breaks the line.
	limitOutage = 2 * time.Hour
	// limitGapPercent: a first reading above this leaves a gap mark.
	limitGapPercent = 5
)

// limitReadings is the history's read side.
type limitReadings interface {
	Samples(id string) []wire.LimitSample
	Latest(id string) (wire.LimitSample, bool)
}

// spendSumFunc is the spend of every group of one harness (spendstore name)
// from one instant to another.
type spendSumFunc func(harness string, from, to time.Time) (float64, error)

// LimitPoint is one reading on the step line.
type LimitPoint struct {
	At      time.Time
	Percent float64
}

// LimitSegment is a step line between breaks: it rises at each point and runs
// to End.
type LimitSegment struct {
	Points []LimitPoint
	End    time.Time
}

// LimitOutage is a "No limit reading" band.
type LimitOutage struct{ From, To time.Time }

// SpendLimit is one limit's card. The line fields are set only when Open.
type SpendLimit struct {
	ID      string
	Bar     time.Duration // bar size of the spend chart
	Start   time.Time     // window start: reset minus its span
	End     time.Time     // the reset time
	Open    bool
	Percent float64 // latest reading
	// NoReading and Cut are set on past windows only: NoReading marks a
	// back-to-back window before the first reading; Cut marks a window an
	// early reset ended before its reset (End is then the next window's start).
	NoReading bool
	Cut       bool

	Gateway *GatewayInfo // set on gateway periods only

	GapMark    bool // first reading is above the gap threshold
	Segments   []LimitSegment
	Outages    []LimitOutage
	ResetEarly []time.Time

	ShowDollars bool
	Dollars     float64 // spend since the current segment start per percent

	readings []wire.LimitSample // a past window's readings, for FillPast
}

// SpendHarness is one harness's limit cards, or the line that says why not.
type SpendHarness struct {
	Name   string
	Key    string // spendstore harness name
	Limits []SpendLimit
	Line   string
	Reason string // why the Claude row has no gateway card, shown after Line
}

// SpendWindows answers both harnesses.
func SpendWindows(h limitReadings, g Gateway, now time.Time, spend spendSumFunc) ([]SpendHarness, error) {
	claude, err := harnessWindows("Claude", "claude", wire.LimitIDClaude5h, wire.LimitIDClaudeWeekly, h, now, spend)
	if err != nil {
		return nil, err
	}
	if err := addGateway(&claude, g, now, func(from, to time.Time) (float64, error) { return spend("claude", from, to) }); err != nil {
		return nil, err
	}
	codex, err := harnessWindows("Codex", "codex", wire.LimitIDCodex5h, wire.LimitIDCodexWeekly, h, now, spend)
	if err != nil {
		return nil, err
	}
	return []SpendHarness{claude, codex}, nil
}

// addGateway appends the gateway card to the Claude row. A stored limit that
// cannot make a card adds the reason next to the row's own line.
func addGateway(out *SpendHarness, g Gateway, now time.Time, spend func(from, to time.Time) (float64, error)) error {
	card, reason, err := gatewayCard(g, now, spend)
	if err != nil {
		return err
	}
	if card != nil {
		out.Limits = append(out.Limits, *card)
		if len(out.Limits) == 1 {
			out.Line = ""
		}
	} else if reason != "" {
		out.Reason = reason
	}
	return nil
}

func harnessWindows(name, key, id5h, idWeekly string, h limitReadings, now time.Time, spend spendSumFunc) (SpendHarness, error) {
	out := SpendHarness{Name: name, Key: key}
	has5h := false
	for _, id := range []string{id5h, idWeekly} {
		latest, ok := h.Latest(id)
		if !ok {
			continue
		}
		has5h = has5h || id == id5h
		startOf, bar := spanStart(limitWeeklySpan), limitWeeklyBar
		if id == id5h {
			startOf, bar = spanStart(limitFiveHourSpan), limitFiveHourBar
		}
		l, err := spendLimit(id, startOf, bar, h.Samples(id), latest, now, func(from, to time.Time) (float64, error) { return spend(key, from, to) })
		if err != nil {
			return out, err
		}
		out.Limits = append(out.Limits, l)
	}
	switch {
	case len(out.Limits) == 0:
		out.Line = "No limit readings yet for " + name + "."
	case !has5h:
		out.Line = name + " has no 5-hour limit on this account, so only the weekly window shows."
	}
	return out, nil
}

// PeriodStart maps a window's reset time to the start of the window that ends
// at it.
type PeriodStart func(reset time.Time) time.Time

// spanStart is the rule "reset minus a fixed span".
func spanStart(span time.Duration) PeriodStart {
	return func(reset time.Time) time.Time { return reset.Add(-span) }
}

func spendLimit(id string, startOf PeriodStart, bar time.Duration, samples []wire.LimitSample, latest wire.LimitSample, now time.Time, spend func(from, to time.Time) (float64, error)) (SpendLimit, error) {
	if n := len(samples); n == 0 || samples[n-1].ReceivedAt < latest.ReceivedAt {
		samples = append(samples, latest)
	}
	reset := time.Unix(latest.ResetsAt, 0)
	l := SpendLimit{ID: id, Bar: bar, End: reset, Start: startOf(reset), Percent: latest.UsedPercentage}
	if !reset.After(now) || unstartedReading(id, latest) {
		return l, nil
	}
	l.Open = true
	return l, fillLine(&l, currentWindow(samples), now, spend)
}

// unstartedReading reports a Codex reading at 0% whose reset is its reading
// time plus 7 days: no window has started.
func unstartedReading(id string, s wire.LimitSample) bool {
	return (id == wire.LimitIDCodex5h || id == wire.LimitIDCodexWeekly) &&
		s.UsedPercentage == 0 && s.ResetsAt == s.ReceivedAt+int64(limitWeeklySpan/time.Second)
}

// fillLine sets l's step line, outages, "Reset early" marks and dollars per
// point from win (the readings of one window, oldest first). The line runs to
// end: now for the current card, the window's end for a past one.
func fillLine(l *SpendLimit, win []wire.LimitSample, end time.Time, spend func(from, to time.Time) (float64, error)) error {
	l.GapMark = win[0].UsedPercentage > limitGapPercent
	seg := LimitSegment{}
	closeSeg := func(end time.Time) {
		seg.End = end
		l.Segments = append(l.Segments, seg)
		seg = LimitSegment{}
	}
	var prev wire.LimitSample
	for i, s := range win {
		at := time.Unix(s.ReceivedAt, 0)
		if i > 0 {
			prevAt := time.Unix(prev.ReceivedAt, 0)
			dropped := s.UsedPercentage < prev.UsedPercentage
			if at.Sub(prevAt) > limitOutage {
				closeSeg(prevAt)
				l.Outages = append(l.Outages, LimitOutage{From: prevAt, To: at})
			} else if dropped {
				closeSeg(at)
			}
			if dropped {
				l.ResetEarly = append(l.ResetEarly, at)
			}
		}
		seg.Points = append(seg.Points, LimitPoint{At: at, Percent: s.UsedPercentage})
		prev = s
	}
	lastAt := time.Unix(prev.ReceivedAt, 0)
	if end.Before(lastAt) {
		end = lastAt
	}
	if end.Sub(lastAt) > limitOutage {
		closeSeg(lastAt)
		l.Outages = append(l.Outages, LimitOutage{From: lastAt, To: end})
	} else {
		closeSeg(end)
	}

	if l.Percent > 0 {
		from := l.Start
		if n := len(l.ResetEarly); n > 0 {
			from = l.ResetEarly[n-1]
		}
		dollars, err := spend(from, end)
		if err != nil {
			return err
		}
		l.ShowDollars = true
		l.Dollars = dollars / l.Percent
	}
	return nil
}

// PastSpendWindows lists one limit's past real windows, newest first. A real
// window is [startOf(reset), reset) built from the readings whose reset times
// agree within the merge tolerance. A window an early reset cut short ends at
// the next window's start, so none overlap. Gaps between real windows are
// skipped. Before the first reading, back-to-back windows go down to the one
// holding firstSpend (a zero time adds none); they carry NoReading.
//
// The start rule is a parameter and nothing here assumes 5 hours, 7 days or a
// fixed length.
func PastSpendWindows(h limitReadings, id string, startOf PeriodStart, bar time.Duration, firstSpend, now time.Time, spend func(from, to time.Time) (float64, error)) ([]SpendLimit, error) {
	out := PastSpendBounds(h, id, startOf, bar, firstSpend, now)
	for i := range out {
		if err := out[i].FillPast(spend); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// FillPast sets a past window's line and dollars from its readings. A window
// with no readings (NoReading) is left as it is.
func (l *SpendLimit) FillPast(spend func(from, to time.Time) (float64, error)) error {
	if len(l.readings) == 0 {
		return nil
	}
	return fillLine(l, l.readings, l.End, spend)
}

// PastSpendBounds is PastSpendWindows without the lines: every window has its
// bounds, Cut, NoReading and Percent, and FillPast adds the line to the one the
// caller shows. It runs no spend query.
func PastSpendBounds(h limitReadings, id string, startOf PeriodStart, bar time.Duration, firstSpend, now time.Time) []SpendLimit {
	groups := realWindows(id, h.Samples(id))
	if len(groups) == 0 {
		return nil
	}
	resetOf := func(g []wire.LimitSample) time.Time { return time.Unix(g[len(g)-1].ResetsAt, 0) }

	var out []SpendLimit
	for i := range slices.Backward(groups) {
		reset := resetOf(groups[i])
		l := SpendLimit{ID: id, Bar: bar, Start: startOf(reset), End: reset, Percent: groups[i][len(groups[i])-1].UsedPercentage}
		if i+1 < len(groups) {
			if next := startOf(resetOf(groups[i+1])); next.Before(reset) {
				l.End, l.Cut = next, true
			}
		}
		if !l.End.After(l.Start) || reset.After(now) {
			continue // swallowed by the next window, or the current window
		}
		l.Open = true
		l.readings = groups[i]
		out = append(out, l)
	}

	if firstSpend.IsZero() {
		return out
	}
	// Stepping back stops at the first spend day: a real window that ends
	// before it has no spend to show.
	out = slices.DeleteFunc(out, func(l SpendLimit) bool { return !l.End.After(firstSpend) })
	for end := startOf(resetOf(groups[0])); end.After(firstSpend); end = startOf(end) {
		out = append(out, SpendLimit{ID: id, Bar: bar, Start: startOf(end), End: end, NoReading: true})
	}
	return out
}

// realWindows groups the started readings with a reset time into windows,
// oldest first, each group's readings oldest first.
func realWindows(id string, samples []wire.LimitSample) [][]wire.LimitSample {
	var groups [][]wire.LimitSample
	for _, s := range samples {
		if s.ResetsAt == 0 || unstartedReading(id, s) {
			continue
		}
		if n := len(groups); n > 0 {
			last := groups[n-1][len(groups[n-1])-1]
			if d := s.ResetsAt - last.ResetsAt; d <= limitResetMergeSeconds && d >= -limitResetMergeSeconds {
				groups[n-1] = append(groups[n-1], s)
				continue
			}
		}
		groups = append(groups, []wire.LimitSample{s})
	}
	return groups
}

// currentWindow is the trailing readings that share one window: a reset time
// moving by more than the merge tolerance starts a new one.
func currentWindow(samples []wire.LimitSample) []wire.LimitSample {
	start := 0
	for i := 1; i < len(samples); i++ {
		d := samples[i].ResetsAt - samples[i-1].ResetsAt
		if d > limitResetMergeSeconds || d < -limitResetMergeSeconds {
			start = i
		}
	}
	return samples[start:]
}
