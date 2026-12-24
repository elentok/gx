package stats

import (
	"cmp"
	"regexp"
	"slices"

	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/wire/statsdesigns"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
	"github.com/elentok/gx/tickets/ticketmigrate"
	"github.com/elentok/gx/tickets/ticketspec"
)

// buildDesigns is the Design section. It reads the fields saved on each map and
// the tickets of all its Slices, never a transcript (ADR 0041).
func buildDesigns(all []ticketmigrate.StoreEpic, win limits.StatsWindow, project string) statsdesigns.StatsDesigns {
	impls := map[[2]string]tickets.Epic{}
	for _, se := range all {
		if !se.Epic.IsMap {
			impls[[2]string{se.Project, se.Epic.Name}] = se.Epic
		}
	}
	out := statsdesigns.StatsDesigns{Rows: []statsdesigns.StatsDesignRow{}}
	var current, baseline []statsdesigns.StatsDesignRow
	for _, se := range all {
		if project != "" && se.Project != project {
			continue
		}
		// A listed Slice missing from the store adds nothing.
		var built []tickets.Epic
		for _, entry := range se.Epic.Slices {
			if slice, ok := impls[[2]string{se.Project, entry.Epic}]; ok {
				built = append(built, slice)
			}
		}
		hasImpl := len(built) > 0
		if !finishedDesign(se.Epic, hasImpl) {
			continue
		}
		row := designRow(se.Project, se.Epic)
		if hasImpl {
			addImpl(&row, se.Epic, built)
		}
		// Earlier Designs without writer subagents cost far less per ticket.
		if row.BeforeChange && len(row.Writers) > 0 {
			baseline = append(baseline, row)
		}
		if win.Bucket(se.Epic.CompletedAt) < 0 {
			continue
		}
		out.Rows = append(out.Rows, row)
		if !row.BeforeChange {
			current = append(current, row)
		}
	}
	slices.SortFunc(out.Rows, func(a, b statsdesigns.StatsDesignRow) int {
		return cmp.Or(cmp.Compare(a.Project, b.Project), cmp.Compare(a.Map, b.Map))
	})
	out.Medians, out.WriterMedians = rowMedians(current)
	out.BeforeChange.Designs = len(baseline)
	out.BeforeChange.Medians, out.BeforeChange.WriterMedians = rowMedians(baseline)
	return out
}

// rowMedians are the medians over the rows' values and over all their writers.
func rowMedians(rows []statsdesigns.StatsDesignRow) (statsdesigns.StatsDesignValues, statsdesigns.StatsDesignWriter) {
	var values []statsdesigns.StatsDesignValues
	var writers []statsdesigns.StatsDesignWriter
	for _, r := range rows {
		values = append(values, r.Values)
		writers = append(writers, r.Writers...)
	}
	return medianValues(values), medianWriter(writers)
}

// finishedDesign: a map at Branch or Done that has saved numbers, or one with no
// gx version whose tickets were published, so a past Design with nothing left to
// measure still shows.
func finishedDesign(e tickets.Epic, hasImpl bool) bool {
	step := tickets.DesignStep(e.DesignStep)
	saved := e.DesignGxVersion != "" || e.DesignStepStats != nil || e.DesignWriterStats != nil || e.DesignFaults != nil
	past := e.DesignGxVersion == "" && hasImpl
	return e.IsMap && (saved || past) && (step == tickets.StepBranch || step == tickets.StepDone)
}

func number[T int | float64](v T) *float64 {
	f := float64(v)
	return &f
}

func optNumber[T int | float64](v *T) *float64 {
	if v == nil {
		return nil
	}
	return number(*v)
}

// ratio is n/of, absent when there is nothing to divide by.
func ratio(n float64, of int) *float64 {
	if of == 0 {
		return nil
	}
	return number(n / float64(of))
}

// designRow is what the map's own saved fields say.
func designRow(project string, m tickets.Epic) statsdesigns.StatsDesignRow {
	row := statsdesigns.StatsDesignRow{Project: project, Map: m.Name, GxVersion: m.DesignGxVersion, BeforeChange: m.DesignGxVersion == ""}
	v := &row.Values
	if s := m.DesignStepStats; s != nil {
		v.Spec, v.ClaimCheck = designStep(s.Spec), designStep(s.ClaimCheck)
		v.Review, v.TicketWriting = designStep(s.Review), designStep(s.TicketWriting)
	}
	if f := m.DesignFaults; f != nil {
		v.Faults = statsdesigns.StatsDesignFaults{
			FailedWriters: optNumber(f.FailedWriters), RestartedWriters: optNumber(f.RestartedWriters),
			RefusedHandIns: optNumber(f.RefusedHandIns), SpecRedrafts: optNumber(f.SpecRedrafts),
			ReviewFindings: optNumber(f.ReviewFindings), ScopeFindings: optNumber(f.ScopeFindings),
			WrongClaims: optNumber(f.WrongClaims),
		}
	}
	for _, w := range m.DesignWriterStats {
		row.Writers = append(row.Writers, statsdesigns.StatsDesignWriter{
			Writer: w.Writer, Tickets: optNumber(w.Tickets), Seconds: optNumber(w.Seconds),
			Cost: optNumber(w.Cost), PeakContext: optNumber(w.PeakContext), ToolCalls: optNumber(w.ToolCalls),
		})
	}
	return row
}

func designStep(s *schema.DesignStepStat) statsdesigns.StatsDesignStep {
	if s == nil {
		return statsdesigns.StatsDesignStep{}
	}
	return statsdesigns.StatsDesignStep{Seconds: optNumber(s.Seconds), Cost: number(s.Cost), Tokens: number(s.Tokens)}
}

// perTicket divides the sum over the Design's measured steps by the published
// tickets. A missing spec step makes the sum unknown: only the claim check is
// measured without a spec mark, so the rest of the Design is not in it. A step
// that was run and lacks the value does too. Any other step that was not
// measured adds nothing: the Design had none, or its time and cost are inside
// the step before it.
func perTicket(v statsdesigns.StatsDesignValues, published int, value func(statsdesigns.StatsDesignStep) *float64) *float64 {
	if v.Spec == (statsdesigns.StatsDesignStep{}) {
		return nil
	}
	var sum float64
	for _, s := range []statsdesigns.StatsDesignStep{v.Spec, v.ClaimCheck, v.Review, v.TicketWriting} {
		if s == (statsdesigns.StatsDesignStep{}) {
			continue
		}
		n := value(s)
		if n == nil {
			return nil
		}
		sum += *n
	}
	return ratio(sum, published)
}

// published: the tickets the Design wrote, not the ones its run added.
func published(built []tickets.Epic) int {
	n := 0
	for _, slice := range built {
		for _, tk := range slice.Tickets {
			switch schema.TicketType(tk.Type) {
			case schema.TypeVerify, schema.TypeCodeReview, schema.TypeMerge, schema.TypeInvestigate, schema.TypeConflictResolution, schema.TypeMockReview:
				continue
			}
			if tk.Parent == nil {
				n++
			}
		}
	}
	return n
}

// addImpl fills what the Slices' tickets say: the per-ticket values and the
// build quality, summed over every Slice. A code-review fix ticket is no
// implementation ticket and pairs with its parent inside its own Slice.
func addImpl(row *statsdesigns.StatsDesignRow, m tickets.Epic, built []tickets.Epic) {
	v := &row.Values
	n := published(built)
	v.PublishedTickets = number(n)
	v.SecondsPerTicket = perTicket(*v, n, func(s statsdesigns.StatsDesignStep) *float64 { return s.Seconds })
	v.CostPerTicket = perTicket(*v, n, func(s statsdesigns.StatsDesignStep) *float64 { return s.Cost })

	var base, fixes, done, paused, deviated, sized, overrun, costed int
	var cost float64
	for _, slice := range built {
		parents := slice.ForkParents()
		for _, tk := range slice.Tickets {
			if schema.TicketType(tk.Type) != schema.TypeImplement {
				continue
			}
			if parents.IsReviewFix(tk) {
				fixes++
				continue
			}
			base++
			if !tk.IsDone() {
				continue
			}
			done++
			if pausedWithQuestion(tk) {
				paused++
			}
			if deviates(tk.Body) {
				deviated++
			}
			if tk.ActualContextWindow > 0 && tk.ExpectedContextWindow > 0 {
				sized++
				if work, _ := ticketspec.Work(tk); ticketspec.IsOverrun(work, tk.ExpectedContextWindow) {
					overrun++
				}
			}
			if tk.TotalTokens != nil {
				costed++
				cost += tk.ActualCost
			}
		}
	}
	q := &v.Quality
	q.PausedShare, q.DeviationShare = ratio(float64(paused), done), ratio(float64(deviated), done)
	q.OverrunShare = ratio(float64(overrun), sized)
	q.FixesPerTicket = ratio(float64(fixes), base)
	// A Design with no version predates the saved numbers, and its tickets'
	// cost stamps may be at old prices: the migration recomputed its cost.
	if m.DesignGxVersion != "" {
		q.BuildCostPerTicket = ratio(cost, costed)
	} else {
		q.BuildCostPerTicket = optNumber(m.DesignBuildCost)
	}
}

// questionPauses are the pause reasons that put a question to a person, for a
// ticket that has no log.
var questionPauses = []string{
	"zero-commit", "blocked-pane", "self-reported", "ambiguous-base",
	"stranded-commits", "background-task-gate", "model-mismatch",
}

func pausedWithQuestion(tk tickets.Ticket) bool {
	if events, err := ticketlog.ReadLog(tk.FilePath()); err == nil && len(events) > 0 {
		return slices.ContainsFunc(events, func(e ticketlog.LogEvent) bool { return e.Type == ticketlog.EventPauseQuestion })
	}
	return tk.Friction != nil && slices.ContainsFunc(questionPauses, func(reason string) bool {
		return tk.Friction.PausesByReason[reason] > 0
	})
}

var noDeviationRe = regexp.MustCompile(`(?i)^[-*\s]*(none|nothing|n/a)\b`)

func deviates(body string) bool {
	text := schema.Section(body, schema.SpecDeviationsHeading)
	return text != "" && !noDeviationRe.MatchString(text)
}

// median is over the rows that have the value, and absent when none has it.
func median[T any](rows []T, value func(T) *float64) *float64 {
	var have []float64
	for _, r := range rows {
		if p := value(r); p != nil {
			have = append(have, *p)
		}
	}
	if len(have) == 0 {
		return nil
	}
	slices.Sort(have)
	return number((have[(len(have)-1)/2] + have[len(have)/2]) / 2)
}

func medianValues(rows []statsdesigns.StatsDesignValues) statsdesigns.StatsDesignValues {
	type values = statsdesigns.StatsDesignValues
	of := func(value func(values) *float64) *float64 { return median(rows, value) }
	return values{
		PublishedTickets: of(func(v values) *float64 { return v.PublishedTickets }),
		SecondsPerTicket: of(func(v values) *float64 { return v.SecondsPerTicket }),
		CostPerTicket:    of(func(v values) *float64 { return v.CostPerTicket }),

		Spec:          medianStep(rows, func(v values) statsdesigns.StatsDesignStep { return v.Spec }),
		ClaimCheck:    medianStep(rows, func(v values) statsdesigns.StatsDesignStep { return v.ClaimCheck }),
		Review:        medianStep(rows, func(v values) statsdesigns.StatsDesignStep { return v.Review }),
		TicketWriting: medianStep(rows, func(v values) statsdesigns.StatsDesignStep { return v.TicketWriting }),

		Faults: statsdesigns.StatsDesignFaults{
			FailedWriters:    of(func(v values) *float64 { return v.Faults.FailedWriters }),
			RestartedWriters: of(func(v values) *float64 { return v.Faults.RestartedWriters }),
			RefusedHandIns:   of(func(v values) *float64 { return v.Faults.RefusedHandIns }),
			SpecRedrafts:     of(func(v values) *float64 { return v.Faults.SpecRedrafts }),
			ReviewFindings:   of(func(v values) *float64 { return v.Faults.ReviewFindings }),
			ScopeFindings:    of(func(v values) *float64 { return v.Faults.ScopeFindings }),
			WrongClaims:      of(func(v values) *float64 { return v.Faults.WrongClaims }),
		},
		Quality: statsdesigns.StatsDesignQuality{
			PausedShare:        of(func(v values) *float64 { return v.Quality.PausedShare }),
			DeviationShare:     of(func(v values) *float64 { return v.Quality.DeviationShare }),
			OverrunShare:       of(func(v values) *float64 { return v.Quality.OverrunShare }),
			FixesPerTicket:     of(func(v values) *float64 { return v.Quality.FixesPerTicket }),
			BuildCostPerTicket: of(func(v values) *float64 { return v.Quality.BuildCostPerTicket }),
		},
	}
}

func medianStep(rows []statsdesigns.StatsDesignValues, step func(statsdesigns.StatsDesignValues) statsdesigns.StatsDesignStep) statsdesigns.StatsDesignStep {
	of := func(value func(statsdesigns.StatsDesignStep) *float64) *float64 {
		return median(rows, func(v statsdesigns.StatsDesignValues) *float64 { return value(step(v)) })
	}
	return statsdesigns.StatsDesignStep{
		Seconds: of(func(s statsdesigns.StatsDesignStep) *float64 { return s.Seconds }),
		Cost:    of(func(s statsdesigns.StatsDesignStep) *float64 { return s.Cost }),
		Tokens:  of(func(s statsdesigns.StatsDesignStep) *float64 { return s.Tokens }),
	}
}

// medianWriter leaves Writer zero: a median is no one writer's number.
func medianWriter(rows []statsdesigns.StatsDesignWriter) statsdesigns.StatsDesignWriter {
	type writer = statsdesigns.StatsDesignWriter
	of := func(value func(writer) *float64) *float64 { return median(rows, value) }
	return writer{
		Writer:      0,
		Tickets:     of(func(w writer) *float64 { return w.Tickets }),
		Seconds:     of(func(w writer) *float64 { return w.Seconds }),
		Cost:        of(func(w writer) *float64 { return w.Cost }),
		PeakContext: of(func(w writer) *float64 { return w.PeakContext }),
		ToolCalls:   of(func(w writer) *float64 { return w.ToolCalls }),
	}
}
