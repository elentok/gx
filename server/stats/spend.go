package stats

import (
	"errors"
	"math"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/sessioncost"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/statsspend"
	"github.com/elentok/gx/spendcollect"
	"github.com/elentok/gx/spendstore"
)

// SpendReadings is the limit side of the Spend page.
type SpendReadings interface {
	SpendWindows(now time.Time, spend func(harness string, from, to time.Time) (float64, error)) ([]limits.SpendHarness, error)
	// PastSpendBounds lists one limit's past windows, newest first, without
	// lines or dollars; FillPastSpend adds those to the one window shown.
	PastSpendBounds(id string, firstSpend, now time.Time) []limits.SpendLimit
	FillPastSpend(l limits.SpendLimit, spend func(from, to time.Time) (float64, error)) (limits.SpendLimit, error)
}

// stepError is a step that names no window: the person can read it.
type stepError string

func (e stepError) Error() string { return string(e) }

func (s *Stats) readSpend(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var out statsspend.Spend
	var err error
	// "step" is a past window; the step split and filter have their own params.
	v := newSpendView(q.Get("split"), q.Get("group"), q.Get("step_key"))
	if q.Has("from") || q.Has("to") {
		out, err = s.buildSpendRange(v, q.Get("from"), q.Get("to"), time.Now())
	} else {
		out, err = s.buildSpend(v, q["step"], time.Now())
	}
	switch {
	case err != nil:
	case q.Has("sessions_at"):
		err = s.fillSessions(&out, v, barRequest{harness: q.Get("sessions_harness"), limit: q.Get("sessions_limit"), at: q.Get("sessions_at"), ranged: q.Has("from") || q.Has("to")})
	case out.Error == "":
		out.CostPerSession, err = sessioncost.Read(s.StateDir, q.Get("group"), q.Get("from"), q.Get("to"), time.Now())
	}
	var bad stepError
	switch {
	case errors.As(err, &bad):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case err != nil:
		http.Error(w, err.Error(), http.StatusInternalServerError)
	default:
		wire.WriteJSON(w, out)
	}
}

// parseSteps reads "<limit id>@<window start, unix seconds>" values. The start
// names a window for good: new readings never move it.
func parseSteps(values []string) (map[string]int64, error) {
	steps := map[string]int64{}
	for _, v := range values {
		id, at, ok := strings.Cut(v, "@")
		n, err := strconv.ParseInt(at, 10, 64)
		if !ok || id == "" || err != nil {
			return nil, stepError("step " + strconv.Quote(v) + " is not <limit id>@<window start in unix seconds>")
		}
		steps[id] = n
	}
	return steps, nil
}

// firstSpendTime is the start of the first local day with spend data for the
// harness, zero when it has none.
func firstSpendTime(st *spendstore.Store, harness string, now time.Time) (time.Time, error) {
	day, err := st.FirstSpendDay(harness)
	if err != nil || day == "" {
		return time.Time{}, err
	}
	return time.ParseInLocation(time.DateOnly, day, now.Location())
}

// pickWindow is the window one limit shows: its current card, or the past
// window its step names. A window past its reset is the current card, so it is
// not also a past one.
func pickWindow(cur limits.SpendLimit, step *int64, past []limits.SpendLimit) (win limits.SpendLimit, previous, next int64, err error) {
	past = slices.DeleteFunc(past, func(p limits.SpendLimit) bool { return !p.Start.Before(cur.Start) })
	if step == nil || *step == cur.Start.Unix() {
		if len(past) > 0 {
			previous = past[0].Start.Unix()
		}
		return cur, previous, 0, nil
	}
	for i, p := range past {
		if p.Start.Unix() == *step {
			p.Open = p.Open || p.NoReading // a window with no reading still has bars
			next = cur.Start.Unix()
			if i > 0 {
				next = past[i-1].Start.Unix()
			}
			if i+1 < len(past) {
				previous = past[i+1].Start.Unix()
			}
			return p, previous, next, nil
		}
	}
	return cur, 0, 0, stepError("no " + cur.ID + " window starts at " + time.Unix(*step, 0).Format(time.RFC3339))
}

// buildSpend is the Spend page read. The view's filters change bars, legend and
// window totals only. stepValues holds "<limit id>@<window start>" values: that
// limit shows the named past window instead of its current one.
func (s *Stats) buildSpend(v *spendView, stepValues []string, now time.Time) (out statsspend.Spend, err error) {
	out = statsspend.Spend{Windows: []statsspend.Window{}, Lines: []statsspend.Line{}, Coverage: []statsspend.DayCoverage{}, Groups: []string{}}
	v.meta(&out)
	steps, err := parseSteps(stepValues)
	if err != nil {
		return out, err
	}
	if s.Readings == nil {
		return out, nil
	}
	st, err := spendstore.Open(filepath.Join(s.StateDir, spendstore.FileName))
	if err != nil {
		return out, err
	}
	defer st.Close()

	total := func(harness string, from, to time.Time) (float64, error) {
		sums, err := st.SumWindow(harness, from, to)
		var d float64
		for _, g := range sums {
			d += g.Dollars
		}
		return d, err
	}
	harnesses, err := s.Readings.SpendWindows(now, total)
	if err != nil {
		return out, err
	}

	first := now
	for _, h := range harnesses {
		if h.Line != "" {
			out.Lines = append(out.Lines, statsspend.Line{Harness: h.Key, Text: h.Line})
		}
		if h.Reason != "" {
			out.Lines = append(out.Lines, statsspend.Line{Harness: h.Key, Text: h.Reason})
		}
		firstSpend, err := firstSpendTime(st, h.Key, now)
		if err != nil {
			return out, err
		}
		for _, cur := range h.Limits {
			past := s.Readings.PastSpendBounds(cur.ID, firstSpend, now)
			var step *int64
			if n, ok := steps[cur.ID]; ok {
				step = &n
			}
			l, previous, next, err := pickWindow(cur, step, past)
			if err != nil {
				return out, err
			}
			if !l.Start.Equal(cur.Start) {
				if l, err = s.Readings.FillPastSpend(l, func(from, to time.Time) (float64, error) { return total(h.Key, from, to) }); err != nil {
					return out, err
				}
			}
			win := statsspend.Window{
				PreviousStart: previous, NextStart: next, NoReading: l.NoReading,
				Harness: h.Name, HarnessKey: h.Key, LimitID: l.ID, Start: l.Start, End: l.End, Open: l.Open, Percent: l.Percent,
				Bars: []statsspend.Bar{}, Segments: []statsspend.Segment{}, Outages: []statsspend.Outage{}, ResetEarly: []time.Time{},
				GapMark: l.GapMark, ShowDollars: l.ShowDollars, Dollars: l.Dollars,
				// Set for a closed window too: the page names its card by the bar size.
				BarMinutes: int(l.Bar / time.Minute),
			}
			if l.Gateway != nil {
				if err := fillGatewayWindow(&win, l, cur, st, h.Key, total, now, v); err != nil {
					return out, err
				}
			} else if l.Open {
				spent, err := st.SpentWindow(h.Key, l.Start, l.End)
				if err != nil {
					return out, err
				}
				fillBars(&win, l.Bar, now, h.Key, spent, v)
			}
			if l.Open {
				copyLine(&win, l)
				if l.Start.Before(first) {
					first = l.Start
				}
			}
			markSpikes(&win)
			out.Windows = append(out.Windows, win)
		}
	}
	v.fill(&out)

	// A gateway window starts in UTC; coverage is listed per local day.
	cov, err := spendcollect.Coverage(st, first.In(now.Location()).Format(time.DateOnly), now.Format(time.DateOnly))
	if err != nil {
		return out, err
	}
	for _, c := range cov {
		out.Coverage = append(out.Coverage, statsspend.DayCoverage{Day: c.Day, Claude: c.Claude, Codex: c.Codex})
	}
	return out, nil
}

// fillGatewayWindow fills a gateway period window: the head, the share, then
// for an open window the bars. Period bounds are UTC; the window and its bars
// follow the local calendar day. A window is Now when it is the current period
// (cur), and its bars then end at the bar that holds now.
func fillGatewayWindow(win *statsspend.Window, l, cur limits.SpendLimit, st *spendstore.Store, harness string, total func(harness string, from, to time.Time) (float64, error), now time.Time, v *spendView) error {
	g := l.Gateway
	win.Gateway = &statsspend.GatewayHead{Used: g.Used, Limit: g.Limit, Symbol: g.Symbol, Period: string(g.Period), SampleAt: g.SampleAt}
	win.Start, win.End = l.Start.In(now.Location()), l.End.In(now.Location())
	if err := fillShare(win, g, st, harness, total); err != nil {
		return err
	}
	if !l.Open {
		return nil
	}
	win.Now = l.Start.Equal(cur.Start)
	_, err := fillRangeBars(win, st, harness, l.Bar, now, barExact, v)
	return err
}

// fillShare sets the gateway head numbers. The total counts every Agent group:
// the group picker filters bars only.
func fillShare(win *statsspend.Window, g *limits.GatewayInfo, st *spendstore.Store, harness string, total func(harness string, from, to time.Time) (float64, error)) error {
	head := win.Gateway
	head.NoReading = !g.HasReading
	head.SpanStart, head.SpanEnd, head.Early = g.SpanStart, g.SpanEnd, g.EarlyReset
	var err error
	if head.Total, err = total(harness, g.SpanStart, g.SpanEnd); err != nil {
		return err
	}
	loc := win.Start.Location()
	// The span end is exclusive: its own day only counts when it has time in it.
	cov, err := spendcollect.Coverage(st, g.SpanStart.In(loc).Format(time.DateOnly), g.SpanEnd.Add(-time.Nanosecond).In(loc).Format(time.DateOnly))
	if err != nil {
		return err
	}
	for _, c := range cov {
		win.AtLeast = win.AtLeast || c.Claude != spendstore.CoverageObserved
	}
	if g.HasReading && g.Used > 0 && g.Symbol == "$" {
		head.HasShare = true
		head.Share = int(math.Round(head.Total / g.Used * 100))
	}
	return nil
}

// fillBars sums the records into clock-aligned bars of the given size.
// The view picks the bar key and drops filtered records.
// The bar that holds now is partial; a past window holds no now.
func fillBars(win *statsspend.Window, unit time.Duration, now time.Time, harness string, spent []spendstore.Spent, v *spendView) {
	win.BarMinutes = int(unit / time.Minute)
	// Aligned on the local clock: Truncate would align on UTC.
	first := win.Start.Add(-(localSinceMidnight(win.Start) % unit))
	for b := first; b.Before(win.End); b = b.Add(unit) {
		win.Bars = append(win.Bars, statsspend.Bar{At: b, Groups: map[string]float64{}, Partial: !now.Before(b) && now.Before(b.Add(unit))})
	}
	for _, r := range spent {
		key, keep := v.add(harness, r.Group, r.Step)
		if !keep {
			continue
		}
		win.Total += r.Dollars
		bar := &win.Bars[int(r.At.Sub(first)/unit)]
		bar.Dollars += r.Dollars
		bar.Groups[key] += r.Dollars
	}
}

func localSinceMidnight(t time.Time) time.Duration {
	h, m, s := t.Clock()
	return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute + time.Duration(s)*time.Second + time.Duration(t.Nanosecond())
}

func copyLine(win *statsspend.Window, l limits.SpendLimit) {
	for _, seg := range l.Segments {
		ws := statsspend.Segment{End: seg.End, Points: []statsspend.Point{}}
		for _, p := range seg.Points {
			ws.Points = append(ws.Points, statsspend.Point{At: p.At, Percent: p.Percent})
		}
		win.Segments = append(win.Segments, ws)
	}
	for _, o := range l.Outages {
		win.Outages = append(win.Outages, statsspend.Outage{From: o.From, To: o.To})
	}
	win.ResetEarly = append(win.ResetEarly, l.ResetEarly...)
}
