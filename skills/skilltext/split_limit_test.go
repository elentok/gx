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
	toTickets := normalizeSpace(readFile(t, "gx-to-tickets/SKILL.md"))
	for _, anchor := range []string{"### 4d. Code-review fix tickets", "--blocked-by <earlier-id>", "never batch numbers"} {
		if !strings.Contains(toTickets, normalizeSpace(anchor)) {
			t.Errorf("gx-to-tickets/SKILL.md is missing %q", anchor)
		}
	}
	review := normalizeSpace(readFile(t, "gx-code-review/SKILL.md"))
	if !strings.Contains(review, "(../gx-to-tickets/SKILL.md)") {
		t.Error("gx-code-review/SKILL.md must link the fix-ticket rules in gx-to-tickets")
	}
}

// Each rare-guidance file is linked once from SKILL.md and the link resolves.
func TestToTicketsLinkedFiles(t *testing.T) {
	for name, from := range map[string]string{
		"prefactor-tickets.md": "SKILL.md", "wide-refactors.md": "SKILL.md",
		"quiz-format.md": "publishing.md", "verify-planning.md": "publishing.md",
	} {
		skill := normalizeSpace(readFile(t, "gx-to-tickets/"+from))
		if got := strings.Count(skill, "]("+name+")"); got != 1 {
			t.Errorf("gx-to-tickets/%s links %q %d times, want 1", from, name, got)
		}
		readFile(t, "gx-to-tickets/"+name) // fails the test if missing
	}
	wide := normalizeSpace(readFile(t, "gx-to-tickets/wide-refactors.md"))
	if !strings.Contains(wide, "## Wide refactors: expand–contract") {
		t.Error("wide-refactors.md is missing its heading")
	}
}

func TestToTicketsQuizSkip(t *testing.T) {
	text := normalizeSpace(readFile(t, "gx-to-tickets/publishing.md"))
	for _, anchor := range []string{"## 2. Quiz the user (only when a trigger fires)", "`quiz skipped: no trigger fired`"} {
		if got := strings.Count(text, normalizeSpace(anchor)); got != 1 {
			t.Errorf("gx-to-tickets/publishing.md has %d copies of %q, want 1", got, anchor)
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
	publishing := normalizeSpace(readFile(t, "gx-to-tickets/publishing.md"))
	for file, anchors := range map[string][]string{
		"SKILL.md": {
			"### 4c. Plan file", "**Under 4 agent-written tickets**", "**4 or more**: name a `writer`",
			"at most 3 tickets",
		},
		"publishing.md": {
			"gx tickets draft <project:epic> --plan <plan.yaml>", "gx agent model worker",
			"`subagent_type: gx-writer`", "`task_name: writer_N`", "[writer.md](writer.md), with the instruction",
		},
	} {
		body := normalizeSpace(readFile(t, "gx-to-tickets/"+file))
		for _, anchor := range anchors {
			if got := strings.Count(body, normalizeSpace(anchor)); got != 1 {
				t.Errorf("gx-to-tickets/%s has %d copies of %q, want 1", file, got, anchor)
			}
		}
	}
	if strings.Contains(publishing, "name a `writer`") {
		t.Error("publishing.md restates the writer group rules of SKILL.md")
	}
	checkAnchors(t, "gx-to-tickets/writer.md", "Slugs, `blocked_by`, windows and generated lines belong to the main session")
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
	text := normalizeSpace(readFile(t, "gx-to-tickets/publishing.md"))
	i := strings.Index(text, "## 2. Quiz")
	j := strings.Index(text, "## 3. Publish")
	if i < 0 || j < i {
		t.Fatal("gx-to-tickets/publishing.md steps 2, 3 not found in order")
	}
	if got := strings.Count(text[i:j], "--dry-run` first: trigger 3 needs its output"); got != 1 {
		t.Errorf("step 2 has %d dry-run instructions, want 1", got)
	}
	for _, anchor := range []string{"description that starts with `writer N`", "`writer N finished`"} {
		if got := strings.Count(text, anchor); got != 1 {
			t.Errorf("gx-to-tickets/publishing.md has %d copies of %q, want 1", got, anchor)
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

// The split limit lives in two places: the skill text and the Go constant.
// This test keeps them equal.
func TestToTicketsSplitLimit(t *testing.T) {
	text := normalizeSpace(readFile(t, "gx-to-tickets/SKILL.md"))
	m := regexp.MustCompile(`more than (\d+)K tokens`).FindStringSubmatch(text)
	if m == nil {
		t.Fatal("gx-to-tickets/SKILL.md has no \"more than <N>K tokens\" split limit")
	}
	k, err := strconv.Atoi(m[1])
	if err != nil {
		t.Fatal(err)
	}
	if got := k * 1000; got != ticketspec.SplitLimitTokens {
		t.Errorf("skill says %dK, ticketspec.SplitLimitTokens is %d", k, ticketspec.SplitLimitTokens)
	}
}
