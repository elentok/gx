package limits

import (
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

	GapMark    bool // first reading is above the gap threshold
	Segments   []LimitSegment
	Outages    []LimitOutage
	ResetEarly []time.Time

	ShowDollars bool
	Dollars     float64 // spend since the current segment start per percent
}

// SpendHarness is one harness's limit cards, or the line that says why not.
type SpendHarness struct {
	Name   string
	Key    string // spendstore harness name
	Limits []SpendLimit
	Line   string
}

// SpendWindows answers both harnesses.
func SpendWindows(h limitReadings, now time.Time, spend spendSumFunc) ([]SpendHarness, error) {
	claude, err := harnessWindows("Claude", "claude", wire.LimitIDClaude5h, wire.LimitIDClaudeWeekly, h, now, spend)
	if err != nil {
		return nil, err
	}
	codex, err := harnessWindows("Codex", "codex", wire.LimitIDCodex5h, wire.LimitIDCodexWeekly, h, now, spend)
	if err != nil {
		return nil, err
	}
	return []SpendHarness{claude, codex}, nil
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
		span, bar := limitWeeklySpan, limitWeeklyBar
		if id == id5h {
			span, bar = limitFiveHourSpan, limitFiveHourBar
		}
		l, err := spendLimit(id, span, bar, h.Samples(id), latest, now, func(from, to time.Time) (float64, error) { return spend(key, from, to) })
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

func spendLimit(id string, span, bar time.Duration, samples []wire.LimitSample, latest wire.LimitSample, now time.Time, spend func(from, to time.Time) (float64, error)) (SpendLimit, error) {
	if n := len(samples); n == 0 || samples[n-1].ReceivedAt < latest.ReceivedAt {
		samples = append(samples, latest)
	}
	reset := time.Unix(latest.ResetsAt, 0)
	l := SpendLimit{ID: id, Bar: bar, End: reset, Start: reset.Add(-span), Percent: latest.UsedPercentage}
	unstarted := latest.UsedPercentage == 0 && latest.ResetsAt == latest.ReceivedAt+int64(limitWeeklySpan/time.Second)
	if !reset.After(now) || (unstarted && (id == wire.LimitIDCodex5h || id == wire.LimitIDCodexWeekly)) {
		return l, nil
	}
	l.Open = true

	win := currentWindow(samples)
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
	if now.Sub(lastAt) > limitOutage {
		closeSeg(lastAt)
		l.Outages = append(l.Outages, LimitOutage{From: lastAt, To: now})
	} else {
		closeSeg(now)
	}

	if l.Percent > 0 {
		from := l.Start
		if n := len(l.ResetEarly); n > 0 {
			from = l.ResetEarly[n-1]
		}
		dollars, err := spend(from, now)
		if err != nil {
			return l, err
		}
		l.ShowDollars = true
		l.Dollars = dollars / l.Percent
	}
	return l, nil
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
