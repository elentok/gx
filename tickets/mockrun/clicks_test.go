package mockrun_test

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/mockresults"
	"github.com/elentok/gx/tickets/mockrun"
)

func TestSetClicks_ANewScenarioChangesTheNamedStateAndItsResultOnly(t *testing.T) {
	p := newProject(t)
	// Only a mock saved from a state list stores a click list.
	saved := strings.ReplaceAll(mockHTML, `data-mock-scenario="s"`, `data-mock-scenario="s" data-mock-build-clicks="[]"`) +
		"\n" + `<section data-mock-state="down" data-mock-left-out="strip" data-mock-width="390" data-mock-scenario="s" data-mock-build-clicks="[]" hidden></section>`
	testutil.WriteFile(t, p.epic, "mocks/01.html", saved)
	if out, err := p.run(context.Background(), p.ticket, p.deps(passing)); err != nil {
		t.Fatalf("Run: %v\n%s", err, out)
	}

	err := mockrun.SetClicks(mockrun.ClicksOptions{
		TicketPath: p.ticket, ProjectDir: p.projectDir(), Mock: p.mock, State: "down", Clicks: `[]`, Scenario: "other",
	})
	if err != nil {
		t.Fatal(err)
	}

	record := regexp.MustCompile(` data-mock-build-clicks-by="[^"]*" data-mock-build-clicks-time="[^"]*"`)
	// The state "up" keeps both its lines; "down" and its variant change.
	lines := strings.Split(saved, "\n")
	for i, line := range lines {
		if strings.Contains(line, `data-mock-state="down"`) {
			lines[i] = strings.Replace(line, `data-mock-scenario="s"`, `data-mock-scenario="other"`, 1)
		}
	}
	if got, want := record.ReplaceAllString(read(t, p.mock), ""), strings.Join(lines, "\n"); got != want {
		t.Errorf("mock =\n%s\nwant\n%s", got, want)
	}
	ids, err := mockresults.CurrentIDs(p.repo)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range mockresults.Statuses(p.projectDir(), "x:demo/02", read(t, p.ticket), ids) {
		want := mockresults.Fresh
		if s.State == "down" {
			want = mockresults.Stale
		}
		if s.Freshness != want {
			t.Errorf("%s %s freshness = %s, want %s", s.State, s.Part, s.Freshness, want)
		}
	}
}
