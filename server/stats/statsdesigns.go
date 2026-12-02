package stats

import (
	"cmp"
	"reflect"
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
// the tickets of its -impl epic, never a transcript (ADR 0041).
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
		impl, hasImpl := impls[[2]string{se.Project, se.Epic.Name + tickets.ImplEpicSuffix}]
		if !finishedDesign(se.Epic, hasImpl) {
			continue
		}
		row := designRow(se.Project, se.Epic)
		if hasImpl {
			addImpl(&row, se.Epic, impl)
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
	return medians(values), medians(writers)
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
// tickets. A step that was run and lacks the value makes the sum unknown; a
// step that was not measured at all, as a Design with no claim check, adds
// nothing.
func perTicket(v statsdesigns.StatsDesignValues, published int, value func(statsdesigns.StatsDesignStep) *float64) *float64 {
	var sum float64
	measured := false
	for _, s := range []statsdesigns.StatsDesignStep{v.Spec, v.ClaimCheck, v.Review, v.TicketWriting} {
		if s == (statsdesigns.StatsDesignStep{}) {
			continue
		}
		n := value(s)
		if n == nil {
			return nil
		}
		sum, measured = sum+*n, true
	}
	if !measured {
		return nil
	}
	return ratio(sum, published)
}

// published: the tickets the Design wrote, not the ones its run added.
func published(impl tickets.Epic) int {
	n := 0
	for _, tk := range impl.Tickets {
		switch schema.TicketType(tk.Type) {
		case schema.TypeVerify, schema.TypeCodeReview, schema.TypeMerge, schema.TypeInvestigate, schema.TypeConflictResolution:
			continue
		}
		if tk.Parent == nil {
			n++
		}
	}
	return n
}

// addImpl fills what the -impl tickets say: the per-ticket values and the build
// quality. A code-review fix ticket is no implementation ticket.
func addImpl(row *statsdesigns.StatsDesignRow, m, impl tickets.Epic) {
	v := &row.Values
	n := published(impl)
	v.PublishedTickets = number(n)
	v.SecondsPerTicket = perTicket(*v, n, func(s statsdesigns.StatsDesignStep) *float64 { return s.Seconds })
	v.CostPerTicket = perTicket(*v, n, func(s statsdesigns.StatsDesignStep) *float64 { return s.Cost })

	parents := impl.ForkParents()
	var base, fixes, done, paused, deviated, sized, overrun, costed int
	var cost float64
	for _, tk := range impl.Tickets {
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

// medians is, field by field, the median of the items that have the field. T is
// a struct of *float64 fields and of structs like it; other fields stay zero.
func medians[T any](items []T) T {
	var out T
	values := make([]reflect.Value, len(items))
	for i := range items {
		values[i] = reflect.ValueOf(items[i])
	}
	setMedians(reflect.ValueOf(&out).Elem(), values)
	return out
}

func setMedians(out reflect.Value, items []reflect.Value) {
	for f := range out.NumField() {
		field := out.Field(f)
		fields := make([]reflect.Value, len(items))
		for i, item := range items {
			fields[i] = item.Field(f)
		}
		if field.Kind() == reflect.Struct {
			setMedians(field, fields)
			continue
		}
		if field.Type() != reflect.TypeFor[*float64]() {
			continue
		}
		var have []float64
		for _, v := range fields {
			if p := v.Interface().(*float64); p != nil {
				have = append(have, *p)
			}
		}
		if len(have) == 0 {
			continue
		}
		slices.Sort(have)
		field.Set(reflect.ValueOf(number((have[(len(have)-1)/2] + have[len(have)/2]) / 2)))
	}
}
