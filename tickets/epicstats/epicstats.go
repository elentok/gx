// Package epicstats sums an epic's tickets' stats stamps. It sits outside
// tickets so that package stays under its size limits.
package epicstats

import (
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// Stats is the sum of an epic's done tickets' stats stamps, plus the
// friction of its cancelled tickets.
type Stats struct {
	// TotalTokens is nil unless every done ticket is stamped, so an epic never
	// shows an undercount; ActualCost is only meaningful with it.
	TotalTokens *int64
	ActualCost  float64
	HadCodex    bool
	Friction    schema.FrictionSummary
	// Steps splits the done tickets by implementation part. SumEpic fills it;
	// Sum leaves it empty.
	Steps schema.ImplStepStats
}

// SumEpic is Sum plus the per-part split, which needs the epic's fork parents
// to tell a code-review fix and a verify fix from an implementation ticket.
func SumEpic(e tickets.Epic) Stats {
	stats := Sum(e.Tickets)
	parents := e.ForkParents()
	for _, t := range e.Tickets {
		if !t.IsDone() {
			continue
		}
		part, ok := PartOf(parents, t)
		if !ok {
			continue
		}
		var tokens int64
		if t.TotalTokens != nil {
			tokens = *t.TotalTokens
		}
		stats.Steps.Add(part, t.ElapsedTime, t.ActualCost, tokens, t.ModelCosts)
	}
	return stats
}

// StepKey is the step key of an implementation part: the one list that ties
// the Epic costs card's parts to the spend step keys.
func StepKey(part schema.ImplPart) string {
	return map[schema.ImplPart]string{
		schema.PartImplementation:     schema.KeyImplementation,
		schema.PartCodeReview:         schema.KeyCodeReview,
		schema.PartCodeReviewFixes:    schema.KeyCodeReviewFixes,
		schema.PartVerify:             schema.KeyVerify,
		schema.PartVerifyFixes:        schema.KeyVerifyFixes,
		schema.PartMerge:              schema.KeyMerge,
		schema.PartConflictResolution: schema.KeyConflictResolution,
		schema.PartCIFix:              schema.KeyCIFix,
	}[part]
}

// PartOf is the part of the Epic costs card that t belongs to; ok is false for
// a ticket type with no part. parents is t's epic's fork-parent lookup.
func PartOf(parents tickets.ForkParents, t tickets.Ticket) (schema.ImplPart, bool) {
	switch schema.TicketType(t.Type) {
	case schema.TypeImplement:
		switch {
		case parents.IsReviewFix(t):
			return schema.PartCodeReviewFixes, true
		case parents.IsVerifyFix(t):
			return schema.PartVerifyFixes, true
		}
		return schema.PartImplementation, true
	case schema.TypeCodeReview:
		return schema.PartCodeReview, true
	case schema.TypeVerify:
		return schema.PartVerify, true
	case schema.TypeMerge:
		return schema.PartMerge, true
	case schema.TypeConflictResolution:
		return schema.PartConflictResolution, true
	case schema.TypeCIFix:
		return schema.PartCIFix, true
	}
	return 0, false
}

// Sum adds up the stamps of the done tickets in ts. Friction also
// counts cancelled tickets, so the epic agrees with the Stats page.
func Sum(ts []tickets.Ticket) Stats {
	var stats Stats
	var tokens int64
	var frictions []schema.FrictionSummary
	done, allStamped := 0, true
	for _, t := range ts {
		if t.IsCancelled() && t.Friction != nil {
			frictions = append(frictions, *t.Friction)
		}
		if !t.IsDone() {
			continue
		}
		done++
		stats.HadCodex = stats.HadCodex || t.HadCodex
		if t.Friction != nil {
			frictions = append(frictions, *t.Friction)
		}
		if t.TotalTokens == nil {
			allStamped = false
			continue
		}
		tokens += *t.TotalTokens
		stats.ActualCost += t.ActualCost
	}
	if done > 0 && allStamped {
		stats.TotalTokens = &tokens
	} else {
		stats.ActualCost = 0
	}
	stats.Friction = schema.SumFriction(frictions...)
	return stats
}

// Fields is the stamp for the epic's ticket.md: tokens and cost only when
// TotalTokens is set, the Codex marker only when true.
func (s Stats) Fields() map[string]any {
	fields := map[string]any{"friction": s.Friction}
	if s.TotalTokens != nil {
		fields["total_tokens"] = *s.TotalTokens
		fields["actual_cost"] = s.ActualCost
	}
	if s.HadCodex {
		fields["had_codex"] = true
	}
	if !s.Steps.IsZero() {
		fields["impl_step_stats"] = s.Steps
	}
	return fields
}
