package epics

import (
	"cmp"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstats"
	"github.com/elentok/gx/tickets/oneoff"
	"github.com/elentok/gx/tickets/schema"
)

// EpicCosts serves the costs page of one Design and its Slices, or of one loop
// epic that has no Design.
func (s *Epics) EpicCosts(w http.ResponseWriter, r *http.Request) {
	address := r.URL.Query().Get("address")
	root, err := queue.ParseRootRef(address)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	live, err := s.Projects.Epics(root.Project)
	var addrErr *tickets.AddressError
	if errors.As(err, &addrErr) {
		http.Error(w, "no epic "+address, http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	archived := s.archivedOrNone(root.Project)
	all := slices.Concat(live, archived)
	i := slices.IndexFunc(all, func(e tickets.Epic) bool { return e.Name == root.Epic })
	if i < 0 {
		http.Error(w, "no epic "+address, http.StatusNotFound)
		return
	}
	wire.WriteJSON(w, buildEpicCosts(root.Project, all[i], all, time.Now()))
}

// buildEpicCosts joins e with its Design (or, for a map, its Slices).
func buildEpicCosts(project string, e tickets.Epic, all []tickets.Epic, now time.Time) wire.EpicCosts {
	ref, design := findMap(project, e, all, nil, false)
	out := wire.EpicCosts{Address: queue.RootRef{Project: project, Epic: e.Name}.String(), Slices: []wire.SliceCosts{}}
	var members []tickets.Epic
	if ref == nil {
		members = []tickets.Epic{e}
	} else {
		out.Address = ref.Address
		d := designCosts(ref.Address, design, now)
		addRetro(&d.Steps, &d.Cost, &d.AgentTime, &d.Partial, retroStat(project, design, all))
		out.Design = &d
		out.TotalCost, out.TotalAgentTime, out.TotalWallClock = d.Cost, d.AgentTime, d.WallClock
		out.Partial = d.Partial
		for _, entry := range design.Slices {
			if i := slices.IndexFunc(all, func(x tickets.Epic) bool { return x.Name == entry.Epic }); i >= 0 {
				members = append(members, all[i])
			}
		}
	}
	for _, m := range members {
		sc := sliceCosts(project, m, now)
		retro := retroStat(project, m, all)
		var unstamped bool
		addRetro(&sc.Steps, &sc.Cost, &sc.AgentTime, &unstamped, retro)
		if sc.Tokens != nil && retro.stat.Tokens > 0 {
			tokens := *sc.Tokens + retro.stat.Tokens
			sc.Tokens = &tokens
		}
		out.Partial = out.Partial || unstamped
		if ref != nil {
			for _, entry := range design.Slices {
				if entry.Epic == m.Name {
					sc.Title = entry.Title
				}
			}
		}
		out.Slices = append(out.Slices, sc)
		out.TotalCost += sc.Cost
		out.TotalAgentTime += sc.AgentTime
		out.TotalWallClock += sc.WallClock
		out.HadCodex = out.HadCodex || sc.HadCodex
		out.Partial = out.Partial || sc.Tokens == nil
	}
	return out
}

func designCosts(address string, m tickets.Epic, now time.Time) wire.DesignCosts {
	d := wire.DesignCosts{Address: address}
	var stats schema.DesignStepStats
	if m.DesignStepStats != nil {
		stats = *m.DesignStepStats
	}
	// The parts gx cannot measure yet stay in the list with no numbers.
	parts := []struct {
		key, label string
		stat       *schema.DesignStepStat
	}{
		{"chart", "Charting", stats.Chart},
		{"tickets", "Tickets by type", stats.Tickets},
		{"spec", "Spec", stats.Spec},
		{"spec_grilling", "Spec grilling", stats.SpecGrilling},
		{"claim_check", "Claim check", stats.ClaimCheck},
		{"review", "Spec review", stats.Review},
		{"findings_grilling", "Findings grilling", stats.FindingsGrilling},
		{"ticket_writing", "Creating tickets", stats.TicketWriting},
	}
	for _, p := range parts {
		step := wire.CostStep{Key: p.key, Label: p.label}
		if p.stat == nil {
			d.Partial = true
		} else {
			cost, tokens := p.stat.Cost, int64(p.stat.Tokens)
			step.Cost, step.Tokens, step.Seconds = &cost, &tokens, p.stat.Seconds
			step.Models = modelCosts(p.stat.Models)
			d.Cost += cost
			if p.stat.Seconds != nil {
				d.AgentTime += *p.stat.Seconds
			}
		}
		d.Steps = append(d.Steps, step)
		if p.key == "tickets" {
			d.Steps = append(d.Steps, ticketTypeSteps(stats.TicketTypes)...)
		}
	}
	if !m.DesignStartedAt.IsZero() {
		end := m.CompletedAt
		if end.IsZero() {
			end = now
		}
		d.WallClock = int(end.Sub(m.DesignStartedAt).Seconds())
	}
	if f := m.DesignFaults; f != nil {
		d.Faults = map[string]int{}
		for k, v := range map[string]*int{
			"failed_writers": f.FailedWriters, "restarted_writers": f.RestartedWriters,
			"refused_hand_ins": f.RefusedHandIns, "spec_redrafts": f.SpecRedrafts,
			"review_findings": f.ReviewFindings, "scope_findings": f.ScopeFindings, "wrong_claims": f.WrongClaims,
		} {
			if v != nil {
				d.Faults[k] = *v
			}
		}
	}
	return d
}

func sliceCosts(project string, e tickets.Epic, now time.Time) wire.SliceCosts {
	sc := wire.SliceCosts{Address: queue.RootRef{Project: project, Epic: e.Name}.String(), Merged: !e.MergedAt.IsZero(), HadCodex: e.HadCodex}
	// A saved block is used when there is one; a running epic is summed live.
	steps := e.ImplStepStats
	live := epicstats.SumEpic(e)
	if steps.IsZero() {
		steps = live.Steps
	}
	sc.Tokens = e.TotalTokens
	sc.Cost = e.ActualCost
	if e.TotalTokens == nil {
		sc.Tokens, sc.Cost = live.TotalTokens, live.ActualCost
	}
	parts := []struct {
		key, label string
		stat       *schema.ImplStepStat
	}{
		{"implementation", "Implementation", steps.Implementation},
		{"code_review", "Code review", steps.CodeReview},
		{"code_review_fixes", "Code review fixes", steps.CodeReviewFixes},
		{"verify", "Verify", steps.Verify},
		{"verify_fixes", "Verify fixes", steps.VerifyFixes},
		{"merge", "Merge", steps.Merge},
		{"conflict_resolution", "Conflict resolution", steps.ConflictResolution},
		{"ci_fix", "CI fix", steps.CIFix},
	}
	for _, p := range parts {
		step := wire.CostStep{Key: p.key, Label: p.label}
		if p.stat != nil {
			n, secs, cost, tokens := p.stat.Tickets, p.stat.Seconds, p.stat.Cost, p.stat.Tokens
			step.Tickets, step.Seconds, step.Cost, step.Tokens = &n, &secs, &cost, &tokens
			step.Models = modelCosts(p.stat.Models)
			sc.AgentTime += secs
		}
		sc.Steps = append(sc.Steps, step)
	}
	if impl := steps.Implementation; impl != nil && impl.Cost > 0 {
		var fixes float64
		for _, f := range []*schema.ImplStepStat{steps.CodeReviewFixes, steps.VerifyFixes} {
			if f != nil {
				fixes += f.Cost
			}
		}
		ratio := fixes / impl.Cost
		sc.ReworkRatio = &ratio
	}
	if e.LinesAdded != nil && e.LinesRemoved != nil {
		changed := *e.LinesAdded + *e.LinesRemoved
		sc.LinesChanged = &changed
		if changed > 0 && sc.Cost > 0 {
			per := sc.Cost / (float64(changed) / 1000)
			sc.CostPer1kLines = &per
		}
	}
	if !e.QueuedAt.IsZero() {
		end := e.MergedAt
		if end.IsZero() {
			end = now
		}
		sc.WallClock = int(end.Sub(e.QueuedAt).Seconds())
	}
	return sc
}

// ticketTypeSteps lists the per-type estimates under the tickets step, in name
// order. They are part of the tickets step, so the totals leave them out.
func ticketTypeSteps(types map[string]*schema.DesignStepStat) []wire.CostStep {
	var out []wire.CostStep
	for _, typ := range slices.Sorted(maps.Keys(types)) {
		stat := types[typ]
		cost, tokens := stat.Cost, int64(stat.Tokens)
		out = append(out, wire.CostStep{
			Key: "tickets:" + typ, Label: typ, Cost: &cost, Tokens: &tokens, Seconds: stat.Seconds, Estimate: true,
			Models: modelCosts(stat.Models),
		})
	}
	return out
}

// retroStats is the sum of an epic's done Retros. Unstamped counts the ones
// with no token stamp, whose cost is unknown.
type retroStats struct {
	stat      schema.ImplStepStat
	unstamped int
}

// retroStat sums the done Retros of e. A Retro is a one-off, so it is found by
// its dedupe key in the one-offs epics, live or archived. A Retro run again
// with --force counts each time; a cancelled one does not count.
func retroStat(project string, e tickets.Epic, all []tickets.Epic) retroStats {
	keys := []string{oneoff.RetroKey(project, e.Name)}
	if e.BranchName != "" && e.BranchName != e.Name {
		keys = append(keys, oneoff.RetroKey(project, e.BranchName))
	}
	var r retroStats
	for _, o := range all {
		if !oneoff.IsOneOffsEpicName(o.Name) {
			continue
		}
		for _, t := range o.Tickets {
			if !t.IsDone() || !slices.Contains(keys, t.Unique) {
				continue
			}
			r.stat.Tickets++
			r.stat.Seconds += t.ElapsedTime
			if t.TotalTokens == nil {
				r.unstamped++
				continue
			}
			r.stat.Cost += t.ActualCost
			r.stat.Tokens += *t.TotalTokens
			r.stat.Models = r.stat.Models.Merge(t.ModelCosts)
		}
	}
	return r
}

// addRetro appends the Retro step and adds it to the totals. With no Retro the
// step stays empty, like any part with no ticket. An unstamped Retro shows its
// count and time only, and sets partial.
func addRetro(steps *[]wire.CostStep, cost *float64, agentTime *int, partial *bool, r retroStats) {
	step := wire.CostStep{Key: "retro", Label: "Retro"}
	if r.stat.Tickets > 0 {
		n, secs := r.stat.Tickets, r.stat.Seconds
		step.Tickets, step.Seconds = &n, &secs
		*agentTime += secs
		if r.unstamped == 0 {
			c, tok := r.stat.Cost, r.stat.Tokens
			step.Cost, step.Tokens = &c, &tok
			step.Models = modelCosts(r.stat.Models)
		} else {
			*partial = true
		}
		*cost += r.stat.Cost
	}
	*steps = append(*steps, step)
}

// modelCosts lists m by cost, the biggest first, and by name on a tie.
func modelCosts(m schema.ModelCosts) []wire.ModelCost {
	var out []wire.ModelCost
	for model, cost := range m {
		out = append(out, wire.ModelCost{Model: model, Cost: cost})
	}
	slices.SortFunc(out, func(a, b wire.ModelCost) int {
		if c := cmp.Compare(b.Cost, a.Cost); c != 0 {
			return c
		}
		return strings.Compare(a.Model, b.Model)
	})
	return out
}
