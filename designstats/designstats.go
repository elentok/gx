// Package designstats measures the time, cost and tokens of each step of a
// Design from its agents' transcripts. It writes nothing.
package designstats

import (
	"math"
	"slices"
	"time"

	"github.com/elentok/gx/tickets/schema"
)

// Step is one step's measurements.
type Step struct {
	// Seconds is the step's active time, nil when the step has no bounds.
	Seconds *int
	Cost    float64
	// Tokens counts input, output, cache read and cache write. A Codex input
	// already includes both cache counts.
	Tokens int
}

// Stats holds each step's measurements, nil for a step that cannot be measured,
// and the Design's writers and faults.
type Stats struct {
	Spec, ClaimCheck, Review, Writing *Step
	Writers                           schema.DesignWriterStats
	Faults                            schema.DesignFaults
	// Timed says whether the transcripts show where the Design's spec and ticket
	// writing started and that it ran on after the spec. Only Measure sets it.
	Timed bool
}

type stepName int

const (
	noStep stepName = iota
	specStep
	reviewStep
	writingStep
)

type span struct{ from, to time.Time }

// window is one step's part of the Design, from its mark to the next one.
type window struct {
	step stepName
	span
}

// MeasureClaude measures the Design map project:mapName from its Claude main
// transcripts. Each one's subagent transcripts are read too.
func MeasureClaude(mains []string, project, mapName string) (Stats, error) {
	agents, err := readAgents(mains)
	if err != nil {
		return Stats{}, err
	}
	return measureAgents(agents, project, mapName), nil
}

func measureAgents(agents []agent, project, mapName string) Stats {
	m := findMarks(agents, project, mapName)
	windows := m.windows()

	var steps [writingStep + 1]Step
	var claim Step
	var has [writingStep + 1]bool
	var hasClaim bool
	var busy, claimBusy []span
	seen := map[string]bool{}

	for _, a := range agents {
		if a.kind == claimAgent {
			hasClaim = true
			claimBusy = append(claimBusy, a.busy()...)
			for _, r := range a.responses {
				if firstSight(seen, r.id) {
					claim.add(r)
				}
			}
			continue
		}
		if !m.covers(a) {
			continue
		}
		busy = append(busy, a.busy()...)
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
			steps[at].add(r)
		}
	}

	claimSeconds := unionSeconds(claimBusy)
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
		seconds := int(math.Round(unionSeconds(cut) - inClaim))
		steps[w.step].Seconds, has[w.step] = &seconds, true
	}

	var out Stats
	for name, dst := range map[stepName]**Step{specStep: &out.Spec, reviewStep: &out.Review, writingStep: &out.Writing} {
		if has[name] {
			*dst = &steps[name]
		}
	}
	if hasClaim {
		seconds := int(math.Round(claimSeconds))
		claim.Seconds = &seconds
		out.ClaimCheck = &claim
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

func (s *Step) add(r response) {
	s.Cost += r.cost
	s.Tokens += r.tokens
}
