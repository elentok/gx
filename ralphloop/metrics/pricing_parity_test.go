package metrics

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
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

func fingerprint(rows []string) string {
	sum := sha256.Sum256([]byte(strings.Join(rows, "\n")))
	return hex.EncodeToString(sum[:8])
}

// A changed price row must come with a new read date: this test fails until the
// fingerprint recorded beside each date is updated, and that is the moment to
// update the date as well.
func TestPricesReadDate_MovesWithTheRows(t *testing.T) {
	var claude, codex []string
	for _, p := range modelPrices {
		var long []float64
		if p.long != nil {
			long = p.long.columns()
		}
		claude = append(claude, fmt.Sprint(p.tier, " ", p.version, " ", p.columns(), " ", long))
	}
	for _, p := range codexPrices {
		codex = append(codex, fmt.Sprint(p.model, " ", p.normal, " ", p.long))
	}
	for _, tc := range []struct{ table, got, recorded, date string }{
		{"modelPrices", fingerprint(claude), claudePricesFingerprint, claudePricesReadDate},
		{"codexPrices", fingerprint(codex), codexPricesFingerprint, codexPricesReadDate},
	} {
		if tc.got != tc.recorded {
			t.Errorf("%s rows changed (fingerprint %s, recorded %s): update the prices-read date (now %s) and the fingerprint together",
				tc.table, tc.got, tc.recorded, tc.date)
		}
		if tc.date != "2026-12-02" && tc.got == tc.recorded {
			t.Errorf("%s date is %s with the rows of 2026-12-02: change the date only with the rows", tc.table, tc.date)
		}
	}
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
