// Package newmaptest holds the tests of an Initiative's files in a new map. They
// live here because cmd/ticketsflow is at its test size limit.
package newmaptest

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	ticketscmd "github.com/elentok/gx/cmd/tickets"
	"github.com/elentok/gx/cmd/ticketsflow"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/schema"
)

func TestMain(m *testing.M) { cmdtest.Main(m) }

func writeSource(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestNewMapCopiesTheInitiativeFiles(t *testing.T) {
	for _, tc := range []struct {
		name  string
		image bool
	}{
		{"files and images", true},
		{"files and no images", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, repo := cmdtest.IsolateTicketStore(t), testutil.TempRepo(t)
			project := cmdtest.AddProject(t, store, "mine", repo)
			if tc.image {
				writeSource(t, filepath.Join(project, "init", "images", "a.png"), "png")
			}
			writeSource(t, filepath.Join(project, "init", ".attached-files", "aaaa", "notes.txt"), "hello")

			var out bytes.Buffer
			env := cmdbase.Env{Stdout: &out, Stderr: &bytes.Buffer{}, Getwd: func() (string, error) { return repo, nil }, Env: cmdtest.EnvFor(t)}
			verbs := ticketsflow.Commands(ticketsflow.Deps{Env: env, CommandTree: cmdtest.FakeTree})
			args := []string{"tickets", "epic", "add", "mine:m", "--kind", "map", "--initiative", "init", "--milestone", "one", "--body", "## Initial prompt\n\ngoal\n"}
			if err := cmdtest.Run(t, env, args, ticketscmd.New(ticketscmd.Deps{Env: env}, verbs...)); err != nil {
				t.Fatal(err)
			}

			epic := filepath.Join(project, "m")
			copied := filepath.Join(epic, ".attached-files", "aaaa", "notes.txt")
			if b, err := os.ReadFile(copied); err != nil || string(b) != "hello" {
				t.Errorf("copy = %q, %v", b, err)
			}
			want := "## Initial prompt\n\ngoal\n\n"
			if tc.image {
				want += "Images:\n" + filepath.Join(epic, "images", "a.png") + "\n\n"
			}
			want += "Files:\n" + copied + "\n"
			raw, err := os.ReadFile(filepath.Join(epic, "ticket.md"))
			if err != nil {
				t.Fatal(err)
			}
			if _, got, _ := schema.SplitFrontmatter(string(raw)); got != want {
				t.Errorf("body = %q, want %q", got, want)
			}

			// What git does with the line is asserted by the promote tests.
			ignore, err := os.ReadFile(filepath.Join(store, ".gitignore"))
			if err != nil || !strings.Contains(string(ignore), ".attached-files/\n") {
				t.Errorf(".gitignore = %q, %v", ignore, err)
			}
		})
	}
}
