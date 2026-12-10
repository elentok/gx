package skills

import (
	"regexp"
	"strings"
	"testing"
)

func TestTrackerKeepsTheListAgentsClauseAfterTheBlock(t *testing.T) {
	raw := readFile(t, "gx-local-tracker.md")
	block := regexp.MustCompile(`(?s)<!-- gx-system-prompt:begin -->\n(.*?)\n<!-- gx-system-prompt:end -->`).FindStringSubmatch(raw)
	if block == nil {
		t.Fatal("gx-local-tracker.md has no gx-system-prompt block")
	}
	if strings.Contains(block[1], "ListAgents") {
		t.Error("tracker's gx-system-prompt block contains ListAgents")
	}
	_, afterBlock, _ := strings.Cut(raw, block[0])
	const clause = "Do not call `ListAgents` in a loop."
	if !strings.HasPrefix(afterBlock, "\n"+clause+"\n") {
		t.Errorf("line after gx-system-prompt end marker must be %q", clause)
	}
}
