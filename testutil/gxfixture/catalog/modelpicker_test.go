package catalog

import (
	"slices"
	"testing"

	"github.com/elentok/gx/testutil/gxfixture/spec"
)

func TestModelPickerScenarioIsRegistered(t *testing.T) {
	t.Parallel()
	if _, ok := Scenarios["model-picker"]; !ok {
		t.Error("scenario model-picker is not registered")
	}
	if !slices.Contains(Names(), "model-picker") {
		t.Errorf("Names() lacks model-picker: %v", Names())
	}
}

// The session picker mock shows the current Opus 4.8, the newest model of four families and
// "More models (7)": the list must give the picker twelve distinct models.
func TestModelPickerModels_MatchTheMock(t *testing.T) {
	t.Parallel()
	ids := map[string]bool{}
	for _, m := range spec.ModelPickerModels() {
		if m.Value == "default" {
			continue
		}
		if ids[m.ID] {
			t.Errorf("model %s is listed twice", m.ID)
		}
		ids[m.ID] = true
	}
	if len(ids) != 12 {
		t.Errorf("the list has %d models, want 12 (five shown and seven more): %v", len(ids), ids)
	}
	for _, id := range []string{"claude-haiku-5-5", "claude-opus-5-5", "claude-sonnet-5-5", "claude-fable-5-2", "claude-opus-4-8"} {
		if !ids[id] {
			t.Errorf("the list lacks %s", id)
		}
	}
}
