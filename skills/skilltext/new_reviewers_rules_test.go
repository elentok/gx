package skilltext

import (
	"regexp"
	"strings"
	"testing"
)

func TestNewReviewersRules(t *testing.T) {
	for _, name := range []string{
		"gx-code-reviewer",
		"gx-silent-failure-hunter",
		"gx-type-design-analyzer",
		"gx-comment-analyzer",
		"gx-pr-test-analyzer",
		"gx-security-review",
	} {
		t.Run(name, func(t *testing.T) {
			path := name + "/SKILL.md"
			checkAnchors(t, path,
				"## 1. Skip when",
				"nothing to review",
				"(../gx-code-review/SKILL.md)",
			)
			text := normalizeSpace(readFile(t, path))
			for _, cmd := range []string{"git diff", "git log -p", "git status"} {
				if strings.Contains(text, cmd) {
					t.Errorf("%s names the command %q", path, cmd)
				}
			}
		})
	}
}

func TestNewReviewersCodeReviewRules(t *testing.T) {
	path := "gx-code-review/SKILL.md"
	checkAnchors(t, path,
		`["gx-thermo-nuclear-code-quality-review", "gx-test-review", "gx-code-reviewer", "gx-silent-failure-hunter", "gx-type-design-analyzer", "gx-comment-analyzer", "gx-pr-test-analyzer", "gx-security-review"]`,
		"(../gx-local-tracker.md#skill-conventions)",
		"count toward the waves",
		"follows the same wave rule",
		"Every configured reviewer still runs",
		"the single launch message stays",
		"Never defer a confirmed security finding",
		"the spec's design-constraint lines",
		"under a `Spec-mandated` heading, with no severity",
		"under that heading, with no verdict",
	)
	text := normalizeSpace(readFile(t, path))
	if n := strings.Count(text, "Never defer a confirmed security finding"); n != 1 {
		t.Errorf("%s holds the security rule %d times, want 1", path, n)
	}
	if regexp.MustCompile(`\b(3|6|three|six) subagents`).MatchString(text) {
		t.Errorf("%s restates the parallel cap", path)
	}
}

// The Spec brief names the spec lines to read and forbids printing the whole spec.
func TestCodeReviewSpecBriefGivesSpecLines(t *testing.T) {
	text := normalizeSpace(readFile(t, "gx-code-review/SKILL.md"))
	_, rest, ok := strings.Cut(text, "**Spec subagents**")
	if !ok {
		t.Fatal("gx-code-review has no Spec subagents bullet list")
	}
	brief, _, ok := strings.Cut(rest, "A Spec subagent's range")
	if !ok {
		t.Fatal("gx-code-review has no end marker for the Spec subagents bullet list")
	}
	for _, want := range []string{
		`"about lines A-B"`,
		"the Read tool, using `offset` and `limit`",
		"Never `cat` the spec",
	} {
		if !strings.Contains(brief, want) {
			t.Errorf("Spec brief lacks %q", want)
		}
	}
}

func TestCodeReviewBundleReadsUseTheReadTool(t *testing.T) {
	text := normalizeSpace(readFile(t, "gx-code-review/SKILL.md"))
	_, rest, ok := strings.Cut(text, "### Shared review file")
	if !ok {
		t.Fatal("gx-code-review has no Shared review file section")
	}
	shared, rest, ok := strings.Cut(rest, "**Quality subagents**")
	if !ok {
		t.Fatal("gx-code-review has no Quality subagents bullet list")
	}
	quality, spec, ok := strings.Cut(rest, "**Spec subagents**")
	if !ok {
		t.Fatal("gx-code-review has no Spec subagents bullet list")
	}
	const pointer = `read bundle files as "Reading the bundle" in rules.md says`
	for name, section := range map[string]string{"Shared review file": shared, "Quality brief": quality, "Spec brief": spec} {
		if !strings.Contains(section, pointer) {
			t.Errorf("%s lacks %q", name, pointer)
		}
	}
}

// The severity scale lives once, in the Quality brief; each reviewer reports on it.
func TestNewReviewersSeverityScale(t *testing.T) {
	const scale = "severity is one of `critical`, `high` or `medium`"
	brief := normalizeSpace(readFile(t, "gx-code-review/SKILL.md"))
	if n := strings.Count(brief, scale); n != 1 {
		t.Errorf("gx-code-review holds the severity scale %d times, want 1", n)
	}
	for _, name := range []string{
		"gx-code-reviewer",
		"gx-silent-failure-hunter",
		"gx-type-design-analyzer",
		"gx-comment-analyzer",
		"gx-pr-test-analyzer",
		"gx-security-review",
	} {
		t.Run(name, func(t *testing.T) {
			text := normalizeSpace(readFile(t, name+"/SKILL.md"))
			// Each skill uses only the part of the scale its own filtering reaches.
			if !strings.Contains(text, "`high`") {
				t.Errorf("%s does not name `high`", name)
			}
			for _, word := range []string{"`important`", "`low`", "90 important"} {
				if strings.Contains(text, word) {
					t.Errorf("%s names %s", name, word)
				}
			}
		})
	}
}

// The upstream command runs shell lines; the skill reads the review files instead.
func TestSecurityReviewReadsReviewFiles(t *testing.T) {
	path := "gx-security-review/SKILL.md"
	text := readFile(t, path)
	for line := range strings.SplitSeq(text, "\n") {
		if strings.HasPrefix(line, "!") {
			t.Errorf("%s has a line starting with !: %q", path, line)
		}
	}
	if !strings.Contains(normalizeSpace(text), "shared review files") {
		t.Errorf("%s does not mention the shared review files", path)
	}
}

// The verify-ticket rule lives once, in the Quality brief of gx-code-review.
func TestPRTestAnalyzerHoldsNoVerifyTicketRule(t *testing.T) {
	path := "gx-pr-test-analyzer/SKILL.md"
	if strings.Contains(normalizeSpace(readFile(t, path)), "open verify ticket") {
		t.Errorf("%s restates the open-verify-ticket rule", path)
	}
}
