package skilltext

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/elentok/gx/tickets/ticketspec"
)

func TestToTicketsPrefactorChecks(t *testing.T) {
	text := normalizeSpace(readFile(t, "gx-to-tickets/prefactor-tickets.md"))
	for _, anchor := range []string{"#### Prefactor tickets", "`sizeguard`", "gopls", "the export decision"} {
		if !strings.Contains(text, normalizeSpace(anchor)) {
			t.Errorf("gx-to-tickets/prefactor-tickets.md is missing %q", anchor)
		}
	}
}

func TestCodeReviewFixTicketRules(t *testing.T) {
	checkAnchors(t, "gx-to-tickets/fix-tickets.md", "## Code-review fix tickets",
		"--blocked-by <earlier-id>", "never batch numbers", "## What to build", "## Test seams",
		"## Where to look", "## Acceptance criteria")
	checkSplitLimit(t, "gx-to-tickets/fix-tickets.md", `more than (\d+)K tokens`, ticketspec.SplitLimitTokens)
	if strings.Contains(normalizeSpace(readFile(t, "gx-to-tickets/SKILL.md")), "never batch numbers") {
		t.Error("gx-to-tickets/SKILL.md still holds the fix-ticket rules; they belong in fix-tickets.md")
	}
	checkAnchors(t, "gx-code-review/SKILL.md", "(../gx-to-tickets/fix-tickets.md)")
}

// Each rare-guidance file is linked once from SKILL.md and the link resolves.
func TestToTicketsLinkedFiles(t *testing.T) {
	skill := normalizeSpace(readFile(t, "gx-to-tickets/SKILL.md"))
	for _, name := range []string{"prefactor-tickets.md", "wide-refactors.md", "quiz-format.md", "verify-planning.md", "fix-tickets.md"} {
		if got := strings.Count(skill, "]("+name+")"); got != 1 {
			t.Errorf("gx-to-tickets/SKILL.md links %q %d times, want 1", name, got)
		}
		readFile(t, "gx-to-tickets/"+name) // fails the test if missing
	}
	wide := normalizeSpace(readFile(t, "gx-to-tickets/wide-refactors.md"))
	if !strings.Contains(wide, "## Wide refactors: expand–contract") {
		t.Error("wide-refactors.md is missing its heading")
	}
}

// The ticket writing rules and the sizing guide are shared with the Judge's
// prompt, so the skill links them and leaves their rules to them.
func TestToTicketsSharedFiles(t *testing.T) {
	checkAnchors(t, "gx-to-tickets/SKILL.md",
		"](../gx-ticket-writing.md)", "](../gx-ticket-sizing.md)")
	checkAnchors(t, "gx-ticket-writing.md",
		"## What to build", "## Test seams", "## Where to look", "## Acceptance criteria",
		"`file:func`", "`gx brief -C webui vitest <paths>`", "`gx brief -C webui tsc`",
		"`new`, `add`, `adds`, `added` or `adding`", "five words before", "`(new)`",
		"directly after it", "## No person-only work")
}

func TestToTicketsQuizSkip(t *testing.T) {
	text := normalizeSpace(readFile(t, "gx-to-tickets/SKILL.md"))
	for _, anchor := range []string{"### 5. Quiz the user (only when a trigger fires)", "`quiz skipped: no trigger fired`"} {
		if got := strings.Count(text, normalizeSpace(anchor)); got != 1 {
			t.Errorf("gx-to-tickets/SKILL.md has %d copies of %q, want 1", got, anchor)
		}
	}
	// The trigger list is stated once: one "over 45K tokens" trigger.
	if got := strings.Count(text, "over 45K tokens"); got != 1 {
		t.Errorf("trigger list appears %d times, want 1", got)
	}
}

func TestGxDesignStep7PassesNoQuizRule(t *testing.T) {
	text := readFile(t, "gx-design/SKILL.md")
	i := strings.Index(text, "\n7. **No `<epic>-impl` epic")
	j := strings.Index(text, "\n8. **No `<epic>-impl` branch**")
	if i < 0 || j < i {
		t.Fatal("gx-design/SKILL.md step 7 not found")
	}
	step := strings.ToLower(text[i:j])
	for _, bad := range []string{"quiz", "trigger"} {
		if strings.Contains(step, bad) {
			t.Errorf("gx-design step 7 mentions %q", bad)
		}
	}
}

func TestToTicketsDraftWriters(t *testing.T) {
	text := normalizeSpace(readFile(t, "gx-to-tickets/SKILL.md"))
	i := strings.Index(text, "### 4.")
	j := strings.Index(text, "### 5.")
	if i < 0 || j < i {
		t.Fatal("gx-to-tickets/SKILL.md steps 4, 5 not found in order")
	}
	if !strings.Contains(text[i:j], "gx tickets draft") {
		t.Error("step 4 does not point at `gx tickets draft`")
	}
	for _, anchor := range []string{"4 or more", "min(3, ticket count)", "gx agent model worker"} {
		if got := strings.Count(text, normalizeSpace(anchor)); got != 1 {
			t.Errorf("gx-to-tickets/SKILL.md has %d copies of %q, want 1", got, anchor)
		}
	}
	writer := normalizeSpace(readFile(t, "gx-to-tickets/writer.md"))
	if got := strings.Count(writer, "never edits slugs or `blocked_by`"); got != 1 {
		t.Errorf("gx-to-tickets/writer.md has %d copies of the slugs rule, want 1", got)
	}
	const rule = "no separate explore or draft subagent"
	step2 := text[strings.Index(text, "### 2."):strings.Index(text, "### 3.")]
	if !strings.Contains(step2, rule) {
		t.Error("step 2 lacks the no separate explore or draft subagent rule")
	}
	design := normalizeSpace(readFile(t, "gx-design/SKILL.md"))
	s7 := design[strings.Index(design, "7. **No `<epic>-impl` epic"):strings.Index(design, "8. **No `<epic>-impl` branch**")]
	if !strings.Contains(s7, rule) || !strings.Contains(s7, "follow [gx-to-tickets]") || !strings.Contains(s7, "inline") {
		t.Error("gx-design step 7 must run gx-to-tickets inline and carry the no-subagent rule")
	}
	if strings.Contains(s7, "gx tickets draft") {
		t.Error("gx-design step 7 names the draft command directly")
	}
}

func TestToTicketsPnpmAllowBuilds(t *testing.T) {
	checkAnchors(t, "gx-to-tickets/SKILL.md", "`allowBuilds`", "`pnpm-workspace.yaml`")
}

// Spec "Skill size": the skill stays below 560 lines (528 before main added
// the code-review fix-ticket rules).
func TestToTicketsSkillSize(t *testing.T) {
	const limit = 560
	if got := strings.Count(readFile(t, "gx-to-tickets/SKILL.md"), "\n"); got >= limit {
		t.Errorf("gx-to-tickets/SKILL.md has %d lines, want < %d", got, limit)
	}
}

// The dry-run instruction sits in step 5 (trigger 3 needs it) and the writer
// lines use the wording the trace script's writers_wait bucket matches.
func TestToTicketsDryRunAndWriterLines(t *testing.T) {
	text := normalizeSpace(readFile(t, "gx-to-tickets/SKILL.md"))
	i := strings.Index(text, "### 5.")
	j := strings.Index(text, "### 6.")
	if i < 0 || j < i {
		t.Fatal("gx-to-tickets/SKILL.md steps 5, 6 not found in order")
	}
	if got := strings.Count(text[i:j], "--dry-run` first: trigger 3 needs its output"); got != 1 {
		t.Errorf("step 5 has %d dry-run instructions, want 1", got)
	}
	for _, anchor := range []string{"description that starts with `writer N`", "`writer N finished`"} {
		if got := strings.Count(text, anchor); got != 1 {
			t.Errorf("gx-to-tickets/SKILL.md has %d copies of %q, want 1", got, anchor)
		}
	}
}

func TestToTicketsSeamReach(t *testing.T) {
	text := normalizeSpace(readFile(t, "gx-to-tickets/writer.md"))
	i := strings.Index(text, "**Seam reach**")
	j := strings.Index(text, "**Literal commands**")
	if i < 0 || j < i {
		t.Fatal("gx-to-tickets/writer.md has no **Seam reach** rule before **Literal commands**")
	}
	for _, anchor := range []string{"`package x_test`", "internal or external", "existing helper", "`expected_context_window`"} {
		if !strings.Contains(text[i:j], anchor) {
			t.Errorf("the seam reach rule lacks %q", anchor)
		}
	}
}

// Each split limit lives in two places: the skill text and the Go constant.
// These tests keep them equal.
func TestToTicketsSplitLimit(t *testing.T) {
	checkSplitLimit(t, "gx-to-tickets/SKILL.md", `more than (\d+)K tokens`, ticketspec.SplitLimitTokens)
}

func TestVerifyEpicSplitLimit(t *testing.T) {
	checkSplitLimit(t, "gx-verify-epic/SKILL.md", `at most (\d+)K tokens`, ticketspec.VerifySplitLimitTokens)
}

func checkSplitLimit(t *testing.T, path, pattern string, want int) {
	t.Helper()
	m := regexp.MustCompile(pattern).FindStringSubmatch(normalizeSpace(readFile(t, path)))
	if m == nil {
		t.Fatalf("%s has no split limit matching %q", path, pattern)
	}
	k, err := strconv.Atoi(m[1])
	if err != nil {
		t.Fatal(err)
	}
	if got := k * 1000; got != want {
		t.Errorf("%s says %dK, the ticketspec limit is %d", path, k, want)
	}
}
