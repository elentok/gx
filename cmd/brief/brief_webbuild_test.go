package brief

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/testutil"
)

// webBuildRepo is a repo whose web-build target runs the recipe lines, with an
// empty webui directory.
func webBuildRepo(t *testing.T, recipe ...string) string {
	t.Helper()
	repo := testutil.TempRepo(t)
	testutil.Mkdir(t, filepath.Join(repo, "webui"))
	testutil.WriteFile(t, repo, "Makefile", "web-build:\n\t@"+strings.Join(recipe, "\n\t@")+"\n")
	return repo
}

func TestBrief_WebBuildPassHidesOutput(t *testing.T) {
	t.Parallel()
	repo := webBuildRepo(t, "echo '(!) Some chunks are larger than 500 kB'", "pwd >built-in")

	out, code := runBriefCmd(t, repo, "-C", "webui", "web-build")

	lines := strings.Split(strings.TrimSpace(out), "\n")
	if code != 0 || len(lines) != 2 || !strings.HasPrefix(lines[0], "PASS web-build: web UI built in ") {
		t.Fatalf("exit %d, out:\n%s", code, out)
	}
	if got := recorded(t, filepath.Join(repo, "built-in"))[0]; evalSymlinks(t, got) != evalSymlinks(t, repo) {
		t.Errorf("make ran in %q, want the git root %q", got, repo)
	}
}

func TestBrief_WebBuildFailureShowsOnlyErrors(t *testing.T) {
	t.Parallel()
	// The subtests share this env, so the parent must own its temp dir.
	cmdtest.EnvFor(t)
	tests := []struct {
		name   string
		recipe []string
		want   []string
	}{
		{
			"type errors are grouped by file",
			[]string{"echo install-noise", `echo "src/a.ts(1,14): error TS2322: bad type."`, "exit 2"},
			[]string{"FAIL web-build: 1 failed in ", "src/a.ts\n  1 error\n    (1,14): error TS2322: bad type."},
		},
		{
			"a vite error starts the output",
			[]string{"echo install-noise", "echo '(!) Some chunks are large'", "echo 'error during build:'", "echo 'Could not resolve ./gone'", "exit 1"},
			[]string{"FAIL web-build: exit ", "\nerror during build:\nCould not resolve ./gone\n"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			out, code := runBriefCmd(t, webBuildRepo(t, tc.recipe...), "web-build")
			if code != 1 {
				t.Fatalf("exit %d, out:\n%s", code, out)
			}
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Errorf("missing %q in:\n%s", want, out)
				}
			}
			for _, noise := range []string{"install-noise", "chunks"} {
				if strings.Contains(out, noise) {
					t.Errorf("noise %q in:\n%s", noise, out)
				}
			}
		})
	}
}

func TestBrief_WebBuildRefusesArgs(t *testing.T) {
	t.Parallel()
	repo := webBuildRepo(t, "true")

	out, code := runBriefCmd(t, repo, "web-build", "--watch")

	if code != 2 || out != "brief: web-build takes no arguments\n" {
		t.Errorf("exit %d, out:\n%s", code, out)
	}
}
