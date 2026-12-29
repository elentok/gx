package stats

import (
	"fmt"
	"path/filepath"
	"sort"
	"time"

	"github.com/elentok/gx/server/wire/statsspend"
	"github.com/elentok/gx/spendcollect"
	"github.com/elentok/gx/spendstore"
)

// maxRangeDates is the longest custom range, counted in calendar dates.
const maxRangeDates = 90

// rangeBar is the bar size of a range of n calendar dates.
func rangeBar(n int) time.Duration {
	switch {
	case n == 1:
		return 15 * time.Minute
	case n <= 14:
		return time.Hour
	default:
		return 24 * time.Hour
	}
}

// buildSpendRange is the Spend read of a custom range: one Claude and one
// Codex result straight from the store, never the limit readings. A range the
// page cannot draw comes back as Spend.Error with no windows.
func (s *Stats) buildSpendRange(v *spendView, from, to string, now time.Time) (statsspend.Spend, error) {
	out := statsspend.Spend{Windows: []statsspend.Window{}, Lines: []statsspend.Line{}, Coverage: []statsspend.DayCoverage{}, Groups: []string{}}
	v.meta(&out)
	loc := now.Location()
	today := now.Format(time.DateOnly)
	first, err1 := time.Parse(time.DateOnly, from)
	last, err2 := time.Parse(time.DateOnly, to)
	switch {
	case err1 != nil || err2 != nil:
		out.Error = "from and to must both be dates like 2006-01-02"
	case last.Before(first):
		out.Error = "To is before From"
	case to > today:
		out.Error = "To is after today"
	case int(last.Sub(first).Hours()/24)+1 > maxRangeDates:
		out.Error = fmt.Sprintf("The range is longer than %d days", maxRangeDates)
	}
	if out.Error != "" {
		return out, nil
	}
	dates := int(last.Sub(first).Hours()/24) + 1
	unit := rangeBar(dates)
	start, _ := time.ParseInLocation(time.DateOnly, from, loc)
	end, _ := time.ParseInLocation(time.DateOnly, to, loc)
	end = end.AddDate(0, 0, 1)
	endsToday := to == today
	mode := barRecordTime
	if unit == 24*time.Hour {
		mode = barDaySum
	}

	st, err := spendstore.Open(filepath.Join(s.StateDir, spendstore.FileName))
	if err != nil {
		return out, err
	}
	defer st.Close()

	cov, err := spendcollect.Coverage(st, from, to)
	if err != nil {
		return out, err
	}
	for _, c := range cov {
		out.Coverage = append(out.Coverage, statsspend.DayCoverage{Day: c.Day, Claude: c.Claude, Codex: c.Codex})
	}

	for _, h := range []struct{ name, key string }{{"Claude", spendstore.HarnessClaude}, {"Codex", spendstore.HarnessCodex}} {
		win := statsspend.Window{
			Harness: h.name, HarnessKey: h.key, Start: start, End: end, Open: true, Now: endsToday,
			BarMinutes: int(unit / time.Minute), Bars: []statsspend.Bar{}, Segments: []statsspend.Segment{}, Outages: []statsspend.Outage{}, ResetEarly: []time.Time{},
		}
		all, err := fillRangeBars(&win, st, h.key, unit, now, mode, v)
		if err != nil {
			return out, err
		}
		gap := 0
		for _, c := range cov {
			state := c.Claude
			if h.key == spendstore.HarnessCodex {
				state = c.Codex
			}
			if state != spendstore.CoverageObserved {
				gap++
			}
		}
		if gap > 0 {
			win.AtLeast = true
			win.GapLine = fmt.Sprintf("%s spend is missing or incomplete on %d of %d days", h.name, gap, len(cov))
		}
		switch {
		case all == 0:
			win.Empty = "No " + h.name + " spend in this range"
		case win.Total == 0:
			win.Empty = "No " + v.filterName() + " spend for " + h.name + " in this range"
		}
		markSpikes(&win)
		out.Windows = append(out.Windows, win)
	}
	v.fill(&out)
	return out, nil
}

// barMode says how fillRangeBars counts records into bars.
type barMode int

const (
	// barDaySum is a custom range with daily bars. It uses the record's local
	// day, which holds records without a time.
	barDaySum barMode = iota
	// barRecordTime is a custom range with shorter bars: it uses the record time.
	barRecordTime
	// barExact is a gateway period, which starts and ends at its reset time. It
	// counts records by time only, inside [Start, End), and its first and last
	// bars are partial when the window cuts them.
	barExact
)

// fillRangeBars sums one harness into bars, counted by mode.
// A window with Now set ends today: it stops at the bar that holds now, and
// that bar is partial.
// It returns the harness's spend over every group, which group does not filter.
func fillRangeBars(win *statsspend.Window, st *spendstore.Store, harness string, unit time.Duration, now time.Time, mode barMode, v *spendView) (float64, error) {
	var all float64
	endsToday := win.Now
	index := map[string]*statsspend.Bar{}
	at := win.Start
	if unit == 24*time.Hour {
		y, m, d := at.Date()
		at = time.Date(y, m, d, 0, 0, 0, 0, at.Location())
	} else {
		at = at.Add(-(localSinceMidnight(at) % unit))
	}
	for at.Before(win.End) {
		next := at.Add(unit)
		if unit == 24*time.Hour {
			next = at.AddDate(0, 0, 1)
		}
		if endsToday && at.After(now) {
			break
		}
		cut := mode == barExact && (at.Before(win.Start) || next.After(win.End))
		win.Bars = append(win.Bars, statsspend.Bar{At: at, Groups: map[string]float64{}, Partial: cut || endsToday && now.Before(next)})
		at = next
	}
	barsEnd := at // the end of the last bar
	add := func(bar *statsspend.Bar, g, step string, dollars float64) {
		key, keep := v.add(harness, g, step)
		all += dollars
		if !keep {
			return
		}
		win.Total += dollars
		bar.Dollars += dollars
		bar.Groups[key] += dollars
	}
	if mode == barDaySum {
		for i := range win.Bars {
			index[win.Bars[i].At.Format(time.DateOnly)] = &win.Bars[i]
		}
		from, to := win.Start.Format(time.DateOnly), win.End.AddDate(0, 0, -1).Format(time.DateOnly)
		sums, err := st.SumDays(harness, from, to)
		if err != nil {
			return 0, err
		}
		for _, d := range sums {
			if bar := index[d.Day]; bar != nil {
				add(bar, d.Group, d.Step, d.Dollars)
			}
		}
		return all, nil
	}
	spent, err := st.SpentWindow(harness, win.Start, win.End)
	if err != nil {
		return 0, err
	}
	for _, r := range spent {
		if r.At.Before(win.Start) || !r.At.Before(barsEnd) {
			continue
		}
		// The last bar that starts at or before the record.
		i := sort.Search(len(win.Bars), func(i int) bool { return win.Bars[i].At.After(r.At) }) - 1
		if i >= 0 {
			add(&win.Bars[i], r.Group, r.Step, r.Dollars)
		}
	}
	return all, nil
}
