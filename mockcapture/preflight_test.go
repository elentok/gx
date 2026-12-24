package mockcapture

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// preflightSetup is a PATH folder and a worktree that pass the preflight,
// except for the parts named in without.
func preflightSetup(t *testing.T, opens bool, without ...string) (env []string, dir, log string) {
	t.Helper()
	tools, dir := t.TempDir(), t.TempDir()
	log = filepath.Join(t.TempDir(), "calls")
	open := `echo "### Browser ` + "`chromium`" + ` opened"`
	if !opens {
		open = `echo "no browser here" >&2; exit 1`
	}
	scripts := map[string]string{
		"go": "", "node": "", "pnpm": "",
		"playwright-cli": `echo "$(pwd -P) $*" >>'` + log + "'\ncase \"$2\" in open) " +
			strings.ReplaceAll(open, "`", "\\`") + ";; esac",
	}
	for _, name := range without {
		delete(scripts, name)
	}
	for name, script := range scripts {
		fakeTool(t, tools, name, script)
	}
	if err := os.MkdirAll(filepath.Join(dir, "webui", "node_modules"), 0o755); err != nil {
		t.Fatal(err)
	}
	return []string{"PATH=" + tools}, dir, log
}

func TestPreflight_MissingTool(t *testing.T) {
	for _, tool := range []string{"go", "node", "pnpm", "playwright-cli"} {
		t.Run(tool, func(t *testing.T) {
			env, dir, _ := preflightSetup(t, true, tool)
			err := Preflight(env, dir)
			if err == nil {
				t.Fatalf("Preflight without %s succeeded", tool)
			}
			for _, want := range []string{tool + " not found", "PATH row to agents.env", "gx server install"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not say %q", err, want)
				}
			}
		})
	}
}

func TestPreflight_NamesEveryMissingPart(t *testing.T) {
	dir := t.TempDir()
	err := Preflight([]string{"PATH=" + t.TempDir()}, dir)
	if err == nil {
		t.Fatal("Preflight with nothing installed succeeded")
	}
	for _, want := range []string{"go not found", "node not found", "pnpm not found",
		"web dependencies missing in " + filepath.Join(dir, "webui"), "playwright-cli not found"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not say %q", err, want)
		}
	}
}

func TestPreflight_MissingWebDependencies(t *testing.T) {
	env, dir, _ := preflightSetup(t, true)
	if err := os.RemoveAll(filepath.Join(dir, "webui", "node_modules")); err != nil {
		t.Fatal(err)
	}
	want := "web dependencies missing in " + filepath.Join(dir, "webui")
	if err := Preflight(env, dir); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("Preflight = %v, want %q", err, want)
	}
}

func TestPreflight_Browser(t *testing.T) {
	for _, tc := range []struct {
		name  string
		opens bool
		want  string
	}{
		{name: "opens", opens: true},
		{name: "does not open", want: "cannot open a browser"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env, dir, log := preflightSetup(t, tc.opens)
			err := Preflight(env, dir)
			if tc.want == "" && err != nil {
				t.Fatalf("Preflight = %v, want no error", err)
			}
			if tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "no browser here")) {
				t.Fatalf("Preflight = %v, want %q and the tool's output", err, tc.want)
			}
			data, _ := os.ReadFile(log)
			calls := strings.Split(strings.TrimSpace(string(data)), "\n")
			resolved, err := filepath.EvalSymlinks(dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(calls) != 2 || !strings.HasPrefix(calls[0], resolved+" -s=gx-preflight-") ||
				!strings.HasSuffix(calls[0], " open about:blank") ||
				calls[1] != strings.TrimSuffix(calls[0], "open about:blank")+"close" {
				t.Errorf("calls = %q, want open then close of one session in %s", calls, resolved)
			}
		})
	}
}
