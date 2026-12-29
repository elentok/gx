package skills

import (
	"strings"
	"testing"
)

// TestFollowUpFilesRegressionAfterArchiveDate pins that a repeating flake is
// not dropped for matching an archived duplicate or obsolete ticket.
func TestFollowUpFilesRegressionAfterArchiveDate(t *testing.T) {
	raw := normalizeSpace(readFile(t, "gx-follow-up/SKILL.md"))
	for _, phrase := range []string{
		"An archived `duplicate` or `obsolete` ticket",
		"dated after the archive date",
		"file a regression",
		"cites no date → drop it",
		"`--query",
	} {
		if !strings.Contains(raw, normalizeSpace(phrase)) {
			t.Errorf("gx-follow-up must contain %q", phrase)
		}
	}
}

// TestFollowUpFilesRegressionAfterPromotedTargetIsDone pins that a done fix
// does not cover a later failure, and that callers cite the date it needs.
func TestFollowUpFilesRegressionAfterPromotedTargetIsDone(t *testing.T) {
	for file, phrases := range map[string][]string{
		"gx-follow-up/SKILL.md": {
			"An archived `promoted` ticket",
			"`gx tickets show` on each target",
			"not `done` or `cancelled` → drop it",
			"dated after the latest `done_at` of the targets → file a regression",
			"on or before that time, or a caller that cites no date → drop it",
			"No target has a `done_at`",
			"names no target address → drop it",
		},
		"gx-failing-tests.md": {"cites the date and time of the failing run"},
		"gx-evolve/SKILL.md":  {"the date of each failure it cites"},
	} {
		raw := normalizeSpace(readFile(t, file))
		for _, phrase := range phrases {
			if !strings.Contains(raw, normalizeSpace(phrase)) {
				t.Errorf("%s must contain %q", file, phrase)
			}
		}
	}
}
