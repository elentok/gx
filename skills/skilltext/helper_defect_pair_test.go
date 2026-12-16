package skilltext

import "testing"

// The wait ban names ScheduleWakeup for a subagent and for a background check, and the
// implement and verify skills link to it.
func requireWaitBansScheduleWakeup(t *testing.T) {
	t.Helper()
	trk := readFile(t, "gx-local-tracker.md")
	requirePhrases(t, "tracker subagent bullet", collapseSpace(section(t, trk, "- **Start every subagent in one turn, then wait.**", "- **On a tier override")),
		"`ScheduleWakeup`", "`until` loop", "`echo waiting`", "background `gx check`")
	requirePhrases(t, "tracker check-outlasts section", collapseSpace(section(t, trk, "### A check that outlasts the shell limit", "## Claiming")),
		"`ScheduleWakeup`", "`sleep`", "`until` loop")
	checkAnchors(t, "gx-implement/SKILL.md", "(../gx-local-tracker.md#skill-conventions)")
	checkAnchors(t, "gx-verify-epic/collect-and-lone.md", "(../gx-local-tracker.md#skill-conventions)")
}

func TestGxDesignHelperDefectPair(t *testing.T) {
	checkAnchors(t, "gx-to-spec/SKILL.md",
		"verification helper", "name one real defect pair before drafting that helper's gate stories",
		"runnable artifact format", "the defective side is caught, the fixed side is clean")
	checkAnchors(t, "gx-design/review-rubric.md",
		"add a verification helper", "no real defect pair named before its gate stories is a finding",
		"no runnable artifact format", "no expected output for each side")
}
