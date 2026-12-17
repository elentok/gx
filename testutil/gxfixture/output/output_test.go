package output

import (
	"encoding/json"
	"testing"
	"time"
)

func TestOutput_WritesSeededAtAsGiven(t *testing.T) {
	at := time.Date(2026, 12, 17, 10, 30, 0, 0, time.UTC)

	raw, err := json.Marshal(Output{SeededAt: at})
	if err != nil {
		t.Fatal(err)
	}

	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got["seeded_at"] != "2026-12-17T10:30:00Z" {
		t.Fatalf("seeded_at = %v, want 2026-12-17T10:30:00Z", got["seeded_at"])
	}
}
