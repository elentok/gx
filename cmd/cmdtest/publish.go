package cmdtest

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/cmd/cmdbase"

	"github.com/spf13/cobra"
)

// ShapeSections are the sections an implement ticket needs to pass the publish checks.
const ShapeSections = "\n## Test seams\n\nnone — covered elsewhere\n\n## Where to look\n\nnowhere\n"

// SetupPublish is project "mine" with a manifest of three tickets (b waits on a,
// c on b) and their body files in a temp dir. Env's output goes to buffers.
func SetupPublish(t *testing.T) (env cmdbase.Env, project, manifest string) {
	t.Helper()
	cwd, project := SetupEpicAddProject(t)
	env = cmdbase.Env{Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}, Getwd: func() (string, error) { return cwd, nil }, Env: EnvFor(t)}
	dir := t.TempDir()
	for _, n := range []string{"a", "b", "c"} {
		WriteTicketFile(t, filepath.Join(dir, n+".md"), "# "+n+"\n\nsee {{a}}\n"+ShapeSections)
	}
	manifest = WriteManifest(t, dir, `- slug: a
  type: implement
  expected_context_window: 40000
  body: a.md
- slug: b
  type: implement
  blocked_by: [a]
  body: b.md
- slug: c
  type: implement
  blocked_by: [b]
  body: c.md
`)
	return env, project, manifest
}

// WriteManifest writes content to dir's manifest.yaml and returns its path.
func WriteManifest(t *testing.T, dir, content string) string {
	t.Helper()
	path := filepath.Join(dir, "manifest.yaml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// IssueNames lists the files of the epic's issues folder; none when it is missing.
func IssueNames(t *testing.T, project, epic string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(project, epic, "issues"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// FakeTree is a small command tree for claim lint tests: `gx tickets add --slug`
// and `gx tickets publish`.
func FakeTree() *cobra.Command {
	root := &cobra.Command{Use: "gx"}
	tk := &cobra.Command{Use: "tickets"}
	add := &cobra.Command{Use: "add"}
	add.Flags().String("slug", "", "")
	tk.AddCommand(add, &cobra.Command{Use: "publish"})
	root.AddCommand(tk)
	return root
}
