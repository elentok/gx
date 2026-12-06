package config

import "sort"

const (
	defaultBudgetSoftLimit = 300.0
	defaultBudgetHardLimit = 350.0
	defaultLongTicketTurns = 100

	defaultClaudeSpendWarnBelow = 50.0
)

// BudgetConfig controls estimated API-equivalent-cost soft/hard limits and
// notification thresholds, all in dollars.
type BudgetConfig struct {
	SoftLimit              float64   `json:"soft-limit"`
	HardLimit              float64   `json:"hard-limit"`
	NotificationThresholds []float64 `json:"notification-thresholds"`
	// LongTicketTurns is the assistant-turn count at which the long-ticket
	// alert fires. 0 turns it off.
	LongTicketTurns int `json:"long-ticket-turns"`
	// ClaudeSpendWarnBelow is the money left of the Claude spend limit under
	// which gx warns. 0 turns it off.
	ClaudeSpendWarnBelow float64 `json:"claude-spend-warn-below"`
}

// DefaultBudgetConfig returns the budget defaults.
func DefaultBudgetConfig() BudgetConfig {
	return BudgetConfig{
		SoftLimit:              defaultBudgetSoftLimit,
		HardLimit:              defaultBudgetHardLimit,
		NotificationThresholds: []float64{50, 100, 150, 200, 250},
		LongTicketTurns:        defaultLongTicketTurns,
		ClaudeSpendWarnBelow:   defaultClaudeSpendWarnBelow,
	}
}

// clampBudget sorts/dedupes thresholds and, when both limits are nonzero,
// bumps the hard limit up to the soft limit if it's at or below it.
// Thresholds have no enforced ordering relationship with either limit.
// A negative long-ticket-turns becomes 0 (alert off).
func clampBudget(cfg BudgetConfig) BudgetConfig {
	cfg.LongTicketTurns = max(cfg.LongTicketTurns, 0)
	cfg.ClaudeSpendWarnBelow = max(cfg.ClaudeSpendWarnBelow, 0)
	cfg.NotificationThresholds = sortDedupeFloats(cfg.NotificationThresholds)
	if cfg.SoftLimit != 0 && cfg.HardLimit != 0 && cfg.HardLimit <= cfg.SoftLimit {
		cfg.HardLimit = cfg.SoftLimit
	}
	return cfg
}

func sortDedupeFloats(values []float64) []float64 {
	if len(values) == 0 {
		return values
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	deduped := sorted[:1]
	for _, v := range sorted[1:] {
		if v != deduped[len(deduped)-1] {
			deduped = append(deduped, v)
		}
	}
	return deduped
}
