package ticketsflow

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/testutil"
)

func TestExecute_TicketsEpics_ListsBareSlugsSortedExcludingArchive(t *testing.T) {
	store := cmdtest.IsolateTicketStore(t)
	repo := testutil.TempRepo(t)
	project := cmdtest.AddProject(t, store, "mine", repo)
	for _, name := range []string{"zebra-epic", "alpha-epic"} {
		testutil.EnsureEpicTicketMD(t, filepath.Join(project, name))
	}
	testutil.Mkdir(t, filepath.Join(project, ".archive"))
	// A stray file directly under the project should not be treated as an epic.
	testutil.WriteFile(t, project, "notes.txt", "not an epic")

	out, err := runIn(t, repo, "tickets", "epics")
	if err != nil {
		t.Fatalf("execute tickets epics: %v", err)
	}
	if want := "alpha-epic\nzebra-epic\n"; out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
}

func TestExecute_TicketsEpics_MapsFlagFiltersToWayfinderMapEpics(t *testing.T) {
	store := cmdtest.IsolateTicketStore(t)
	repo := testutil.TempRepo(t)
	project := cmdtest.AddProject(t, store, "mine", repo)
	for _, name := range []string{"zebra-epic", "alpha-epic"} {
		if err := os.MkdirAll(filepath.Join(project, name), 0755); err != nil {
			t.Fatalf("mkdir %s: %v", name, err)
		}
	}
	testutil.WriteFile(t, project, "alpha-epic/ticket.md", "---\nkind: map\nstatus: open\n---\n# alpha map")

	out, err := runIn(t, repo, "tickets", "epics", "--maps")
	if err != nil {
		t.Fatalf("execute tickets epics --maps: %v", err)
	}
	if want := "alpha-epic\n"; out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
}

func TestExecute_TicketsEpics_BacklogsFlagListsOnlyBacklogsAndMapsOmitThem(t *testing.T) {
	store := cmdtest.IsolateTicketStore(t)
	repo := testutil.TempRepo(t)
	project := cmdtest.AddProject(t, store, "mine", repo)
	testutil.WriteFile(t, project, "backlog-epic/ticket.md", "---\nkind: backlog\nstatus: open\n---\n# backlog")
	testutil.WriteFile(t, project, "map-epic/ticket.md", "---\nkind: map\nstatus: open\n---\n# map")
	testutil.WriteFile(t, project, "initiative-epic/ticket.md", "---\nkind: initiative\nstatus: open\n---\n# initiative")

	out, err := runIn(t, repo, "tickets", "epics")
	if err != nil {
		t.Fatalf("execute tickets epics: %v", err)
	}
	if want := "backlog-epic\ninitiative-epic\nmap-epic\n"; out != want {
		t.Errorf("no flag: stdout = %q, want %q", out, want)
	}

	for _, tc := range []struct{ flag, want string }{{"--backlogs", "backlog-epic\n"}, {"--maps", "map-epic\n"}, {"--initiatives", "initiative-epic\n"}} {
		out, err := runIn(t, repo, "tickets", "epics", tc.flag)
		if err != nil {
			t.Fatalf("execute tickets epics %s: %v", tc.flag, err)
		}
		if out != tc.want {
			t.Errorf("%s: stdout = %q, want %q", tc.flag, out, tc.want)
		}
	}
}

func TestExecute_TicketsEpics_EmptyProjectExitsZeroWithNoOutput(t *testing.T) {
	store := cmdtest.IsolateTicketStore(t)
	repo := testutil.TempRepo(t)
	cmdtest.AddProject(t, store, "mine", repo)

	out, err := runIn(t, repo, "tickets", "epics")
	if err != nil {
		t.Fatalf("execute tickets epics: %v", err)
	}
	if out != "" {
		t.Errorf("stdout = %q, want empty", out)
	}
}

func TestExecute_TicketsEpics_NotAGitRepo(t *testing.T) {
	dir := t.TempDir()

	_, err := runIn(t, dir, "tickets", "epics")
	if err == nil {
		t.Fatal("expected error when cwd is outside a git repo, got nil")
	}
	if !strings.Contains(err.Error(), "not inside a git repo") {
		t.Errorf("error = %q, want it to mention not being inside a git repo", err.Error())
	}
}
