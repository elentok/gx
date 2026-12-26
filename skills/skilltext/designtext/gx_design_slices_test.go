package designtext

import (
	"strings"
	"testing"
)

// A split Design numbers its Slices, so only the publish address and the
// empty-list fallback may still build <epic>-impl.
func TestGxDesignFindsSlicesFromList(t *testing.T) {
	design := collapseSpace(readFile(t, "gx-design/SKILL.md"))
	tracker := collapseSpace(readFile(t, "gx-tracker-epics.md"))
	top := sectionAfter(t, design, "# gx Design", "## Prefer the correct fix")
	item1 := sectionAfter(t, design, "1. **After Branch.**", "2. **No map yet.**")
	branch := designStep(t, "slices.md", "8")
	end := sectionAfter(t, design, "## After every run", "`Next:` only marks")

	for _, c := range []struct{ name, text, anchor string }{
		{"item 1", item1, "**Empty list.**"},
		{"item 1", item1, "`slices[].epic`"},
		{"item 1", item1, "$(gx tickets root)/<epic>/drafts/manifest.yaml"},
		{"step 8", branch, "**Split Design:**"},
		{"step 8", branch, "never ask which branch to start from"},
		{"step 8", branch, "merge that epic first"},
		{"step 8", branch, "**One-Slice Design:**"},
		{"run end", end, "every Slice epic in list order"},
		{"run end", end, "<epic>-impl-1, <epic>-impl-2"},
		{"tracker doc", tracker, "first Slice's branch"},
		{"design_step list", top, "first Slice's branch"},
	} {
		if got := strings.Count(c.text, c.anchor); got != 1 {
			t.Errorf("%s has %d copies of %q, want 1", c.name, got, c.anchor)
		}
	}
	for name, text := range map[string]string{"tracker doc": tracker, "design_step list": top} {
		if strings.Contains(text, "<epic>-impl") {
			t.Errorf("%s still says <epic>-impl", name)
		}
	}
	slices := collapseSpace(readFile(t, "gx-design/slices.md"))
	if got := strings.Count(design, "<epic>-impl`") + strings.Count(slices, "<epic>-impl`"); got != 2 {
		t.Errorf("gx-design names <epic>-impl %d times, want the publish address and the fallback", got)
	}
}

func TestGxDesignReportsSlicesFromWebQueue(t *testing.T) {
	raw := readFile(t, "gx-design/SKILL.md")
	design := collapseSpace(raw)
	step := sectionAfter(t, design, "9. **Otherwise**", "## Scope answers")
	requirePhrases(t, "gx-design step 9", step, "each Slice in list order", "web Queue", "gx files url <path>")
	requirePhrases(t, "gx-design item 1", sectionAfter(t, design, "1. **After Branch.**", "2. **No map yet.**"),
		"any of the Design's Slices has its stored branch", "no Slice epic exists",
		"$(gx tickets root)/<epic>/ticket.md")
	all := designAll(t)
	if strings.Contains(collapseSpace(all), "slices:` field from `gx tickets show") {
		t.Error("gx-design reads slices with gx tickets show --json, which refuses an epic address")
	}
	for _, banned := range []string{"TUI Queue", "Queue tab"} {
		if strings.Contains(all, banned) {
			t.Errorf("gx-design still says %q", banned)
		}
	}
}
