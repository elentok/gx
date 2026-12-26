package designtext

import (
	"fmt"
	"os"
	"testing"

	"github.com/elentok/gx/skills/skilltext"
)

var (
	readFile            = skilltext.ReadFile
	normalizeSpace      = skilltext.NormalizeSpace
	bundleMarkdownFiles = skilltext.MarkdownFiles
	checkAnchors        = skilltext.CheckAnchors
	collapseSpace       = skilltext.NormalizeSpace
	requirePhrases      = skilltext.RequirePhrases
	sectionAfter        = skilltext.SectionAfter
	section             = skilltext.Section
)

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

// TestMain runs the tests from the bundle directory, so they name skill files
// by their bundle path.
func TestMain(m *testing.M) {
	if err := os.Chdir("../.."); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}
