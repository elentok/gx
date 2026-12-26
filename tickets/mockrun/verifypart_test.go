package mockrun_test

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/mockrun"
	"github.com/elentok/gx/tickets/schema"
)

// verifyPart writes a verify ticket beside p's implement ticket, whose Stories
// section holds keys.
func (p project) verifyPart(t *testing.T, keys ...string) string {
	t.Helper()
	testutil.WriteFile(t, p.epic, "issues/03-v.md",
		"---\nid: \"03\"\nstatus: claimed\ntype: verify\n---\n\n# V\n\n## Stories\n\n"+schema.StoriesSection(keys)+"\n")
	return filepath.Join(p.epic, "issues", "03-v.md")
}

func TestRun_VerifyPartRunsItsStatesAndNamesAnUnbuiltOne(t *testing.T) {
	p := newProject(t)
	ticket := p.verifyPart(t, "Mock states: down", "Mock states: ghost")

	out, err := p.run(context.Background(), ticket, p.deps(passing))

	if err == nil || !strings.Contains(err.Error(), "no implement ticket builds: ghost") {
		t.Errorf("err = %v, want ghost named", err)
	}
	if !strings.Contains(out, "ghost: no implement ticket builds it") {
		t.Errorf("out = %q", out)
	}
	if got := lines(t, ticket); !slices.Equal(got, []string{"down pill pass", "down strip pass"}) {
		t.Errorf("lines = %q, want only the down state", got)
	}
}

func TestRun_VerifyPartThatRunsNothing(t *testing.T) {
	for name, tc := range map[string]struct {
		keys              []string
		removed           string
		wantOut, wantFail string
	}{
		"removed state": {
			keys: []string{"Mock states: up"}, removed: "up",
			wantOut: "01.html up 390: skipped: the Person removed it",
		},
		"removed state nobody builds": {
			keys: []string{"Mock states: ghost"}, removed: "ghost",
			wantOut: "ghost: skipped: the Person removed it",
		},
		"only unbuilt states": {
			keys: []string{"Mock states: ghost"}, wantFail: "no implement ticket builds: ghost",
		},
		"no mock states line": {keys: []string{"Story 1"}, wantFail: "lists no Mock states"},
	} {
		t.Run(name, func(t *testing.T) {
			p := newProject(t)
			ticket := p.verifyPart(t, tc.keys...)
			if tc.removed != "" {
				p.approveRemoval(t, tc.removed)
			}
			d := p.deps(passing)
			built := false
			d.Prepare = func(context.Context, string) error { built = true; return nil }

			out, err := p.run(context.Background(), ticket, d)

			if tc.wantFail == "" && err != nil {
				t.Errorf("err = %v", err)
			}
			if tc.wantFail != "" && (err == nil || !strings.Contains(err.Error(), tc.wantFail)) {
				t.Errorf("err = %v, want %q", err, tc.wantFail)
			}
			if !strings.Contains(out, tc.wantOut) {
				t.Errorf("out = %q, want %q", out, tc.wantOut)
			}
			if built || *p.stopped != 0 {
				t.Errorf("built = %v, fixtures %d; want neither", built, *p.stopped)
			}
		})
	}
}

func TestSetClicks_VerifyPartSetsOnlyAListedState(t *testing.T) {
	p := newProject(t)
	ticket := p.verifyPart(t, "Mock states: down")
	// Only a mock saved from a state list stores a click list.
	testutil.WriteFile(t, p.epic, "mocks/01.html", strings.ReplaceAll(mockHTML,
		`data-mock-scenario="s"`, `data-mock-scenario="s" data-mock-build-clicks="[]"`))
	set := func(state string) error {
		return mockrun.SetClicks(mockrun.ClicksOptions{
			TicketPath: ticket, ProjectDir: p.projectDir(), Mock: p.mock, State: state, Clicks: `["#new"]`,
		})
	}

	if err := set("up"); err == nil || !strings.Contains(err.Error(), `does not list state "up"`) {
		t.Errorf("clicks on an unlisted state = %v, want a refusal", err)
	}
	if err := set("down"); err != nil {
		t.Fatalf("clicks on a listed state: %v", err)
	}
	if got := read(t, p.mock); !strings.Contains(got, "#new") {
		t.Errorf("mock = %s", got)
	}
}
