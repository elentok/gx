package catalog

import (
	"slices"
	"testing"

	wirefind "github.com/elentok/gx/server/wire/findtext"
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
)

// search returns what the Find text route of a fresh fixture answers to "retry".
func search(t *testing.T, scenario string) wirefind.Result {
	t.Helper()
	var res wirefind.Result
	fixturetest.Start(t, scenario).Web(t).Get(t, "/v1/find-text/?q=retry", &res)
	return res
}

func TestFindTextScenario(t *testing.T) {
	t.Parallel()
	type row struct {
		Kind          wirefind.ItemKind
		Name, Project string
	}
	want := []row{
		{wirefind.ItemKindDesign, "retry-failed-uploads", "demo"},
		{wirefind.ItemKindTicket, "Add a retry button to the sync page", "demo"},
		{wirefind.ItemKindChat, "Flaky login test", "demo"},
		{wirefind.ItemKindDesign, "offline-mode", "demo"},
		{wirefind.ItemKindChatDraft, "Untitled chat", "docs"},
		{wirefind.ItemKindInitiative, "sync-engine", "demo"},
		{wirefind.ItemKindFollowUp, "Uploads stall on a slow network", "demo"},
	}

	res := search(t, "find-text")

	var got []row
	for _, r := range res.Rows {
		got = append(got, row{r.Kind, r.Name, r.Project})
	}
	if !slices.Equal(got, want) || res.Total != len(want) {
		t.Errorf("total %d, rows %+v, want %+v", res.Total, got, want)
	}
}

func TestFindTextManyScenario(t *testing.T) {
	t.Parallel()

	res := search(t, "find-text-many")

	if res.Total != 128 || len(res.Rows) != 50 {
		t.Errorf("total %d with %d rows, want 128 with 50", res.Total, len(res.Rows))
	}
}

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
