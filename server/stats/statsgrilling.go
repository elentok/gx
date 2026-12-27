package stats

import (
	"strings"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets/oneoff"
	"github.com/elentok/gx/webperf"
)

// epicWindowDays is how many days, ending on a day, that day's per-epic values cover.
const epicWindowDays = 7

type epicQuestions struct {
	total int
	last  time.Time // of the last item with a question
}

func newStatsGrilling(n int) wire.StatsGrilling {
	return wire.StatsGrilling{
		Words: make([]wire.StatsAmount, n), Questions: make([]wire.StatsAmount, n),
		EpicAvg: make([]wire.StatsAmount, n), EpicP95: make([]wire.StatsAmount, n),
	}
}

// buildGrilling sums the counted items of the Design records. isDesign is asked
// for records that lack the Design flag. The hatching boundary is the earliest
// counted item of any project, so it does not move with the project filter.
func buildGrilling(recs []conversations.Record, isDesign func(ticket string) bool, win limits.StatsWindow, project string) wire.StatsGrilling {
	out := newStatsGrilling(len(win.Days))
	var dedupe conversations.GrillingDedupe
	var earliest time.Time
	epics := map[string]epicQuestions{}
	for _, r := range recs {
		if r.Grilling == nil || !(r.Design || (r.Ticket != "" && isDesign(r.Ticket))) {
			continue
		}
		inProject := project == "" || ticketProject(r.Ticket) == project
		for _, it := range dedupe.Take(r) {
			if earliest.IsZero() || it.At.Before(earliest) {
				earliest = it.At
			}
			if !inProject {
				continue
			}
			if r.Ticket != "" && it.Questions > 0 {
				key := oneoff.EpicAddress(r.Ticket)
				e := epics[key]
				e.total += it.Questions
				if it.At.After(e.last) {
					e.last = it.At
				}
				epics[key] = e
			}
			if i := win.Bucket(it.At); i >= 0 {
				out.Words[i].Value += float64(it.Words)
				out.Questions[i].Value += float64(it.Questions)
			}
		}
	}
	for i, day := range win.Days {
		if earliest.IsZero() || day.Before(localMidnight(earliest)) {
			out.Words[i].NoData, out.Questions[i].NoData = true, true
		}
		// time.Date, not Add, counts calendar days across a DST change.
		from := time.Date(day.Year(), day.Month(), day.Day()-(epicWindowDays-1), 0, 0, 0, 0, time.Local)
		avg, p95, ok := questionsPerEpic(epics, from, day)
		out.EpicAvg[i] = wire.StatsAmount{Value: avg, NoData: !ok}
		out.EpicP95[i] = wire.StatsAmount{Value: p95, NoData: !ok}
	}
	if n := len(win.Days); n > 0 {
		if avg, p95, ok := questionsPerEpic(epics, win.Days[0], win.Days[n-1]); ok {
			out.RangeEpicAvg, out.RangeEpicP95 = &avg, &p95
		}
	}
	return out
}

// questionsPerEpic covers the epics whose last question is on a day from
// `from` to `to`, both local midnights. It reports false when there are none.
func questionsPerEpic(epics map[string]epicQuestions, from, to time.Time) (avg, p95 float64, ok bool) {
	var totals []float64
	var sum float64
	for _, e := range epics {
		if day := localMidnight(e.last); !day.Before(from) && !day.After(to) {
			totals = append(totals, float64(e.total))
			sum += float64(e.total)
		}
	}
	p95, ok = webperf.Percentile(totals, 95)
	if !ok {
		return 0, 0, false
	}
	return sum / float64(len(totals)), p95, true
}

func localMidnight(t time.Time) time.Time {
	t = t.In(time.Local)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
}

func ticketProject(address string) string {
	project, _, _ := strings.Cut(address, ":")
	return project
}
