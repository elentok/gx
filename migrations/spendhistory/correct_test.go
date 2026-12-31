package spendhistory

import (
	"math"
	"testing"
)

func TestCorrect(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		cost       float64
		tokens     int64
		wantCost   float64
		wantTokens int64
	}{
		{"sonnet band", 1.00, 2_000_000, 0.3325, 1_137_000},
		{"opus band", 9.50, 1_900_000, 1.00, 1_000_000},
		{"mixed band", 1.35, 1_000_000, 0.2140, 453_700},
		{"no saved tokens", 4.04, 0, 1.00, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cost, tokens := Correct(tc.cost, tc.tokens)
			// The wanted values are given to four digits.
			if math.Abs(cost-tc.wantCost) > 0.0005 {
				t.Errorf("Correct(%v, %d) cost = %v, want %v", tc.cost, tc.tokens, cost, tc.wantCost)
			}
			if math.Abs(float64(tokens-tc.wantTokens)) > 500 {
				t.Errorf("Correct(%v, %d) tokens = %d, want %d", tc.cost, tc.tokens, tokens, tc.wantTokens)
			}
		})
	}
}
