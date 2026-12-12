package metrics

import (
	"fmt"
	"sort"
	"time"

	"github.com/elentok/gx/transcript"
)

// ClaudeObservation is one recorded assistant line plus the file it came from.
type ClaudeObservation struct {
	// Source is the transcript path, kept so root attribution can use it later.
	Source      string
	Observation transcript.ClaudeResponseObservation
	// Roots are the root conversation IDs this copy's location and recorded
	// session identity point to. Empty when the copy has no usable evidence.
	Roots []string
}

// ClaudeResponse is one reconciled response: one request ID and message ID pair.
type ClaudeResponse struct {
	RequestID string
	MessageID string
	// Sources lists every file that held a copy, sorted and without repeats.
	Sources []string
	// Roots is the union of every copy's root evidence, sorted. One entry is
	// an established root; none is missing lineage, several is conflicting.
	Roots []string
	// At is the earliest recorded timestamp of any copy.
	At time.Time
	// Day is At's local calendar day, "2006-01-02".
	Day string
	// Usage is the whole payload of the copy with the most output tokens,
	// except that At is the earliest timestamp.
	Usage   transcript.Usage
	CostUSD float64
}

// ClaudeCoverage reports usage that could not be attributed to a response.
type ClaudeCoverage struct {
	// IncompleteDays are local days that lost a contribution, sorted.
	IncompleteDays []string
	// UnknownDay is true when a lost contribution had no recorded time.
	UnknownDay bool
}

// ClaudeReconciliation is the corrected view of a set of observations.
type ClaudeReconciliation struct {
	Responses []ClaudeResponse
	Coverage  ClaudeCoverage
}

type claudePair struct{ request, message string }

// ReconcileClaudeResponses keeps one response per request ID and message ID
// pair, however many files or streaming snapshots held it. A line missing
// either ID can't be matched safely, so it adds no spend and marks its day
// (in loc) as incompletely covered. The result doesn't depend on input order.
func ReconcileClaudeResponses(observations []ClaudeObservation, loc *time.Location) ClaudeReconciliation {
	groups := map[claudePair][]ClaudeObservation{}
	incomplete := map[string]bool{}
	var result ClaudeReconciliation
	for _, o := range observations {
		r := o.Observation
		if r.RequestID == "" || r.MessageID == "" {
			if r.Usage.At.IsZero() {
				result.Coverage.UnknownDay = true
			} else {
				incomplete[r.Usage.At.In(loc).Format(time.DateOnly)] = true
			}
			continue
		}
		key := claudePair{r.RequestID, r.MessageID}
		groups[key] = append(groups[key], o)
	}
	for day := range incomplete {
		result.Coverage.IncompleteDays = append(result.Coverage.IncompleteDays, day)
	}
	sort.Strings(result.Coverage.IncompleteDays)

	for key, group := range groups {
		resp := ClaudeResponse{RequestID: key.request, MessageID: key.message}
		best := group[0].Observation.Usage
		seen := map[string]bool{}
		roots := map[string]bool{}
		for _, o := range group {
			for _, r := range o.Roots {
				roots[r] = true
			}
			if !seen[o.Source] {
				seen[o.Source] = true
				resp.Sources = append(resp.Sources, o.Source)
			}
			u := o.Observation.Usage
			if !u.At.IsZero() && (resp.At.IsZero() || u.At.Before(resp.At)) {
				resp.At = u.At
			}
			if claudePayloadWins(u, best) {
				best = u
			}
		}
		sort.Strings(resp.Sources)
		for r := range roots {
			resp.Roots = append(resp.Roots, r)
		}
		sort.Strings(resp.Roots)
		best.At = resp.At
		resp.Usage = best
		resp.CostUSD = TurnCost(best)
		if !resp.At.IsZero() {
			resp.Day = resp.At.In(loc).Format(time.DateOnly)
		} else {
			result.Coverage.UnknownDay = true
		}
		result.Responses = append(result.Responses, resp)
	}
	sort.Slice(result.Responses, func(i, j int) bool {
		a, b := result.Responses[i], result.Responses[j]
		if a.RequestID != b.RequestID {
			return a.RequestID < b.RequestID
		}
		return a.MessageID < b.MessageID
	})
	return result
}

// claudePayloadWins reports whether u should replace cur: more output wins,
// and a fixed field order breaks ties so the choice ignores input order.
func claudePayloadWins(u, cur transcript.Usage) bool {
	if u.OutputTokens != cur.OutputTokens {
		return u.OutputTokens > cur.OutputTokens
	}
	return claudePayloadKey(u) > claudePayloadKey(cur)
}

func claudePayloadKey(u transcript.Usage) string {
	return fmt.Sprintf("%s|%020d|%020d|%020d|%020d|%020d", u.Model, u.InputTokens,
		u.CacheCreationInputTokens, u.CacheCreation1hInputTokens, u.CacheCreation5mInputTokens, u.CacheReadInputTokens)
}
