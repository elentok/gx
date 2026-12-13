package catalog

import (
	"slices"
	"strings"
	"testing"
)

func TestEnvVarsSkippedProjectScenario_HoldsBothBadEntries(t *testing.T) {
	t.Parallel()
	sc, ok := Scenarios["env-vars-skipped-project"]
	if !ok {
		t.Fatal("scenario is not registered")
	}
	if len(sc.Config) != 1 || sc.Config[0] != `agents.env=["HOME=/tmp"]` {
		t.Errorf("Config = %q", sc.Config)
	}
	if len(sc.ProjectExtra) != 1 {
		t.Fatalf("ProjectExtra = %q, want the main project only", sc.ProjectExtra)
	}
	for _, extra := range sc.ProjectExtra {
		if !strings.Contains(extra, "GX_AGENT=mine") {
			t.Errorf("ProjectExtra = %q", extra)
		}
	}
}

func TestEnvVarsSkippedScenario_RegisteredByName(t *testing.T) {
	t.Parallel()
	const name = "env-vars-skipped"
	sc, ok := Scenarios[name]
	if !ok {
		t.Fatalf("scenario %q is not registered", name)
	}
	if !slices.Contains(Names(), name) {
		t.Errorf("Names() lacks %q", name)
	}
	if len(sc.Config) != 1 {
		t.Errorf("Config = %q, want the one agents.env item", sc.Config)
	}
}
