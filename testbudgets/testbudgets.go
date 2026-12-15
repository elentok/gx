// Package testbudgets is the shape of the per-package test time budget file,
// shared by the check gate and the budget-raise guard. It imports nothing from
// the rest of gx, so the guard stays a static test.
package testbudgets

import (
	"encoding/json"
	"fmt"
)

// File is the committed budget file, relative to the repo root.
const File = ".gx/test-budgets.json"

// Budgets is the content of File, in seconds. A zero Default makes the gate a
// no-op, overrides or not.
type Budgets struct {
	Default  float64            `json:"default"`
	Packages map[string]float64 `json:"packages"`
}

// For is the budget of pkg in seconds: its override, else the default.
func (b Budgets) For(pkg string) float64 {
	if s, ok := b.Packages[pkg]; ok {
		return s
	}
	return b.Default
}

// Parse decodes the content of File; errors name the file.
func Parse(data []byte) (Budgets, error) {
	var b Budgets
	if err := json.Unmarshal(data, &b); err != nil {
		return b, fmt.Errorf("%s: %w", File, err)
	}
	return b, nil
}
