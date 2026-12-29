// Package showtest_test drives `gx tickets show` through its Execute path.
package showtest_test

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	ticketscmd "github.com/elentok/gx/cmd/tickets"
	"github.com/elentok/gx/testutil"
)

func TestMain(m *testing.M) { cmdtest.Main(m) }

// run runs `gx <args>` in repo and returns both streams and the error.
func run(t *testing.T, repo string, args ...string) (string, string, error) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	env := cmdbase.Env{Stdout: &stdout, Stderr: &stderr, Getwd: func() (string, error) { return repo, nil }, Env: cmdtest.EnvFor(t)}
	err := cmdtest.Run(t, env, args, ticketscmd.New(ticketscmd.Deps{Env: env}))
	return stdout.String(), stderr.String(), err
}

// show runs `gx tickets show <args>` in repo and returns stdout.
func show(t *testing.T, repo string, args ...string) string {
	t.Helper()
	out, _, err := run(t, repo, append([]string{"tickets", "show"}, args...)...)
	if err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	return out
}

func TestExecute_TicketsShow_NotesAnEmptyEpicSectionRead(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	testutil.WriteFile(t, filepath.Join(project, "epic", "issues"), "07-more.md",
		"---\nid: \"07\"\nstatus: done\ntype: implement\n---\n\n# 07 — More\n\n## Results\n\n- found\n")

	const all = "note: no \"Spec deviations\" section in epic mine:epic (2 tickets read)\n"
	for _, c := range []struct {
		args string
		want string
	}{
		{"show epic --section=Spec_deviations", all},
		{"section epic Spec_deviations", all},
		{"show epic --section=Spec_deviations --tickets=6-7", "note: no \"Spec deviations\" section in the 2 tickets of mine:epic selected by --tickets\n"},
		{"show epic --section=Spec_deviations --tickets=6", "note: no \"Spec deviations\" section in the 1 ticket of mine:epic selected by --tickets\n"},
		{"show epic --section=Spec_deviations --tickets=99", "note: --tickets selects no ticket of mine:epic (no \"Spec deviations\" section printed)\n"},
		{"show epic --section=Results", ""},
	} {
		args := []string{"tickets"}
		for arg := range strings.FieldsSeq(c.args) {
			args = append(args, strings.ReplaceAll(arg, "_", " "))
		}
		out, note, err := run(t, repo, args...)
		if err != nil || note != c.want || (c.want != "" && out != "") {
			t.Errorf("%s: stdout %q, stderr %q, err %v; want stderr %q", c.args, out, note, err, c.want)
		}
	}

	out, note, err := run(t, repo, "tickets", "show", "epic", "--section", "Spec deviations", "--exists")
	if err == nil || out != "" || note != "" {
		t.Errorf("--exists: stdout %q, stderr %q, err %v; want silence and exit 1", out, note, err)
	}
}

func TestExecute_TicketsShow_PrintsDoneAtWhenSet(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	testutil.WriteFile(t, filepath.Join(project, "epic", "issues"), "07-fixed.md",
		"---\nid: \"07\"\nstatus: done\ntype: implement\ndone_at: 2026-01-02T03:04:05+02:00\n---\n\n# 07 — Fixed\n\nbody\n")

	if out := show(t, repo, "mine:epic/07"); !strings.Contains(out, "\ndone_at: 2026-01-02T01:04:05Z\n") {
		t.Errorf("text output has no UTC done_at line:\n%s", out)
	}
	if out := show(t, repo, "mine:epic/07", "--json"); strings.Contains(out, "done_at\":") {
		t.Errorf("json output changed:\n%s", out)
	}
	if out := show(t, repo, "mine:epic/06"); strings.Contains(out, "done_at:") {
		t.Errorf("ticket without done_at printed a line:\n%s", out)
	}
}

func TestExecute_TicketsShow_CollectBlockersHintAtResults(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	issues := filepath.Join(project, "epic", "issues")
	write := func(id, kind, extra, body string) {
		testutil.WriteFile(t, issues, id+"-t.md", "---\nid: \""+id+"\"\nstatus: done\ntype: "+kind+"\n"+extra+
			"---\n\n# "+id+" — T"+id+"\n\n"+body)
	}
	write("07", "implement", "", "body\n")
	write("40", "verify", "", "## Results\n\n- first part\n")
	write("40a", "verify", "", "## Results\n\n- lettered part\n")
	write("50", "verify", "blocked_by: [\"07\", \"40\", \"40a\"]\n", "Role: collect\n")
	write("51", "verify", "blocked_by: [\"07\"]\n", "Role: collect\n")

	const results = "gx tickets show mine:epic --section \"Results\" --tickets 40,40a\n"
	const deviations = "gx tickets show mine:epic --section \"Spec deviations\"\n"
	const lead = "\nBlocker sections are left out. To read them:\n"
	for id, hint := range map[string]string{"50": results + deviations, "51": deviations} {
		out := show(t, repo, "mine:epic/"+id)
		if !strings.Contains(out, "\nBlockers\nmine:epic/07  T07  done\n") || !strings.HasSuffix(out, lead+hint) {
			t.Errorf("%s hint, want %q:\n%s", id, hint, out)
		}
	}
	out := show(t, repo, "mine:epic", "--section", "Results", "--tickets", "40,40a")
	for _, want := range []string{"- first part", "- lettered part"} {
		if !strings.Contains(out, want) {
			t.Errorf("hinted Results command lacks %q:\n%s", want, out)
		}
	}
}
