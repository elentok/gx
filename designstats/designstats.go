// Package designstats measures the time, cost and tokens of each step of a
// Design from its agents' transcripts. It writes nothing.
package designstats

import (
	"math"
	"slices"
	"time"

	"github.com/elentok/gx/tickets/schema"
)

type stepName int

const (
	noStep stepName = iota
	specStep
	reviewStep
	writingStep
	chartStep
	ticketsStep
	specGrillStep
	findingsGrillStep
	numSteps
)

type span struct{ from, to time.Time }

// window is one step's part of the Design, from its mark to the next one.
type window struct {
	step stepName
	span
}

func measureAgents(agents []agent, m marks) schema.DesignStats {
	windows := m.windows()

	var steps [numSteps]schema.DesignStepStat
	types := map[string]*schema.DesignStepStat{}
	var claim schema.DesignStepStat
	var has [numSteps]bool
	var mainBusy []span
	var hasClaim bool
	var busy, claimBusy []span
	seen := map[string]bool{}

	for _, a := range agents {
		if a.id != "" && slices.Contains(m.steps.ClaimAgents, a.id) {
			hasClaim = true
			claimBusy = append(claimBusy, a.busy()...)
			for _, r := range a.responses {
				if firstSight(seen, r.id) {
					addResponse(&claim, r)
				}
			}
			continue
		}
		if !m.covers(a) {
			continue
		}
		busy = append(busy, a.busy()...)
		if a.kind == mainAgent {
			mainBusy = append(mainBusy, a.busy()...)
		}
		own := a.step(windows)
		for _, r := range a.responses {
			at := own
			if a.kind == mainAgent {
				at = stepAt(windows, r.at)
			}
			// A spec agent that is continued after the review started amends the spec.
			if a.kind == specAgent && !m.review.IsZero() && !r.at.Before(m.review) {
				at = reviewStep
			}
			if at == noStep || !firstSight(seen, r.id) {
				continue
			}
			has[at] = true
			addResponse(&steps[at], r)
			if at == ticketsStep {
				typ := m.ticketType(r.at)
				if types[typ] == nil {
					types[typ] = &schema.DesignStepStat{}
				}
				addResponse(types[typ], r)
			}
		}
	}

	claimSeconds := unionSeconds(claimBusy)
	var secs [numSteps]float64
	for _, w := range windows {
		// The union with the claim check, less the claim check, is the window's
		// time outside it.
		cut := slices.Clone(claimBusy)
		for i := range cut {
			cut[i] = cut[i].within(w.span)
		}
		inClaim := unionSeconds(cut)
		for _, b := range busy {
			cut = append(cut, b.within(w.span))
		}
		secs[w.step] += unionSeconds(cut) - inClaim
		has[w.step] = true
	}
	for step := range secs {
		if containsStep(windows, stepName(step)) {
			seconds := int(math.Round(secs[step]))
			steps[step].Seconds = &seconds
		}
	}
	for typ, stat := range types {
		var cut []span
		for _, tw := range m.tickets {
			if tw.typ == typ {
				for _, b := range mainBusy {
					cut = append(cut, b.within(tw.span))
				}
			}
		}
		seconds := int(math.Round(unionSeconds(cut)))
		stat.Seconds = &seconds
	}
	if other := types[otherType]; other != nil {
		seconds := int(math.Round(m.outsideTickets(windows, mainBusy)))
		other.Seconds = &seconds
	}

	out := schema.DesignStats{Timed: m.timed}
	for name, dst := range map[stepName]**schema.DesignStepStat{
		specStep: &out.Steps.Spec, reviewStep: &out.Steps.Review, writingStep: &out.Steps.TicketWriting,
		chartStep: &out.Steps.Chart, ticketsStep: &out.Steps.Tickets,
		specGrillStep: &out.Steps.SpecGrilling, findingsGrillStep: &out.Steps.FindingsGrilling,
	} {
		if has[name] {
			*dst = &steps[name]
		}
	}
	if len(types) > 0 {
		out.Steps.TicketTypes = types
	}
	if hasClaim {
		seconds := int(math.Round(claimSeconds))
		claim.Seconds = &seconds
		out.Steps.ClaimCheck = &claim
	}
	return out
}

// firstSight reports whether a response is still to be counted: a resumed
// session's transcript repeats the earlier one's messages.
func firstSight(seen map[string]bool, id string) bool {
	if id == "" {
		return true
	}
	if seen[id] {
		return false
	}
	seen[id] = true
	return true
}

// covers reports whether a is part of the Design: any main session, or a
// subagent started within it.
func (m marks) covers(a agent) bool {
	return !m.spec.IsZero() && (a.kind == mainAgent || (span{m.spec, m.end}).contains(a.start()))
}

// within is s cut to w, empty when they do not overlap.
func (s span) within(w span) span {
	if s.from.Before(w.from) {
		s.from = w.from
	}
	if s.to.After(w.to) {
		s.to = w.to
	}
	if s.to.Before(s.from) {
		s.to = s.from
	}
	return s
}

func (s span) contains(t time.Time) bool {
	return !t.Before(s.from) && !t.After(s.to)
}

func unionSeconds(spans []span) float64 {
	sorted := slices.Clone(spans)
	slices.SortFunc(sorted, func(a, b span) int { return a.from.Compare(b.from) })
	var total time.Duration
	var end time.Time
	for _, s := range sorted {
		if s.from.Before(end) {
			s.from = end
		}
		if s.to.After(s.from) {
			total += s.to.Sub(s.from)
			end = s.to
		}
	}
	return total.Seconds()
}

func stepAt(windows []window, t time.Time) stepName {
	for i, w := range windows {
		last := i == len(windows)-1
		if !t.Before(w.from) && (t.Before(w.to) || last && t.Equal(w.to)) {
			return w.step
		}
	}
	return noStep
}

func addResponse(s *schema.DesignStepStat, r response) {
	s.Cost += r.cost
	s.Tokens += r.tokens
	s.Models = s.Models.Add(r.model, r.cost)
}

func containsStep(windows []window, step stepName) bool {
	return slices.ContainsFunc(windows, func(w window) bool { return w.step == step })
}

// otherType holds the tickets step's work done while no Design ticket was open.
const otherType = "other"

// ticketType is the type of the Design ticket that was open at t, otherType
// when none was. Where tickets overlap, the one claimed first wins.
func (m marks) ticketType(t time.Time) string {
	for _, tw := range m.tickets {
		if tw.contains(t) {
			return tw.typ
		}
	}
	return otherType
}

// outsideTickets is the seconds of busy in the tickets step while no Design
// ticket was open.
func (m marks) outsideTickets(windows []window, busy []span) float64 {
	var secs float64
	for _, w := range windows {
		if w.step != ticketsStep {
			continue
		}
		var open []span
		for _, tw := range m.tickets {
			open = append(open, tw.within(w.span))
		}
		// The union with the open tickets, less the open tickets, is the time
		// outside them.
		all := slices.Clone(open)
		for _, b := range busy {
			all = append(all, b.within(w.span))
		}
		secs += unionSeconds(all) - unionSeconds(open)
	}
	return secs
}
