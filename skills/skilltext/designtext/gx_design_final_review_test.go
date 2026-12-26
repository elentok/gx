package designtext

import (
	"strings"
	"testing"
)

// The card comes before any ticket body, so a changed choice is still cheap,
// and a resumed run neither repeats nor loses the Person's reply.
func TestGxDesignFinalReviewRules(t *testing.T) {
	checkAnchors(t, "gx-design/final-review.md",
		"## Choice list", "`choices.md`", "Only the main session writes it",
		`"normally asked"`, "(asking.md)",
		"`## Claims not verified`", "`## Split details`", "`## Final review`",
		"`## Self-decided design questions`", `"Decided by default"`, "`## Claim list`",
		"`Fix:`", `"(default)"`, "prototype ticket Resolutions",
		"after the mock compare and `gx tickets draft`", "before any ticket body",
		"up to 10 lines",
		"(1) it writes, deletes or backfills stored data",
		"(2) it adds a stop", "(3) the Person will see or press it",
		"(4) it was a close call", "(5) it rests on an unchecked fact",
		"`gx files url`", "there is no card",
		`"Yes" with no note`, `"No" with no note`,
		`"answered"`, `"done"`, "neither mark", "no second Final review")

	checkAnchors(t, "gx-design/final-review.md",
		"## After a note", "- [ ]",
		"### Auto-queue hold", "`gx agents list --json`",
		"`gx agents auto-queue <session-id> off`", "exited ones included", "`--design-step branch`",
		"no server running", "Never turn it back on", `A "Yes" with no note leaves the switch`,
		"### Focused re-review", "`gx agent model worker`", "writes no file",
		"[live database rule](review.md#live-database-rule)", "`## Claim list`", "once per note",
		"### Mock rework", "a new file beside the old one", "one approval card",
		"no ticket until",
		"## Closing summary", "what the note changed", "Slices wait", "web Queue")

	final := normalizeSpace(readFile(t, "gx-design/final-review.md"))
	requirePhrases(t, "final-review.md Choice list",
		sectionAfter(t, final, "## Choice list", "## When the Final review runs"),
		"Before the card, always", "add each choice the list does not hold yet",
		"create the file when it is missing", "A file that exists never skips this")
	requirePhrases(t, "final-review.md The card",
		sectionAfter(t, final, "## The card", "## The reply"),
		"In design sessions only", "exception to the one decision per card rule",
		"(../gx-grilling/SKILL.md)",
		`"Left out" block`, "up to 10 more lines", "extras first, then harmless rare cases",
		"count of the rest", "link to the spec")
	requirePhrases(t, "final-review.md When the Final review runs",
		sectionAfter(t, final, "## When the Final review runs", "## The card"),
		"left-out item", "there is no card")
	requirePhrases(t, "final-review.md After a note",
		sectionAfter(t, final, "## After a note", "### Auto-queue hold"),
		"names a left-out item", "as a user story")

	after := normalizeSpace(readFile(t, "gx-design/final-review.md"))
	after = sectionAfter(t, after, "## After a note", "### Auto-queue hold")
	for _, step := range []string{
		"1. Save the reply", "2. Turn auto-queue off", "3. Apply each change",
		"4. Run the [focused re-review]", "5. Show the [mock card]", `6. Write "done"`,
		"7. Create the tickets",
	} {
		_, rest, ok := strings.Cut(after, step)
		if !ok {
			t.Fatalf("final-review.md steps after a note lack %q in order", step)
		}
		after = rest
	}

	review := normalizeSpace(readFile(t, "gx-design/review.md"))
	requirePhrases(t, "review.md mock rule",
		sectionAfter(t, review, "**Mock rule.**", "## Step 6a"), "final-review.md#mock-rework")
	requirePhrases(t, "review.md third review",
		sectionAfter(t, review, "Never run a third review", "## Step 6c"),
		"final-review.md#focused-re-review")

	const link = "final-review.md)"
	slices := normalizeSpace(readFile(t, "gx-design/slices.md"))
	requirePhrases(t, "slices.md step 7",
		sectionAfter(t, slices, "## Step 7", "## Step 8"), link)
	checkAnchors(t, "gx-design/SKILL.md", link)
	checkAnchors(t, "gx-to-tickets/publishing.md", link)
	resume := normalizeSpace(readFile(t, "gx-to-tickets/retry-and-resume.md"))
	requirePhrases(t, "retry-and-resume Resume a draft",
		sectionAfter(t, resume, "## Resume a draft", "start writer N"), link)
}
