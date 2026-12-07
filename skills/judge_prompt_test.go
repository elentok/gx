package skills

import (
	"regexp"
	"strings"
	"testing"
)

// promptMention matches what a harness expands in a prompt: Codex loads a skill
// from `$name`, even in code or after a backslash, and Claude attaches a file
// for `@path`.
var promptMention = regexp.MustCompile(`\$[A-Za-z0-9_:-]|@\S`)

func TestJudgePromptHasNoMention(t *testing.T) {
	for _, sample := range []string{
		"$a", "$A", "$7", "$_", "$-", "$:", "`$name`", `\$name`, "foo$name",
		"@file.txt", "see @./dir/file", "(@/abs/path)", "[@x](skill://x)",
	} {
		if !promptMention.MatchString(sample) {
			t.Errorf("the mention check misses %q", sample)
		}
	}

	prompt := judgePrompt(t, 41000)
	if prompt == "" {
		t.Fatal("the Judge prompt is empty")
	}
	for line := range strings.SplitSeq(prompt, "\n") {
		if promptMention.MatchString(line) {
			t.Errorf("the Judge prompt holds a mention in %q", line)
		}
	}
}

// The parameter list is the guard against follow-up text in the prompt: this
// line stops compiling when the builder takes anything besides the part limit.
var _ func(int) (string, error) = JudgePrompt

func TestJudgePromptContents(t *testing.T) {
	prompt := judgePrompt(t, 41000)
	for _, file := range []string{"gx-ticket-writing.md", "gx-ticket-sizing.md"} {
		if text := readFile(t, file); !strings.Contains(prompt, strings.TrimSpace(text)) {
			t.Errorf("the Judge prompt lacks the text of %s", file)
		}
	}
	for _, want := range []string{
		"Call the read_assignment tool", "Read every part",
		"=== gx person note KEY ===", "=== end gx person note KEY ===",
		"You must follow it",
		"over 41000 tokens",
		"{{part-N}}",
		"tracer-bullet ticket",
	} {
		if !strings.Contains(normalizeSpace(prompt), want) {
			t.Errorf("the Judge prompt lacks %q", want)
		}
	}
}

func judgePrompt(t *testing.T, maxPartTokens int) string {
	t.Helper()
	prompt, err := JudgePrompt(maxPartTokens)
	if err != nil {
		t.Fatalf("JudgePrompt: %v", err)
	}
	return prompt
}
