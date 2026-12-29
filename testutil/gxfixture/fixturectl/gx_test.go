package fixturectl

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/serverenv"
)

type execCall struct {
	dir, path string
	argv, env []string
}

// gxFixture records one ready fixture with a saved server env and returns how to
// run the verb against it, collecting what would have been executed.
func gxFixture(t *testing.T) (calls *[]execCall, run func(args ...string) error) {
	t.Helper()
	base := t.TempDir()
	writeRecord(t, base, "gxf1", `{"pid":11,"scenario":"ready","worktree":"/w/mine"}`)
	root := filepath.Join(base, "gxf1")
	if err := WriteOutput(root, output.Output{PID: 11, Gx: "/fx/gx", Repo: "/fx/demo"}); err != nil {
		t.Fatal(err)
	}
	if err := serverenv.Write(root, []string{"HOME=/callers", "PWD=/w/mine", "HOME=/fx/home"}); err != nil {
		t.Fatal(err)
	}
	calls = &[]execCall{}
	return calls, func(args ...string) error {
		return runGxVerb(func(dir, path string, argv, env []string) error {
			*calls = append(*calls, execCall{dir, path, argv, env})
			return nil
		}, "ready", args, "/w/mine", []string{base}, time.Minute, func() { t.Fatal("waited for a ready fixture") })
	}
}

func TestGx_RunsTheFixturesGxWithItsServerEnvInItsDemoRepo(t *testing.T) {
	for _, args := range [][]string{{"server", "status"}, {"server", "logs", "--level", "warn"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			calls, run := gxFixture(t)
			if err := run(args...); err != nil {
				t.Fatal(err)
			}
			if len(*calls) != 1 {
				t.Fatalf("ran %d commands, want 1", len(*calls))
			}
			got := (*calls)[0]
			if want := append([]string{"/fx/gx"}, args...); got.path != "/fx/gx" || !slices.Equal(got.argv, want) {
				t.Errorf("ran %q %q, want %q", got.path, got.argv, want)
			}
			if got.dir != "/fx/demo" {
				t.Errorf("dir = %q, want the demo repo", got.dir)
			}
			// Go reads the first of two same-named variables, so only one may be left.
			if want := []string{"HOME=/fx/home", "PWD=/fx/demo"}; !slices.Equal(got.env, want) {
				t.Errorf("env = %q, want %q", got.env, want)
			}
		})
	}
}

func TestGx_RefusesServerInstallAndUninstall(t *testing.T) {
	for _, line := range []string{
		"server install",
		"server uninstall",
		"--json server install",
		"server --verbose uninstall",
		"server uninstall --help",
		"server --config x install",
	} {
		t.Run(line, func(t *testing.T) {
			calls, run := gxFixture(t)
			err := run(strings.Fields(line)...)
			if err == nil || !strings.Contains(err.Error(), "refusing") {
				t.Errorf("err = %v, want a refusal", err)
			}
			if len(*calls) != 0 {
				t.Errorf("ran %q", (*calls)[0].argv)
			}
		})
	}
}
