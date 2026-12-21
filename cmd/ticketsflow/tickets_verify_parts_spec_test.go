package ticketsflow

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/elentok/gx/testutil"
)

// sliceSetup is a Slice epic demo-impl of the demo Design with no spec in the cwd.
func sliceSetup(t *testing.T) (d Deps, project, plan string) {
	t.Helper()
	d, project, manifest := setupPublish(t)
	writeMapDesign(t, project, "demo", "demo-impl")
	testutil.Mkdir(t, filepath.Join(project, "demo-impl"))
	testutil.WriteFile(t, filepath.Join(project, "demo-impl"), "ticket.md", "---\nstatus: open\n---\n")
	plan = filepath.Join(filepath.Dir(manifest), "plan.yaml")
	testutil.WriteFile(t, filepath.Dir(plan), "plan.yaml", smallPlan)
	return d, project, plan
}

func verifyPartsArgs(plan string, extra ...string) []string {
	return append([]string{"tickets", "verify-parts", "mine:demo-impl", "--plan", plan, "--round", "1", "--cap-stop"}, extra...)
}

func specLine(t *testing.T, d Deps) string {
	t.Helper()
	var parts []verifyPartDraft
	if err := yaml.Unmarshal([]byte(publishOut(d)), &parts); err != nil || len(parts) != 1 {
		t.Fatalf("decode drafts (err %v):\n%s", err, publishOut(d))
	}
	for line := range strings.SplitSeq(parts[0].Body, "\n") {
		if path, ok := strings.CutPrefix(line, "Spec: "); ok {
			return path
		}
	}
	t.Fatalf("no Spec line in\n%s", parts[0].Body)
	return ""
}

func TestVerifyParts_SpecInDesignTrackerDir(t *testing.T) {
	d, project, plan := sliceSetup(t)
	want := filepath.Join(project, "demo", "spec.md")
	testutil.WriteFile(t, filepath.Dir(want), "spec.md", verifySpec)
	if err := execute(t, verifyPartsArgs(plan), d); err != nil {
		t.Fatalf("verify-parts: %v", err)
	}
	if got := specLine(t, d); got != filepath.ToSlash(want) {
		t.Errorf("spec path = %q, want %q", got, want)
	}
}

func TestVerifyParts_SpecInOtherWorktree(t *testing.T) {
	d, _, plan := sliceSetup(t)
	main, other := testutil.TempRepoWithLinkedWorktree(t, "impl")
	want := filepath.Join(main, "docs", "specs", "demo.md")
	testutil.Mkdir(t, filepath.Dir(want))
	testutil.WriteFile(t, filepath.Dir(want), "demo.md", verifySpec)
	d.Getwd = func() (string, error) { return other, nil }
	if err := execute(t, verifyPartsArgs(plan), d); err != nil {
		t.Fatalf("verify-parts: %v", err)
	}
	if got, _ := filepath.EvalSymlinks(specLine(t, d)); got != mustReal(t, want) {
		t.Errorf("spec path = %q, want %q", got, want)
	}
}

func mustReal(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestVerifyParts_SpecNotFoundListsEveryPath(t *testing.T) {
	d, project, plan := sliceSetup(t)
	err := execute(t, verifyPartsArgs(plan), d)
	if err == nil {
		t.Fatal("want an error when no spec exists")
	}
	for _, want := range []string{
		"read verify spec (tried ", filepath.Join("docs", "specs", "demo.md"),
		filepath.Join(project, "demo", "spec.md"), filepath.Join(project, "demo-impl", "spec.md"), "worktrees searched",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
	if !strings.HasPrefix(err.Error(), "read verify spec (tried") {
		t.Errorf("error %q must start with the read verify spec prefix", err)
	}
}

func TestVerifyParts_OutDir(t *testing.T) {
	d, project, plan := sliceSetup(t)
	testutil.WriteFile(t, filepath.Join(project, "demo"), "spec.md", verifySpec)
	dir := filepath.Join(t.TempDir(), "new", "parts")
	if err := execute(t, verifyPartsArgs(plan, "--out-dir", dir), d); err != nil {
		t.Fatalf("verify-parts --out-dir: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "index.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var index []struct {
		Slug     string `yaml:"slug"`
		Type     string `yaml:"type"`
		BodyFile string `yaml:"body_file"`
	}
	if err := yaml.Unmarshal(raw, &index); err != nil || len(index) != 1 {
		t.Fatalf("index (err %v):\n%s", err, raw)
	}
	e := index[0]
	body, err := os.ReadFile(filepath.Join(dir, e.BodyFile))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(e.Slug, "verify-r1-cap-part-") || e.Type != "verify" || e.BodyFile != e.Slug+".md" {
		t.Errorf("index entry = %+v", e)
	}
	if !strings.HasPrefix(string(body), "# Verify round 1 stories ") || strings.Contains(string(body), "body: |") || strings.HasPrefix(string(body), " ") {
		t.Errorf("body is not body-only:\n%s", body)
	}
	lines := strings.Split(strings.TrimSpace(publishOut(d)), "\n")
	if len(lines) != 1 || !strings.HasPrefix(lines[0], e.Slug+" verify ") || !strings.HasSuffix(lines[0], filepath.Join(dir, e.BodyFile)) {
		t.Errorf("stdout = %q", publishOut(d))
	}

	before, _ := os.ReadFile(filepath.Join(dir, "index.yaml"))
	d.Stdout.(interface{ Reset() }).Reset()
	err = execute(t, verifyPartsArgs(plan, "--out-dir", dir), d)
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("second run error = %v, want already exists", err)
	}
	after, _ := os.ReadFile(filepath.Join(dir, "index.yaml"))
	if string(before) != string(after) || publishOut(d) != "" {
		t.Errorf("second run wrote output or changed index")
	}
}
