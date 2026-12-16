package ticketsslices

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"

	"github.com/spf13/cobra"
)

func TestMain(m *testing.M) { cmdtest.Main(m) }

// runIn runs `gx <args>` with cwd as the working directory, under a `tickets`
// parent that holds only slices, and returns stdout.
func runIn(t *testing.T, cwd string, args ...string) (string, error) {
	t.Helper()
	return runWith(t, cwd, nil, args...)
}

// runWith is runIn with the server client the write verbs dial; nil dials none.
func runWith(t *testing.T, cwd string, newClient func() (*apiclient.Client, error), args ...string) (string, error) {
	t.Helper()
	var stdout bytes.Buffer
	d := Deps{Env: cmdbase.Env{
		Stdout:    &stdout,
		Stderr:    &bytes.Buffer{},
		Getwd:     func() (string, error) { return cwd, nil },
		Env:       cmdtest.EnvFor(t),
		NewClient: newClient,
	}}
	tickets := &cobra.Command{Use: "tickets"}
	tickets.AddCommand(New(d))
	err := cmdtest.Run(t, d.Env, args, tickets)
	return stdout.String(), err
}

// demoProject writes a split Design and an epic that is no Slice, and returns
// the repo path.
func demoProject(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	dir := cmdtest.AddProject(t, cmdtest.IsolateTicketStore(t), "demo", repo)
	for epic, entry := range map[string]string{
		"big": "kind: map\nslices:\n" +
			"  - epic: big-impl\n" +
			"  - epic: big-part-2\n    title: Write side\n    stories: [\"3\", \"4\"]\n" +
			"  - epic: big-part-3\n    title: Move the loader\n    refactor: true\n" +
			"    delivers: The loader lives in its own package.\n",
		"big-impl":   "status: open\n",
		"big-part-2": "status: open\n",
		"big-part-3": "status: open\n",
		"lone":       "status: open\n",
	} {
		if err := os.MkdirAll(filepath.Join(dir, epic), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, epic, "ticket.md"), []byte("---\n"+entry+"---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return repo
}

func TestSlicesShow(t *testing.T) {
	repo := demoProject(t)
	for epic, want := range map[string]string{
		"big-part-2": "design: demo:big\ntitle: Write side\nstories: 3, 4\n",
		"big-part-3": "design: demo:big\ntitle: Move the loader\nstories: none (pure refactor)\n" +
			"delivers: The loader lives in its own package.\n",
		"big-impl": "design: demo:big\nstories: all (whole spec)\n",
	} {
		got, err := runIn(t, repo, "tickets", "slices", "show", "demo:"+epic)
		if err != nil || got != want {
			t.Errorf("slices show %s = %q, %v, want %q", epic, got, err, want)
		}
	}
}

func TestSlicesShow_RefusesAnEpicThatIsNoSlice(t *testing.T) {
	_, err := runIn(t, demoProject(t), "tickets", "slices", "show", "demo:lone")
	if err == nil || !strings.Contains(err.Error(), "demo:lone is not a Slice") {
		t.Errorf("slices show demo:lone error = %v, want a refusal naming the epic", err)
	}
}
