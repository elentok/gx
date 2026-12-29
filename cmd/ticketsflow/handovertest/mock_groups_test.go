package handovertest_test

import (
	"bytes"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	ticketscmd "github.com/elentok/gx/cmd/tickets"
	"github.com/elentok/gx/cmd/ticketsflow"
	gxmockreview "github.com/elentok/gx/server/mockreview"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/tickets/mockreview"

	"github.com/spf13/cobra"
)

const groupsMock = "/tmp/mocks/01.html"

// newGroupsFixture is an epic with a review ticket and one measured screen, on
// which the pill's colour differs.
func newGroupsFixture(t *testing.T) (repo, epic string) {
	t.Helper()
	repo, project := cmdtest.SetupShowProject(t)
	epic = filepath.Join(project, "epic")
	cmdtest.WriteTicketFile(t, filepath.Join(epic, "issues", "01-a.md"),
		"---\nid: \"01\"\nstatus: done\ntype: implement\n---\n# A\n\n## Mock check\n\n- "+groupsMock+", down, 390px, parts: pill\n- "+groupsMock+", up, 390px, parts: pill\n")
	cmdtest.WriteTicketFile(t, filepath.Join(epic, "issues", "02-review.md"),
		"---\nid: \"02\"\nstatus: claimed\ntype: mock-review\n---\n# Review\n")
	return repo, epic
}

var (
	pillColor = mockreview.Difference{Part: "pill", Property: "color", MockValue: "red", BuiltValue: "blue", MockBox: mockreview.Box{Width: 8}}
	pillWidth = mockreview.Difference{Part: "pill", Property: "width", MockValue: "8px", BuiltValue: "9px"}
)

func measureState(t *testing.T, epic, state string, differences ...mockreview.Difference) {
	t.Helper()
	err := mockreview.Update(epic, func(d *mockreview.Data) error {
		d.SetMeasurement(mockreview.Measurement{GroupScreen: mockreview.GroupScreen{
			Screen:      mockreview.Screen{File: groupsMock, State: state, Width: "390"},
			Differences: differences,
		}})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func measure(t *testing.T, epic string) {
	t.Helper()
	measureState(t, epic, "down", pillColor)
}

func groupsInput(title, recommendation string, ids ...string) string {
	return `[{"title":"` + title + `","reason":"token","recommendation":"` + recommendation + `","screens":[{` +
		`"screen":{"file":"` + groupsMock + `","state":"down","width":"390"},` +
		`"differences":["` + strings.Join(ids, `","`) + `"]}]}]`
}

func mockEnv(t *testing.T, repo string, out *bytes.Buffer) cmdbase.Env {
	t.Helper()
	return cmdbase.Env{Stdout: out, Stderr: &bytes.Buffer{}, Env: cmdtest.EnvFor(t),
		Getwd: func() (string, error) { return repo, nil }}
}

func runTickets(t *testing.T, env cmdbase.Env, args ...string) error {
	t.Helper()
	flow := ticketsflow.Commands(ticketsflow.Deps{Env: env, CommandTree: func() *cobra.Command { return &cobra.Command{Use: "gx"} }})
	return cmdtest.Run(t, env, append([]string{"tickets"}, args...), ticketscmd.New(ticketscmd.Deps{Env: env}, flow...))
}

// recordGroups runs the command with stdin as --groups, or without the flag
// when stdin is empty, and returns the stored groups.
func recordGroups(t *testing.T, repo, epic, stdin string) ([]string, error) {
	t.Helper()
	env := mockEnv(t, repo, &bytes.Buffer{})
	args := []string{"mock", "groups", "mine:epic/02"}
	if stdin != "" {
		env.Stdin = strings.NewReader(stdin)
		args = append(args, "--groups", "-")
	}
	runErr := runTickets(t, env, args...)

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

	got, err := recordGroups(t, repo, epic, groupsInput("Pill colour", "keep", gxmockreview.DifferenceID(pillColor)))

	if want := []string{"Pill colour/token/keep"}; err != nil || !slices.Equal(got, want) {
		t.Fatalf("groups = %v, %v; want %v", got, err, want)
	}
	data, err := mockreview.Load(epic)
	if err != nil {
		t.Fatal(err)
	}
	stored := data.Rounds[0].Groups[0].Screens[0].Differences
	if want := []mockreview.Difference{pillColor}; !slices.Equal(stored, want) {
		t.Errorf("stored differences = %+v, want %+v", stored, want)
	}
}

func TestMockGroups_RefusalsStoreNothing(t *testing.T) {
	color, width := gxmockreview.DifferenceID(pillColor), gxmockreview.DifferenceID(pillWidth)
	const onDown = " is not open on " + groupsMock + " down 390, or is listed twice"
	for name, c := range map[string]struct{ input, want string }{
		"no title":            {groupsInput("", "fix", color), "no title"},
		"unknown answer":      {groupsInput("Pill", "maybe", color), `recommendation is "maybe"`},
		"unknown id":          {groupsInput("Pill", "fix", "nope"), "id nope" + onDown},
		"open on another one": {groupsInput("Pill", "fix", width), "id " + width + onDown},
		"listed twice":        {groupsInput("Pill", "fix", color, color), "id " + color + onDown},
		"four fields":         {`[{"screens":[{"differences":[{"part":"pill"}]}]}]`, "--groups"},
		"unknown field":       {`[{"name":"Pill"}]`, `unknown field "name"`},
		"not JSON":            {"Pill", "--groups"},
	} {
		t.Run(name, func(t *testing.T) {
			repo, epic := newGroupsFixture(t)
			measure(t, epic)
			measureState(t, epic, "up", pillWidth)

			got, err := recordGroups(t, repo, epic, c.input)

			if err == nil || !strings.Contains(err.Error(), c.want) || got != nil {
				t.Errorf("groups = %v, %v; want none and an error with %q", got, err, c.want)
			}
		})
	}
}

func TestMockReview_OpenPrintsTheDifferencesWithTheirIDs(t *testing.T) {
	repo, epic := newGroupsFixture(t)
	measure(t, epic)
	h := servertest.StartWithStore(t, filepath.Dir(filepath.Dir(epic)))
	run := func(args ...string) string {
		var out bytes.Buffer
		env := mockEnv(t, repo, &out)
		env.NewClient = func() (*apiclient.Client, error) { return h.Client, nil }
		if err := runTickets(t, env, append([]string{"mock", "review", "mine:epic"}, args...)...); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}

	if got, want := run(), "no mock review\n"; got != want {
		t.Errorf("review = %q, want %q", got, want)
	}
	want := groupsMock + "  down  390px\n  " + gxmockreview.DifferenceID(pillColor) + "  pill  color  mock \"red\"  built \"blue\"\n"
	if got := run("--open"); got != want {
		t.Errorf("review --open = %q, want %q", got, want)
	}
}

func TestMockReview_ListsTheRecordedGroupsBeforeTheyAreShown(t *testing.T) {
	repo, epic := newGroupsFixture(t)
	measure(t, epic)
	if _, err := recordGroups(t, repo, epic, groupsInput("Pill colour", "keep", gxmockreview.DifferenceID(pillColor))); err != nil {
		t.Fatal(err)
	}
	data, err := mockreview.Load(epic)
	if err != nil {
		t.Fatal(err)
	}
	h := servertest.StartWithStore(t, filepath.Dir(filepath.Dir(epic)))
	var out bytes.Buffer
	env := mockEnv(t, repo, &out)
	env.NewClient = func() (*apiclient.Client, error) { return h.Client, nil }

	if err := runTickets(t, env, "mock", "review", "mine:epic"); err != nil {
		t.Fatal(err)
	}

	want := "round recorded, not shown yet: the review shows it once gx pauses the mock review ticket for the Person, after that ticket reports finished\n" +
		data.Rounds[0].Groups[0].ID + "  Pill colour (1 screens)\n" +
		"0 mock updates\n"
	if got := out.String(); got != want {
		t.Errorf("review = %q, want %q", got, want)
	}
}

func TestMockGroups_AcceptsNoGroups(t *testing.T) {
	repo, epic := newGroupsFixture(t)

	got, err := recordGroups(t, repo, epic, "")

	if err != nil || got != nil {
		t.Errorf("groups = %v, %v; want none and no error", got, err)
	}
}
