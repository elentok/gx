package skilltext

import (
	"strings"
	"testing"
)

// The spec writer writes the plan file, and one file says what is in it.
func TestSpecWriterWritesThePlanFile(t *testing.T) {
	checkAnchors(t, "gx-to-spec/SKILL.md", "[plan-file.md](plan-file.md)")
	checkAnchors(t, "gx-to-spec/plan-file.md",
		"`docs/specs/<epic-slug>.tickets.yaml`", "(../gx-to-tickets/SKILL.md)", "(../gx-to-tickets/verify-planning.md)",
		"`stories`", "`creates`", "`needs_run: true`", "## Fixes", "`design: true`", "`gx tickets check-plan <project:epic>`")
	checkAnchors(t, "gx-design/SKILL.md", "(../gx-to-spec/plan-file.md)", "description `spec writer`")
}

// The benchmark measures the checker by its subagent's name, matched as
// `claim.?check`, so only the checker may carry it.
func TestClaimCheckerIsItsOwnNamedSubagent(t *testing.T) {
	design := normalizeSpace(readFile(t, "gx-design/SKILL.md"))
	for _, anchor := range []string{
		"## Claim check and plan check", "Claude description `claim check pass <N>`", "`task_name: claim_check_<N>`",
		"[claim-check.md](claim-check.md)", "## Claim cards", "`gx tickets claims accept <project:epic> <ref>...`",
	} {
		if !strings.Contains(design, anchor) {
			t.Errorf("gx-design/SKILL.md lacks %q", anchor)
		}
	}
	checkAnchors(t, "gx-design/claim-check.md",
		"`gx tickets claims pending <project:epic>`", "`gx tickets claims record <project:epic> <results.yaml>`")
}

// The review takes both reports and checks the ticket list.
func TestDesignReviewReadsBothReports(t *testing.T) {
	text := normalizeSpace(readFile(t, "gx-design/SKILL.md"))
	i := strings.Index(text, "## Design-review rubric")
	if i < 0 {
		t.Fatal("gx-design/SKILL.md lacks the rubric section")
	}
	for _, anchor := range []string{
		"claim report and the plan check report", "Do not check a verified claim again", "missing from the claim list",
		"blocker", "test seam", "window",
	} {
		if !strings.Contains(text[i:], anchor) {
			t.Errorf("the review rubric lacks %q", anchor)
		}
	}
}

// create-tickets runs the stored plan and plans nothing.
func TestCreateTicketsRunsTheStoredPlan(t *testing.T) {
	checkAnchors(t, "gx-design/SKILL.md", "(../gx-to-tickets/publishing.md) inline on the stored plan")
	checkAnchors(t, "gx-to-tickets/publishing.md",
		"## Stored plan", "do no planning and no exploring", "Fix only what `draft` reports as missing",
		"before any writer starts")
	checkAnchors(t, "gx-to-tickets/writer.md", "**Verified facts**")
}
