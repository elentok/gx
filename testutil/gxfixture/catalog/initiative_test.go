package catalog

import (
	"slices"
	"testing"
)

func TestInitiativeScenario_RegisteredByName(t *testing.T) {
	t.Parallel()
	names := Names()
	for _, name := range []string{"initiative-fresh", "initiative-m1-implementing", "initiative-m1-gated", "initiative-broken-links",
		"initiative-stopped", "initiative-finished", "initiative-list", "initiative-epics-cards", "initiative-gate-ready", "initiative-resume"} {
		if _, ok := Scenarios[name]; !ok {
			t.Errorf("scenario %q is not registered", name)
		}
		if !slices.Contains(names, name) {
			t.Errorf("Names() lacks %q", name)
		}
	}
}

func TestPromoteScenarios_RegisteredByName(t *testing.T) {
	t.Parallel()
	names := Names()
	for _, name := range []string{"promote-milestone", "promote-claude", "promote-codex", "promote-web",
		"promote-hooks", "promote-no-agent", "initiative-images"} {
		if _, ok := Scenarios[name]; !ok {
			t.Errorf("scenario %q is not registered", name)
		}
		if !slices.Contains(names, name) {
			t.Errorf("Names() lacks %q", name)
		}
	}
}
