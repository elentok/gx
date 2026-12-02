package designflows

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
	"github.com/elentok/gx/tickets/ticketspec"
)

func TestCodeAreasScenario_SeedsOneMapWithTheSectionAndOneWithout(t *testing.T) {
	t.Parallel()
	r := start(t, "code-areas")

	got := r.Gx(t, "tickets", "section", "demo:areas-epic", ticketspec.CodeAreasHeading)
	for _, want := range []string{"### Readme area", "- Files: `README.md`"} {
		if !strings.Contains(got, want) {
			t.Errorf("areas-epic section lacks %q:\n%s", want, got)
		}
	}
	if out, err := r.TryGx(t, "tickets", "section", "demo:no-areas-epic", ticketspec.CodeAreasHeading); err == nil {
		t.Errorf("no-areas-epic has a code areas section:\n%s", out)
	}
	for _, addr := range []string{"demo:areas-epic", "demo:no-areas-epic"} {
		if md := r.mapMD(t, addr); !strings.Contains(md, "design_step: create-tickets\n") {
			t.Errorf("%s is not a reviewed Design:\n%s", addr, md)
		}
	}

	// A plan drafts for both: the area map takes `area`, the plain one does not.
	const plan = "tickets:\n  - slug: one\n    title: One thing\n    window: 40000\n"
	r.draft(t, "demo:areas-epic-impl", plan+"    area: Readme area\n")
	r.draft(t, "demo:no-areas-epic-impl", plan)
	r.Stop(t)
}

func (r *running) mapMD(t *testing.T, addr string) string {
	t.Helper()
	proj, name, _ := strings.Cut(addr, ":")
	root := filepath.Dir(filepath.Dir(r.StateDir))
	data, err := os.ReadFile(filepath.Join(root, "data", "gx", "tickets", proj, name, "ticket.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// draft runs `gx tickets draft` from the demo repo, where it checks the paths.
func (r *running) draft(t *testing.T, addr, plan string) {
	t.Helper()
	planPath := filepath.Join(t.TempDir(), "plan.yaml")
	if err := os.WriteFile(planPath, []byte(plan), 0o644); err != nil {
		t.Fatal(err)
	}
	// The fixture PATH has no git or rg, which draft needs; link only those two.
	tools := t.TempDir()
	for _, name := range []string{"git", "rg"} {
		bin, err := exec.LookPath(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(bin, filepath.Join(tools, name)); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(fixturetest.GxBin, "tickets", "draft", addr, "--plan", planPath, "--no-gopls")
	cmd.Dir = filepath.Join(filepath.Dir(filepath.Dir(r.StateDir)), "repo")
	cmd.Env = append(slices.Clone(r.Env), "PATH="+tools)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("draft %s: %v\n%s", addr, err, out)
	}
}
