package designstats

import (
	"maps"
	"math"
	"slices"

	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketspec"
)

// writerRun sums the attempts of one writer number.
type writerRun struct {
	seconds, cost   float64
	peak, toolCalls int
}

// writerStats gives one entry per writer number: its transcripts' numbers, and
// the tickets the progress file says it was given. A writer whose name has no
// number, as past Designs named them, gets one after the highest in use, in
// start order.
func writerStats(agents []agent, m marks, progress ticketspec.Progress) schema.DesignWriterStats {
	given := map[int]int{}
	highest := 0
	for _, row := range progress.Tickets {
		for _, number := range slices.Compact(slices.Sorted(slices.Values(tries(row)))) {
			given[number]++
			highest = max(highest, number)
		}
	}

	runs := map[int]*writerRun{}
	responses, calls := map[string]bool{}, map[string]bool{}
	add := func(number int, a agent) {
		run := runs[number]
		if run == nil {
			run = &writerRun{}
			runs[number] = run
		}
		run.seconds += unionSeconds(a.busy())
		for _, r := range a.responses {
			if firstSight(responses, r.id) {
				run.cost += r.cost
				run.peak = max(run.peak, r.context)
			}
		}
		for _, id := range a.toolIDs {
			if firstSight(calls, id) {
				run.toolCalls++
			}
		}
	}

	var unnumbered []agent
	for _, a := range agents {
		if a.kind == mainAgent || !m.covers(a) {
			continue
		}
		if number, ok := ticketspec.WriterNumber(a.label); ok {
			highest = max(highest, number)
			add(number, a)
		} else if a.kind == writerAgent {
			unnumbered = append(unnumbered, a)
		}
	}
	slices.SortStableFunc(unnumbered, func(x, y agent) int { return x.start().Compare(y.start()) })
	for i, a := range unnumbered {
		add(highest+1+i, a)
	}

	numbers := slices.Concat(slices.Collect(maps.Keys(runs)), slices.Collect(maps.Keys(given)))
	var out schema.DesignWriterStats
	for _, number := range slices.Compact(slices.Sorted(slices.Values(numbers))) {
		w := schema.DesignWriterStat{Writer: number}
		if n, ok := given[number]; ok {
			w.Tickets = &n
		}
		if run := runs[number]; run != nil {
			seconds := int(math.Round(run.seconds))
			w.Seconds, w.Cost, w.PeakContext, w.ToolCalls = &seconds, &run.cost, &run.peak, &run.toolCalls
		}
		out = append(out, w)
	}
	return out
}

// tries is the writer number of each try at row, none for a ticket that was the
// Main agent's from the start.
func tries(row ticketspec.TicketProgress) []int {
	if len(row.Tries) == 0 && row.Writer != 0 {
		return []int{row.Writer}
	}
	return row.Tries
}
