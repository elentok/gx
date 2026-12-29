package skills

import (
	"strings"
	"testing"

	"github.com/elentok/gx/skills/skilltext"
)

// TestPresentationSkillHoldsItsRules pins the anchors of gx-presentation: its
// sections, commands, component types and limits.
func TestPresentationSkillHoldsItsRules(t *testing.T) {
	raw := skilltext.NormalizeSpace(readFile(t, "gx-presentation/SKILL.md"))
	for _, want := range []string{
		"## When to use", "## Before writing", "## Project and name", "## Write and save",
		"## Change a presentation", "## Images", "## Slide format", "## Good slides", "## Question cards",
		"gx presentations create", "gx presentations save", "--base <revision>", "gx presentations show",
		"gx presentations add-image", "gx presentations list", "```gx-question", "Just make it", "`scratch`",
		"`opening`", "`content`", "`text`", "`list`", "`cards`", "`table`", "`diagram`", "`image`",
		"1 to 3 cards", "2 to 5 columns", "more than 100 words", "1 to 40 characters", "20 MB",
		"`#/presentations/`", "`?n=`", "`%3A`",
	} {
		if !strings.Contains(raw, want) {
			t.Errorf("gx-presentation/SKILL.md must hold %q", want)
		}
	}
	for _, banned := range []string{"gx-grilling", "gx files url"} {
		if strings.Contains(raw, banned) {
			t.Errorf("gx-presentation/SKILL.md must not name %q", banned)
		}
	}
}
