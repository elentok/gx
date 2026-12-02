package metrics

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"testing"
)

type scriptPrice struct {
	Tier    string    `json:"tier"`
	Version string    `json:"version"`
	Price   []float64 `json:"price"`
	Long    []float64 `json:"long_price"`
}

func (p pricing) columns() []float64 {
	return []float64{p.input, p.cacheWrite5m, p.cacheWrite1h, p.cacheRead, p.output}
}

func TestModelPrices_MatchAuthoringCostScript(t *testing.T) {
	source, err := os.ReadFile("../../scripts/authoring-cost.py")
	if err != nil {
		t.Fatal(err)
	}
	literal := regexp.MustCompile(`(?s)PRICES_JSON='''(.*?)'''`).FindSubmatch(source)
	if literal == nil {
		t.Fatal("scripts/authoring-cost.py has no PRICES_JSON literal")
	}
	var script struct {
		LongPromptOver int           `json:"long_prompt_over"`
		Models         []scriptPrice `json:"models"`
	}
	if err := json.Unmarshal(literal[1], &script); err != nil {
		t.Fatal(err)
	}

	if script.LongPromptOver != longPromptOver {
		t.Errorf("long_prompt_over = %d, want %d", script.LongPromptOver, longPromptOver)
	}
	// Order counts: the first row of a tier prices its unknown versions.
	if len(script.Models) != len(modelPrices) {
		t.Fatalf("script has %d rows, want %d", len(script.Models), len(modelPrices))
	}
	for i, want := range modelPrices {
		got := script.Models[i]
		var wantLong []float64
		if want.long != nil {
			wantLong = want.long.columns()
		}
		if got.Tier != want.tier || got.Version != want.version ||
			!slices.Equal(got.Price, want.columns()) || !slices.Equal(got.Long, wantLong) {
			t.Errorf("row %d = %+v, want %s %s %v long %v", i, got, want.tier, want.version, want.columns(), wantLong)
		}
	}
}
