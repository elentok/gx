package mockreview

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
)

const mockCheck = "\n# Build\n\n## Mock check\n\n- mock.html, open, 390px, parts: header\n"

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// writeEpic writes an epic of one done implement ticket and returns its path.
func writeEpic(t *testing.T, epicPath, frontmatter, body string) string {
	t.Helper()
	writeFile(t, filepath.Join(epicPath, "ticket.md"), "---\nstatus: open\n"+frontmatter+"---\n")
	writeFile(t, filepath.Join(epicPath, "issues", "01-build.md"),
		"---\nid: \"01\"\nstatus: done\ntype: implement\n---\n"+body)
	return epicPath
}

func mockReviews(t *testing.T, epicPath string) int {
	t.Helper()
	count := 0
	for _, tk := range tickets.LoadEpic(filepath.Dir(epicPath), filepath.Base(epicPath)).Tickets {
		if tk.IsMockReview() {
			count++
		}
	}
	return count
}

func TestEnsureAdded_AddsOneTicketOnce(t *testing.T) {
	epic := writeEpic(t, filepath.Join(t.TempDir(), "p", "e"), "", mockCheck)

	for call, want := range []bool{true, false} {
		added, err := EnsureAdded(epic)
		if err != nil || added != want {
			t.Fatalf("call %d: EnsureAdded = %v, %v, want %v", call+1, added, err, want)
		}
	}

	if got := mockReviews(t, epic); got != 1 {
		t.Errorf("mock review tickets = %d, want 1", got)
	}
}

func TestEnsureAdded_AsksTheProjectForTheFixture(t *testing.T) {
	for _, c := range []struct {
		name, file string
		want       bool
	}{
		{"with the fixture", "testutil/gxfixture/f.go", true},
		{"without the fixture", "main.go", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			repo := testutil.TempRepo(t)
			testutil.WriteFile(t, repo, c.file, "package p")
			testutil.GitOutput(t, repo, "add", ".")
			testutil.GitOutput(t, repo, "commit", "-m", "code")
			project := filepath.Join(t.TempDir(), "p")
			testutil.WriteFile(t, project, "project.json", fmt.Sprintf(`{"repo": %q}`, repo))
			epic := writeEpic(t, filepath.Join(project, "e"), "", mockCheck)

			added, err := EnsureAdded(epic)

			if err != nil || added != c.want {
				t.Fatalf("EnsureAdded = %v, %v, want %v", added, err, c.want)
			}
		})
	}
}

func TestEnsureAdded_Skips(t *testing.T) {
	cases := []struct{ name, dir, frontmatter, body string }{
		{"no mock check", "e", "", "\n# Build\n"},
		{"one-offs epic", tickets.OneOffsEpic, "", mockCheck},
		{"map", "e", "kind: map\n", mockCheck},
		{"backlog", "e", "kind: backlog\n", mockCheck},
		{"merged", "e", "merged_at: 2026-01-02T03:04:05Z\n", mockCheck},
		{"complete", "e", "completed_at: 2026-01-02T03:04:05Z\n", mockCheck},
		{"archived", filepath.Join(".archive", "e"), "", mockCheck},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			epic := writeEpic(t, filepath.Join(t.TempDir(), "p", c.dir), c.frontmatter, c.body)

			added, err := EnsureAdded(epic)

			if err != nil || added {
				t.Fatalf("EnsureAdded = %v, %v, want false", added, err)
			}
			if got := mockReviews(t, epic); got != 0 {
				t.Errorf("mock review tickets = %d, want 0", got)
			}
		})
	}
}
