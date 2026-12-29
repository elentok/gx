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
	publishing := normalizeSpace(readFile(t, "gx-to-tickets/publishing.md"))
	for name, from := range map[string]string{
		"prefactor-tickets.md": skill, "wide-refactors.md": skill, "fix-tickets.md": skill, "publishing.md": skill, "splitting.md": skill,
		"quiz-format.md": publishing, "verify-planning.md": publishing, "retry-and-resume.md": publishing,
	} {
		if got := strings.Count(from, "]("+name+")"); got != 1 {
			t.Errorf("%q is linked %d times, want 1", name, got)
		}
		readFile(t, "gx-to-tickets/"+name) // fails the test if missing
	}
	wide := normalizeSpace(readFile(t, "gx-to-tickets/wide-refactors.md"))
	if !strings.Contains(wide, "## Wide refactors: expand–contract") {
		t.Error("wide-refactors.md is missing its heading")
	}
}

func TestFanOutSizingAndBulkEditRules(t *testing.T) {
	checkAnchors(t, "gx-ticket-sizing.md", "`rg -c`", "gopls references", "about 1K", "about 2K",
		"expand-contract", "(gx-to-tickets/wide-refactors.md)")
	checkAnchors(t, "gx-implement/SKILL.md", "`gopls rename -w`", "`rg -n -A3`", "`replace_all`",
		"`sed -i`, `perl -pi`", "(../gx-gopls/SKILL.md)")
	checkAnchors(t, "gx-gopls/SKILL.md", "across many files is one `gopls rename -w` call", "`go build ./...`")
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

func TestTicketSizingCountsItems(t *testing.T) {
	checkAnchors(t, "gx-ticket-sizing.md",
		"count the items with a command", "Price one entry", "multiply by the count",
		"into chained tickets", "the last batch turns on the check over all items")
}

func TestTicketSizingCountsConfigKeyFanOut(t *testing.T) {
	checkAnchors(t, "gx-ticket-sizing.md",
		"a new config key", "a similar existing key is wired", "count every file that search finds")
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
	step := strings.ToLower(designStep(t, "slices.md", "7"))
	for _, bad := range []string{"quiz", "trigger"} {
		if strings.Contains(step, bad) {
			t.Errorf("gx-design step 7 mentions %q", bad)
		}
	}
}

func TestToTicketsDraftWriters(t *testing.T) {
	text := normalizeSpace(readFile(t, "gx-to-tickets/SKILL.md"))
	publishing := normalizeSpace(readFile(t, "gx-to-tickets/publishing.md"))
	for _, c := range []struct{ name, text, anchor string }{
		{"SKILL.md", text, "4 or more"},
		{"publishing.md", publishing, "gx tickets draft <project:epic> --plan"},
	} {
		if got := strings.Count(c.text, c.anchor); got != 1 {
			t.Errorf("gx-to-tickets/%s has %d copies of %q, want 1", c.name, got, c.anchor)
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
	s7 := designStep(t, "slices.md", "7")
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

// The dry-run instruction sits in the quiz step (trigger 3 needs it) and the
// writer lines use the wording the trace script's writers_wait bucket matches.
func TestToTicketsDryRunAndWriterLines(t *testing.T) {
	text := normalizeSpace(readFile(t, "gx-to-tickets/publishing.md"))
	i := strings.Index(text, "## 2.")
	j := strings.Index(text, "## 3.")
	if i < 0 || j < i {
		t.Fatal("gx-to-tickets/publishing.md steps 2, 3 not found in order")
	}
	if got := strings.Count(text[i:j], "--dry-run` first: trigger 3 needs its output"); got != 1 {
		t.Errorf("step 2 has %d dry-run instructions, want 1", got)
	}
	for _, anchor := range []string{"`writers started: writer 1: <tickets>, ...`", "`writer N finished`"} {
		if got := strings.Count(text, anchor); got != 1 {
			t.Errorf("gx-to-tickets/publishing.md has %d copies of %q, want 1", got, anchor)
		}
	}
}

func TestToTicketsSeamReach(t *testing.T) {
	text := normalizeSpace(readFile(t, "gx-to-tickets/writer-checks.md"))
	i := strings.Index(text, "**Seam reach**")
	j := strings.Index(text, "**Literal commands**")
	if i < 0 || j < i {
		t.Fatal("gx-to-tickets/writer-checks.md has no **Seam reach** rule before **Literal commands**")
	}
	for _, anchor := range []string{"`package x_test`", "internal or external", "existing helper", "`expected_context_window`"} {
		if !strings.Contains(text[i:j], anchor) {
			t.Errorf("the seam reach rule lacks %q", anchor)
		}
	}
}

func TestToTicketsFixtureTicketRowSteps(t *testing.T) {
	text := normalizeSpace(readFile(t, "gx-to-tickets/writer-checks.md"))
	const anchor = "**Fixture rows exercised**"
	if n := strings.Count(text, anchor); n != 1 {
		t.Fatalf("gx-to-tickets/writer-checks.md has %d %s rules, want 1", n, anchor)
	}
	rule := text[strings.Index(text, anchor):]
	for _, want := range []string{"seeded row", "`updated_at`"} {
		if !strings.Contains(rule, want) {
			t.Errorf("the fixture rows rule lacks %q", want)
		}
	}
}

// Each split limit lives in two places: the skill text and the Go constant.
// This test keeps them equal.
func TestSplitLimits(t *testing.T) {
	t.Run("to-tickets", func(t *testing.T) {
		checkSplitLimit(t, "gx-to-tickets/SKILL.md", `more than (\d+)K tokens`, ticketspec.SplitLimitTokens)
	})
	t.Run("fork child", func(t *testing.T) {
		checkSplitLimit(t, "gx-implement/forking.md", `over (\d+)K, open two or more`, ticketspec.SplitLimitTokens)
		checkSplitLimit(t, "gx-tracker-forking.md", `estimate over (\d+)K`, ticketspec.SplitLimitTokens)
	})
	t.Run("verify-epic", func(t *testing.T) {
		checkSplitLimit(t, verifyEpicPartBody, `at most (\d+)K tokens`, ticketspec.VerifySplitLimitTokens)
	})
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

func TestDesignViewChecklist(t *testing.T) {
	for _, path := range []string{"gx-design/spec.md", "gx-design/review-rubric.md"} {
		checkAnchors(t, path, "Escape", "focus", "isAnswered", "disabled")
	}
}

func TestDesignControlChecklist(t *testing.T) {
	for _, path := range []string{"gx-design/spec.md", "gx-design/review-rubric.md"} {
		checkAnchors(t, path, "replaces a control", "old control", "focus returns", "clash", "unknown")
	}
}
