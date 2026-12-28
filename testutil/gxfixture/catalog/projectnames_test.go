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

func TestPRCardScenariosAreRegistered(t *testing.T) {
	t.Parallel()
	for _, name := range []string{
		"pr-screen-no-pr", "pr-screen-empty", "pr-screen-ci-failing", "pr-flow-open-activity",
		"pr-flow-later-slice", "pr-flow-attach-kinds", "pr-flow-merged-pr",
	} {
		if _, ok := Scenarios[name]; !ok {
			t.Errorf("scenario %s is not registered", name)
		}
	}
}
