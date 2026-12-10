package skills_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	skillscmd "github.com/elentok/gx/cmd/skills"
	"github.com/elentok/gx/skills"
	"github.com/elentok/gx/testutil"
)

// homeSkillsDeps is the production wiring under a temporary HOME.
func homeSkillsDeps(t *testing.T) (d skillscmd.Deps, home string, out *bytes.Buffer) {
	t.Helper()
	out = &bytes.Buffer{}
	env := cmdbase.Env{Env: cmdtest.TempEnv(t), Stdout: out, Stderr: &bytes.Buffer{}}
	d = skillscmd.DefaultDeps(env.Dirs(), "")
	d.Env = env
	home, err := env.Dirs().Home()
	if err != nil {
		t.Fatalf("Home: %v", err)
	}
	return d, home, out
}

func writerAgentPath(home string) string {
	return filepath.Join(home, ".claude", "agents", "gx-writer.md")
}

func mustRun(t *testing.T, d skillscmd.Deps, args ...string) {
	t.Helper()
	if err := run(t, d, args...); err != nil {
		t.Fatalf("skills %s: %v", strings.Join(args, " "), err)
	}
}

func TestAgents_InstallWritesLeanWriterOnlyForClaude(t *testing.T) {
	t.Parallel()
	d, home, out := homeSkillsDeps(t)

	mustRun(t, d, "install")

	data, err := os.ReadFile(writerAgentPath(home))
	if err != nil {
		t.Fatalf("agent file: %v", err)
	}
	for _, want := range []string{"\nname: gx-writer\n", "\ntools: Bash, Read, Edit, Write\n"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("agent file lacks %q:\n%s", want, data)
		}
	}
	if strings.Contains(string(data), "\n  - gx-unslop\n") {
		t.Errorf("agent file preloads manual-only gx-unslop:\n%s", data)
	}
	matches, _ := filepath.Glob(filepath.Join(home, ".agents", "*", "gx-writer.md"))
	flat, _ := filepath.Glob(filepath.Join(home, ".agents", "gx-writer.md"))
	nested, _ := filepath.Glob(filepath.Join(home, ".*", "skills", "claudeagents"))
	if found := append(append(matches, flat...), nested...); len(found) != 0 {
		t.Errorf("agent file leaked into other roots: %v", found)
	}

	out.Reset()
	mustRun(t, d, "install")
	if want := "skipped    " + writerAgentPath(home); !strings.Contains(out.String(), want) {
		t.Errorf("second run output lacks %q", want)
	}

	out.Reset()
	mustRun(t, d, "list")
	if want := "gx Claude agents: managed-copy, roots " + filepath.Dir(writerAgentPath(home)); !strings.Contains(out.String(), want) {
		t.Errorf("list = %q, want %q", out.String(), want)
	}
}

func writeUserAgent(t *testing.T, home string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(writerAgentPath(home)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(writerAgentPath(home), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAgents_ConflictDoesNotStopTheBundleAndForceResolvesIt(t *testing.T) {
	t.Parallel()
	d, home, out := homeSkillsDeps(t)
	writeUserAgent(t, home)

	err := run(t, d, "install")

	if err == nil || !strings.Contains(err.Error(), "Claude agents: ") || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("install = %v, want a Claude agents conflict", err)
	}
	if want := "conflicted " + writerAgentPath(home); !strings.Contains(out.String(), want) {
		t.Errorf("output lacks %q", want)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "skills", "gx.md")); err != nil {
		t.Errorf("bundle not installed: %v", err)
	}
	if data, _ := os.ReadFile(writerAgentPath(home)); string(data) != "mine" {
		t.Errorf("user's file changed: %q", data)
	}

	mustRun(t, d, "install", "--force", "gx-writer.md")
	if data, _ := os.ReadFile(writerAgentPath(home)); !strings.Contains(string(data), "name: gx-writer") {
		t.Errorf("forced file = %q", data)
	}
}

func TestAgents_BundleConflictDoesNotStopTheAgentFile(t *testing.T) {
	t.Parallel()
	d, home, _ := homeSkillsDeps(t)
	shared := filepath.Join(home, ".claude", "skills", "gx.md")
	if err := os.MkdirAll(filepath.Dir(shared), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(shared, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := run(t, d, "install"); err == nil {
		t.Fatal("install = nil, want a bundle conflict")
	}

	if _, err := os.Stat(writerAgentPath(home)); err != nil {
		t.Errorf("agent file not installed: %v", err)
	}
}

func TestAgents_UninstallRemovesTheFileAndKeepsAChangedOne(t *testing.T) {
	t.Parallel()
	d, home, out := homeSkillsDeps(t)
	mustRun(t, d, "install")
	mustRun(t, d, "uninstall")
	if _, err := os.Stat(writerAgentPath(home)); !os.IsNotExist(err) {
		t.Errorf("agent file after uninstall: %v, want gone", err)
	}

	mustRun(t, d, "install")
	if err := os.WriteFile(writerAgentPath(home), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	mustRun(t, d, "uninstall")

	if want := "conflicted " + writerAgentPath(home); !strings.Contains(out.String(), want) {
		t.Errorf("output lacks %q", want)
	}
	if data, _ := os.ReadFile(writerAgentPath(home)); string(data) != "mine" {
		t.Errorf("changed file = %q, want it kept", data)
	}
}

func TestAgents_RefreshInstallsAndRecordsAConflict(t *testing.T) {
	t.Parallel()
	d, home, out := homeSkillsDeps(t)

	if err := skillscmd.Refresh(d, out); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if _, err := os.Stat(writerAgentPath(home)); err != nil {
		t.Fatalf("agent file: %v", err)
	}

	writeUserAgent(t, home)
	_ = skillscmd.Refresh(d, out)
	problem := skills.ReadProblem(statusPathOf(t, d))
	if !strings.Contains(problem, "Claude agents: ") || !strings.Contains(problem, writerAgentPath(home)) {
		t.Errorf("recorded problem = %q, want the agent conflict", problem)
	}
}

func TestAgents_DevLinksFromTheCheckout(t *testing.T) {
	t.Parallel()
	d, home, out := homeSkillsDeps(t)
	repo := testutil.TempRepo(t)
	bundleDir := writeDevBundle(t, repo)
	d.Getwd = func() (string, error) { return repo, nil }

	mustRun(t, d, "install", "--dev")

	assertLink := func() {
		t.Helper()
		got, err := os.Readlink(writerAgentPath(home))
		if err != nil {
			t.Fatalf("Readlink: %v", err)
		}
		want := filepath.Join(bundleDir, "claudeagents", "gx-writer.md")
		if resolve(t, got) != resolve(t, want) {
			t.Errorf("link = %q, want %q", got, want)
		}
	}
	assertLink()

	if err := os.Remove(writerAgentPath(home)); err != nil {
		t.Fatal(err)
	}
	d.Getwd = func() (string, error) { return t.TempDir(), nil }
	if err := skillscmd.Refresh(d, out); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	assertLink()
}

func resolve(t *testing.T, path string) string {
	t.Helper()
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatalf("EvalSymlinks(%s): %v", path, err)
	}
	return real
}
