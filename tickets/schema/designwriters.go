package schema

import (
	"cmp"
	"slices"
)

// DesignWriterStat is one ticket writer's numbers, as the map's
// design_writer_stats lists them. A value that cannot be measured is nil.
type DesignWriterStat struct {
	Writer int `yaml:"writer" json:"writer"`
	// Tickets is how many tickets the writer was given.
	Tickets     *int     `yaml:"tickets,omitempty" json:"tickets,omitempty"`
	Seconds     *int     `yaml:"seconds,omitempty" json:"seconds,omitempty"`
	Cost        *float64 `yaml:"cost,omitempty" json:"cost,omitempty"`
	PeakContext *int     `yaml:"peak_context,omitempty" json:"peak_context,omitempty"`
	ToolCalls   *int     `yaml:"tool_calls,omitempty" json:"tool_calls,omitempty"`
}

// DesignWriterStats holds one entry per writer number, in number order.
type DesignWriterStats []DesignWriterStat

// Over is s laid over saved, as DesignStepStats.Over, writer by writer.
func (s DesignWriterStats) Over(saved DesignWriterStats) DesignWriterStats {
	out := slices.Clone(s)
	for _, old := range saved {
		i := slices.IndexFunc(out, func(w DesignWriterStat) bool { return w.Writer == old.Writer })
		if i < 0 {
			out = append(out, old)
			continue
		}
		w := &out[i]
		w.Tickets = cmp.Or(w.Tickets, old.Tickets)
		w.Seconds = cmp.Or(w.Seconds, old.Seconds)
		w.Cost = cmp.Or(w.Cost, old.Cost)
		w.PeakContext = cmp.Or(w.PeakContext, old.PeakContext)
		w.ToolCalls = cmp.Or(w.ToolCalls, old.ToolCalls)
	}
	slices.SortFunc(out, func(a, b DesignWriterStat) int { return cmp.Compare(a.Writer, b.Writer) })
	return out
}

// DesignFaults counts what went wrong in a Design, as the map's design_faults
// holds it. A count with no source is nil.
type DesignFaults struct {
	FailedWriters    *int `yaml:"failed_writers,omitempty" json:"failed_writers,omitempty"`
	RestartedWriters *int `yaml:"restarted_writers,omitempty" json:"restarted_writers,omitempty"`
	RefusedHandIns   *int `yaml:"refused_hand_ins,omitempty" json:"refused_hand_ins,omitempty"`
	SpecRedrafts     *int `yaml:"spec_redrafts,omitempty" json:"spec_redrafts,omitempty"`
	ReviewFindings   *int `yaml:"review_findings,omitempty" json:"review_findings,omitempty"`
	ScopeFindings    *int `yaml:"scope_findings,omitempty" json:"scope_findings,omitempty"`
	WrongClaims      *int `yaml:"wrong_claims,omitempty" json:"wrong_claims,omitempty"`
}

// Over is f laid over saved, as DesignStepStats.Over, count by count.
func (f DesignFaults) Over(saved DesignFaults) DesignFaults {
	return DesignFaults{
		FailedWriters:    cmp.Or(f.FailedWriters, saved.FailedWriters),
		RestartedWriters: cmp.Or(f.RestartedWriters, saved.RestartedWriters),
		RefusedHandIns:   cmp.Or(f.RefusedHandIns, saved.RefusedHandIns),
		SpecRedrafts:     cmp.Or(f.SpecRedrafts, saved.SpecRedrafts),
		ReviewFindings:   cmp.Or(f.ReviewFindings, saved.ReviewFindings),
		ScopeFindings:    cmp.Or(f.ScopeFindings, saved.ScopeFindings),
		WrongClaims:      cmp.Or(f.WrongClaims, saved.WrongClaims),
	}
}
