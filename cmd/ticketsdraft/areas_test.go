package ticketsdraft

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

const areaBlocks = `## Code areas

### Alpha area

- Stories: 1, 2
- Files: ` + "`cmd/sym.go`" + ` (entry point ` + "`runAlpha`" + `)
- Test helpers: none

### Gamma area

- Stories: 3
- Files: ` + "`cmd/gamma_test.go`" + `
`

// areaPlan has two unchained tickets of one area and one of no area.
const areaPlan = `tickets:
  - slug: alpha
    title: Alpha thing
    window: 40000
    area: Alpha area
  - slug: beta
    title: Beta thing
    window: 40000
    area: Alpha area
  - slug: gamma
    title: Gamma thing
    window: 40000
    area: none
`

// areaSetup is a Design whose map body ends with section.
func areaSetup(t *testing.T, plan, section string) (d Deps, planPath, drafts string) {
	t.Helper()
	d, planPath, _ = draftSetup(t, plan)
	d.CommandTree = func() *cobra.Command { return &cobra.Command{Use: "gx"} }
	drafts = designMap(t, d)
	mapFile := filepath.Join(filepath.Dir(drafts), "ticket.md")
	body := readFile(t, mapFile) + "\n" + section
	if err := os.WriteFile(mapFile, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return d, planPath, drafts
}

func designDraft(t *testing.T, d Deps, plan string) (string, error) {
	t.Helper()
	var out strings.Builder
	d.Env.Stdout = &out
	err := execute(t, []string{"tickets", "draft", "mine:demo-impl", "--plan", plan}, d)
	return out.String(), err
}

func TestTicketsDraft_AreaPointersLandInTheBody(t *testing.T) {
	d, plan, drafts := areaSetup(t, areaPlan, areaBlocks)
	if out, err := designDraft(t, d, plan); err != nil {
		t.Fatalf("draft: %v\n%s", err, out)
	}
	alpha := readFile(t, filepath.Join(drafts, "draft-body-alpha.md"))
	want := "## Area pointers\n\n### Alpha area\n\n- Stories: 1, 2\n- Files: `cmd/sym.go` (entry point `runAlpha`)\n- Test helpers: none\n\n## "
	if !strings.Contains(alpha, want) || strings.Contains(alpha, "Gamma area") {
		t.Errorf("alpha body:\n%s", alpha)
	}
	if gamma := readFile(t, filepath.Join(drafts, "draft-body-gamma.md")); strings.Contains(gamma, "Area pointers") {
		t.Errorf("gamma names no area:\n%s", gamma)
	}

	// A re-run rewrites the section from the map.
	mapFile := filepath.Join(filepath.Dir(drafts), "ticket.md")
	changed := strings.Replace(readFile(t, mapFile), "- Stories: 1, 2", "- Stories: 9", 1)
	if err := os.WriteFile(mapFile, []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := designDraft(t, d, plan); err != nil {
		t.Fatalf("second draft: %v\n%s", err, out)
	}
	alpha = readFile(t, filepath.Join(drafts, "draft-body-alpha.md"))
	if !strings.Contains(alpha, "- Stories: 9") || strings.Count(alpha, "## Area pointers") != 1 {
		t.Errorf("alpha after re-run:\n%s", alpha)
	}
}

func TestTicketsDraft_AreaNameRefused(t *testing.T) {
	cases := []struct{ name, plan, section, want string }{
		{"unknown", strings.Replace(areaPlan, "area: none", "area: Nope", 1), areaBlocks,
			`gamma: unknown area "Nope"; the map's areas: Alpha area, Gamma area`},
		{"missing", strings.Replace(areaPlan, "    area: none\n", "", 1), areaBlocks,
			"gamma: name its `area`"},
		{"no section", areaPlan, "", `alpha: remove ` + "`area`" + `: the map has no "Code areas" section`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d, plan, drafts := areaSetup(t, c.plan, c.section)
			_, err := designDraft(t, d, plan)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %v, want %q", err, c.want)
			}
			if _, err := os.Stat(drafts); !os.IsNotExist(err) {
				t.Errorf("refused draft wrote %s: %v", drafts, err)
			}
		})
	}
}

func TestTicketsDraft_BadAreaPathIsAMiss(t *testing.T) {
	d, plan, _ := areaSetup(t, areaPlan, strings.Replace(areaBlocks, "cmd/sym.go", "cmd/gone.go", 1))
	out, err := designDraft(t, d, plan)
	requireExit1(t, err, out)
	if !strings.Contains(out, "miss: alpha: ") || !strings.Contains(out, "cmd/gone.go") {
		t.Errorf("output:\n%s", out)
	}
}

// publishArea drafts, hands in and publishes plan.
func publishArea(t *testing.T, plan, section string) (d Deps, drafts string) {
	t.Helper()
	d, planPath, drafts := areaSetup(t, plan, section)
	if out, err := designDraft(t, d, planPath); err != nil {
		t.Fatalf("draft: %v\n%s", err, out)
	}
	manifest := filepath.Join(drafts, "manifest.yaml")
	for _, slug := range []string{"alpha", "beta", "gamma"} {
		fillBody(t, manifest, slug)
		if err := execute(t, []string{"tickets", "draft", "submit", "mine:demo-impl", slug}, d); err != nil {
			t.Fatalf("submit %s: %v", slug, err)
		}
	}
	if err := execute(t, []string{"tickets", "publish", "mine:demo-impl"}, d); err != nil {
		t.Fatalf("publish: %v", err)
	}
	return d, drafts
}

func publishedBodies(t *testing.T, drafts string) string {
	t.Helper()
	issues := filepath.Join(filepath.Dir(filepath.Dir(drafts)), "demo-impl", "issues")
	files, err := filepath.Glob(filepath.Join(issues, "*.md"))
	if err != nil || len(files) != 3 {
		t.Fatalf("published tickets = %v (%v), want 3", files, err)
	}
	var all strings.Builder
	for _, f := range files {
		all.WriteString(readFile(t, f))
	}
	return all.String()
}

func TestTicketsDraft_UnchainedTicketsOfOneAreaPublish(t *testing.T) {
	_, drafts := publishArea(t, areaPlan, areaBlocks)
	if got := publishedBodies(t, drafts); strings.Count(got, "## Area pointers") != 2 {
		t.Errorf("published bodies:\n%s", got)
	}
}

func TestTicketsDraft_MapWithoutAreasPublishes(t *testing.T) {
	plan := strings.NewReplacer("    area: Alpha area\n", "", "    area: none\n", "").Replace(areaPlan)
	_, drafts := publishArea(t, plan, "")
	if got := publishedBodies(t, drafts); strings.Contains(got, "Area pointers") {
		t.Errorf("published bodies:\n%s", got)
	}
}
