package skilltext

import (
	"strings"
	"testing"
)

func TestGxDesignReportsSlicesFromWebQueue(t *testing.T) {
	raw := readFile(t, "gx-design/SKILL.md")
	design := collapseSpace(raw)
	step := sectionAfter(t, design, "9. **Otherwise**", "## Amending the spec")
	requirePhrases(t, "gx-design step 9", step, "each Slice in list order", "web Queue", "gx files url <path>")
	requirePhrases(t, "gx-design item 1", sectionAfter(t, design, "1. **After Branch.**", "2. **No map yet.**"),
		"any of the Design's Slices has its stored branch", "no Slice epic exists",
		"$(gx tickets root)/<epic>/ticket.md")
	if strings.Contains(design, "slices:` field from `gx tickets show") {
		t.Error("gx-design reads slices with gx tickets show --json, which refuses an epic address")
	}
	for _, banned := range []string{"TUI Queue", "Queue tab"} {
		if strings.Contains(raw, banned) {
			t.Errorf("gx-design still says %q", banned)
		}
	}
}
