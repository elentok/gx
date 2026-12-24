package ticketsflow

import (
	"bytes"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/tickets/mockreview"
)

const groupsMock = "/tmp/mocks/01.html"

// newGroupsFixture is an epic with a review ticket and one measured screen, on
// which the pill's colour differs.
func newGroupsFixture(t *testing.T) (repo, epic string) {
	t.Helper()
	repo, project := setupShowProject(t)
	epic = filepath.Join(project, "epic")
	writeTicketFile(t, filepath.Join(epic, "issues", "01-a.md"),
		"---\nid: \"01\"\nstatus: done\ntype: implement\n---\n# A\n\n## Mock check\n\n- "+groupsMock+", down, 390px, parts: pill\n")
	writeTicketFile(t, filepath.Join(epic, "issues", "02-review.md"),
		"---\nid: \"02\"\nstatus: claimed\ntype: mock-review\n---\n# Review\n")
	return repo, epic
}

func measure(t *testing.T, epic string) {
	t.Helper()
	err := mockreview.Update(epic, func(d *mockreview.Data) error {
		d.SetMeasurement(mockreview.Measurement{GroupScreen: mockreview.GroupScreen{
			Screen:      mockreview.Screen{File: groupsMock, State: "down", Width: "390"},
			Differences: []mockreview.Difference{{Part: "pill", Property: "color", MockValue: "red", BuiltValue: "blue"}},
		}})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func groupsInput(title, recommendation, built string) string {
	return `[{"title":"` + title + `","reason":"token","recommendation":"` + recommendation + `","screens":[{` +
		`"screen":{"file":"` + groupsMock + `","state":"down","width":"390"},` +
		`"differences":[{"part":"pill","property":"color","mock_value":"red","built_value":"` + built + `"}]}]}]`
}

// recordGroups runs the command with stdin as --groups, or without the flag
// when stdin is empty, and returns the stored groups.
func recordGroups(t *testing.T, repo, epic, stdin string) ([]string, error) {
	t.Helper()
	d := testDeps(t, &bytes.Buffer{}, &bytes.Buffer{}, func() (string, error) { return repo, nil })
	args := []string{"tickets", "mock", "groups", "mine:epic/02"}
	if stdin != "" {
		d.Stdin = strings.NewReader(stdin)
		args = append(args, "--groups", "-")
	}
	runErr := execute(t, args, d)

	data, err := mockreview.Load(epic)
	if err != nil {
		t.Fatal(err)
	}
	var groups []string
	for _, r := range data.Rounds {
		for _, g := range r.Groups {
			groups = append(groups, g.Title+"/"+g.Reason+"/"+g.Recommendation)
		}
	}
	return groups, runErr
}

func TestMockGroups_RecordsTitleReasonAndRecommendation(t *testing.T) {
	repo, epic := newGroupsFixture(t)
	measure(t, epic)

	got, err := recordGroups(t, repo, epic, groupsInput("Pill colour", "keep", "blue"))

	if want := []string{"Pill colour/token/keep"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("groups = %v, %v; want %v", got, err, want)
	}
}

func TestMockGroups_RefusalsStoreNothing(t *testing.T) {
	for name, c := range map[string]struct{ input, want string }{
		"no title":       {groupsInput("", "fix", "blue"), "no title"},
		"unknown answer": {groupsInput("Pill", "maybe", "blue"), `recommendation is "maybe"`},
		"not open":       {groupsInput("Pill", "fix", "green"), "is not open"},
		"unknown field":  {`[{"name":"Pill"}]`, `unknown field "name"`},
		"not JSON":       {"Pill", "--groups"},
	} {
		t.Run(name, func(t *testing.T) {
			repo, epic := newGroupsFixture(t)
			measure(t, epic)

			got, err := recordGroups(t, repo, epic, c.input)

			if err == nil || !strings.Contains(err.Error(), c.want) || got != nil {
				t.Errorf("groups = %v, %v; want none and an error with %q", got, err, c.want)
			}
		})
	}
}

func TestMockGroups_AcceptsNoGroups(t *testing.T) {
	repo, epic := newGroupsFixture(t)

	got, err := recordGroups(t, repo, epic, "")

	if err != nil || got != nil {
		t.Errorf("groups = %v, %v; want none and no error", got, err)
	}
}
