package ticketsreview

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/git"
)

func TestExecute_TicketsReviewBundle_ListsCommitlessSplitParents(t *testing.T) {
	t.Parallel()
	repo, store := reviewBundleRepo(t, map[string]string{"pkg/a.go": "package pkg\n"})
	scratch := filepath.Join(store, "proj")
	ticket := func(id, status, typ, parent string, commitless bool) {
		fm := "---\nid: \"" + id + "\"\nstatus: " + status + "\ntype: " + typ + "\n"
		if parent != "" {
			fm += "parent: \"" + parent + "\"\n"
		}
		if commitless {
			fm += "commitless: true\n"
		}
		cmdtest.WriteEpicTicket(t, scratch, "epic", id+"-t.md", fm+"---\n\n# Title "+id+"\n")
	}
	ticket("10", "done", "implement", "", true) // listed with 11 and 12
	ticket("11", "done", "implement", "10", false)
	ticket("12", "done", "implement", "10", false)
	ticket("20", "done", "implement", "", false) // has commits of its own
	ticket("21", "done", "implement", "20", false)
	ticket("30", "done", "implement", "", true) // trailer commit, bare
	ticket("31", "done", "implement", "30", false)
	ticket("40", "done", "implement", "", true) // trailer commit, project-qualified
	ticket("41", "done", "implement", "40", false)
	ticket("50", "done", "implement", "", true) // only child is cancelled
	ticket("51", "cancelled", "implement", "50", false)
	ticket("60", "done", "implement", "", true) // nested split
	ticket("61", "done", "implement", "60", true)
	ticket("62", "done", "implement", "61", false)
	ticket("70", "open", "implement", "02", false) // fix child of the code-review ticket
	ticket("81", "done", "implement", "", true)    // commitless leaf with a trailer commit
	for id, deviation := range map[string]string{"10": "parent deviation", "80": "leaf deviation"} {
		cmdtest.WriteEpicTicket(t, scratch, "epic", id+"-t.md",
			"---\nid: \""+id+"\"\nstatus: done\ntype: implement\ncommitless: true\n---\n\n# Title "+id+"\n\n## Spec deviations\n\n- "+deviation+"\n")
	}
	env := cmdtest.EnvFor(t)
	for _, id := range []string{"epic/30", "proj:epic/40", "epic/81"} {
		if _, stderr, err := git.Run(repo, env, "commit", "--allow-empty", "-m", "work\n\nRalph-Loop-Ticket: "+id); err != nil {
			t.Fatalf("git commit: %v\n%s", err, stderr)
		}
	}

	out := filepath.Join(t.TempDir(), "bundle")
	if _, err := runIn(t, repo, "tickets", "review-bundle", "proj:epic", "--out", out); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(out, "index.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, section, _ := strings.Cut(string(data), "Tickets with no commit, left out of M:")
	section, _, _ = strings.Cut(section, "\n\n")
	want := "\n- proj:epic/10\n- proj:epic/50\n- proj:epic/60\n- proj:epic/61\n- proj:epic/80"
	if section != want {
		t.Errorf("left-out list = %q, want %q", section, want)
	}

	// Commitless tickets with no commit have no digest entry; the others keep theirs.
	var digests strings.Builder
	files, err := filepath.Glob(filepath.Join(out, "tickets-*.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		text, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		digests.Write(text)
	}
	all := digests.String()
	for _, id := range []string{"10", "50", "60", "61", "80"} {
		if strings.Contains(all, "## proj:epic/"+id+" ") {
			t.Errorf("digests have an entry for left-out ticket %s", id)
		}
	}
	for _, id := range []string{"11", "20", "30", "40", "62", "81"} {
		if !strings.Contains(all, "## proj:epic/"+id+" ") {
			t.Errorf("digests lack an entry for ticket %s", id)
		}
	}
	if want := fmt.Sprintf("Code-changing tickets (M): %d\n", strings.Count(all, "## proj:epic/")); !strings.Contains(string(data), want) {
		t.Errorf("index.md missing %q:\n%s", want, data)
	}
	for _, line := range []string{"proj:epic/10: - parent deviation\n", "proj:epic/80: - leaf deviation\n"} {
		if !strings.Contains(all, line) {
			t.Errorf("last digest lost the deviation line %q:\n%s", line, all)
		}
	}
}

func TestExecute_TicketsReviewBundle_NoSplitParentsReadsNone(t *testing.T) {
	t.Parallel()
	repo, _ := reviewBundleRepo(t, map[string]string{"pkg/a.go": "package pkg\n"})
	out := filepath.Join(t.TempDir(), "bundle")
	if _, err := runIn(t, repo, "tickets", "review-bundle", "proj:epic", "--out", out); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(out, "index.md"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "Tickets with no commit, left out of M: none\n"; !strings.Contains(string(data), want) {
		t.Errorf("index.md missing %q:\n%s", want, data)
	}
}
