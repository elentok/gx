package catalog

import (
	"slices"
	"testing"
)

func TestProjectNamesScenarioIsRegistered(t *testing.T) {
	t.Parallel()
	if _, ok := Scenarios["project-names"]; !ok {
		t.Error("scenario project-names is not registered")
	}
	if !slices.Contains(Names(), "project-names") {
		t.Errorf("Names() lacks project-names: %v", Names())
	}
}
