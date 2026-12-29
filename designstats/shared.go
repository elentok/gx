package designstats

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

// Span is a stretch of time.
type Span struct{ From, To time.Time }

// DesignSteps is what a Design's transcripts show of the two steps that no
// single agent or window names: the Claim check and the Spec grilling.
type DesignSteps struct {
	// ClaimAgents are the ids of the claim-check subagents.
	ClaimAgents []string
	// ClaimResponses holds the Spend record ids of the Claude claim-check
	// agents' responses.
	ClaimResponses map[string]bool
	// SpecGrills are the spans where the Person answered the spec writer, clipped
	// to the spec step.
	SpecGrills []Span
}

// GrillAt reports whether t falls inside a Spec grilling window, [From, To).
func (d DesignSteps) GrillAt(t time.Time) bool {
	return slices.ContainsFunc(d.SpecGrills, func(g Span) bool { return !t.Before(g.From) && t.Before(g.To) })
}

// SessionSteps reads the main transcript at main and its subagents and returns
// the Claim check agents and Spec grilling windows they show. The Spend
// collector knows no map name, so only marks that agents alone show are used.
func SessionSteps(main string) (DesignSteps, error) {
	return (*Cache)(nil).SessionSteps(main)
}

// SessionSteps is the package's SessionSteps reading through the cache.
func (c *Cache) SessionSteps(main string) (DesignSteps, error) {
	agents, err := c.readAgents([]string{main})
	if err != nil {
		return DesignSteps{}, err
	}
	return findMarks(agents, "", "").steps, nil
}

// IsSpecAgent reports whether the subagent transcript at path is a spec writer run.
func IsSpecAgent(path string) bool {
	desc, err := description(strings.TrimSuffix(path, ".jsonl") + ".meta.json")
	return err == nil && subagentKind(desc) == specAgent
}

// DetectSteps finds the Claim check agents and the Spec grilling windows of a
// Design from its transcripts (main session and subagents). Both Epic costs
// (through Measure) and the Spend collector read these two steps from here.
func DetectSteps(agents []agent, m marks) DesignSteps {
	var out DesignSteps
	for _, a := range agents {
		if a.kind == claimAgent {
			out.ClaimAgents = append(out.ClaimAgents, a.id)
			for _, r := range a.responses {
				if r.record == "" {
					continue
				}
				if out.ClaimResponses == nil {
					out.ClaimResponses = map[string]bool{}
				}
				out.ClaimResponses[r.record] = true
			}
		}
	}
	if m.spec.IsZero() {
		return out
	}
	clip := span{m.spec, cmp.Or(m.review, m.writing, m.end)}
	add := func(s span) {
		if in := s.within(clip); in.to.After(in.from) {
			out.SpecGrills = append(out.SpecGrills, Span{in.from, in.to})
		}
	}
	var runs []span
	for _, a := range agents {
		if a.kind != specAgent {
			continue
		}
		runs = append(runs, span{a.start(), a.end()})
		for i := 1; i < len(a.lines); i++ {
			if a.lines[i].afterWait {
				add(span{a.lines[i-1].at, a.lines[i].at})
			}
		}
	}
	slices.SortFunc(runs, func(a, b span) int { return a.from.Compare(b.from) })
	for i := 1; i < len(runs); i++ {
		if runs[i].from.After(runs[i-1].to) {
			add(span{runs[i-1].to, runs[i].from})
		}
	}
	return out
}
