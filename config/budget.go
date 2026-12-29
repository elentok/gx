package config

import (
	"encoding/json"
	"sort"
)

const (
	defaultCostOrangeLimit = 5.0
	defaultCostRedLimit    = 15.0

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
	// CostOrangeLimit and CostRedLimit are the dollar amounts above which the
	// header cost turns orange and red. Not a setting on the Settings page.
	CostOrangeLimit float64 `json:"cost-orange-limit"`
	CostRedLimit    float64 `json:"cost-red-limit"`
}

// DefaultBudgetConfig returns the budget defaults.
func DefaultBudgetConfig() BudgetConfig {
	return BudgetConfig{
		SoftLimit:              defaultBudgetSoftLimit,
		HardLimit:              defaultBudgetHardLimit,
		NotificationThresholds: []float64{50, 100, 150, 200, 250},
		LongTicketTurns:        defaultLongTicketTurns,
		ClaudeSpendWarnBelow:   defaultClaudeSpendWarnBelow,
		CostOrangeLimit:        defaultCostOrangeLimit,
		CostRedLimit:           defaultCostRedLimit,
	}
}

// resolveCostLimits returns the header cost limits for the two raw config
// values. A value that is absent, not a number, or not positive gives its key's
// default. An orange limit at or above the red one drops both to the defaults.
func resolveCostLimits(rawOrange, rawRed json.RawMessage) (orange, red float64) {
	limit := func(raw json.RawMessage, def float64) float64 {
		var v float64
		if json.Unmarshal(raw, &v) != nil || v <= 0 {
			return def
		}
		return v
	}
	orange = limit(rawOrange, defaultCostOrangeLimit)
	red = limit(rawRed, defaultCostRedLimit)
	if orange >= red {
		return defaultCostOrangeLimit, defaultCostRedLimit
	}
	return orange, red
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
