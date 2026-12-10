// Package launchtest checks the arguments passed to queued agents.
package launchtest

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// AssertLeanSettings checks the queued Claude settings and returns the TUI mode.
func AssertLeanSettings(t *testing.T, args []string) string {
	t.Helper()
	settings := singleLaunchArg(t, args, "--settings")
	var got struct {
		SkillListingMaxDescChars   int
		SkillListingBudgetFraction float64
		SkillOverrides             json.RawMessage
		TUI                        string
		Hooks                      struct {
			PreToolUse []struct {
				Matcher string
				Hooks   []struct{ Type, Command string }
			}
		}
	}
	if err := json.Unmarshal([]byte(settings), &got); err != nil {
		t.Fatalf("decode --settings: %v", err)
	}
	if got.SkillListingMaxDescChars != 1 || got.SkillListingBudgetFraction != 0.0001 {
		t.Errorf("skillListingMaxDescChars = %d, skillListingBudgetFraction = %g, want 1 and 0.0001", got.SkillListingMaxDescChars, got.SkillListingBudgetFraction)
	}
	if got.SkillOverrides != nil {
		t.Errorf("--settings includes skillOverrides: %s", got.SkillOverrides)
	}
	for _, rule := range got.Hooks.PreToolUse {
		for _, hook := range rule.Hooks {
			if rule.Matcher == "Bash" && hook.Type == "command" && hook.Command == "gx agent guard-bash" {
				return got.TUI
			}
		}
	}
	t.Errorf("--settings missing the Bash guard hook: %s", settings)
	return got.TUI
}

// AssertQueuedDenials checks the required denials and returns the denied tools.
func AssertQueuedDenials(t *testing.T, args []string) []string {
	t.Helper()
	denied := strings.Split(singleLaunchArg(t, args, "--disallowedTools"), ",")
	for _, tool := range []string{"ReportFindings", "ListAgents", "Agent(Plan)", "Agent(claude-code-guide)", "Agent(statusline-setup)"} {
		if !slices.Contains(denied, tool) {
			t.Errorf("disallowed tools %v missing %s", denied, tool)
		}
	}
	return denied
}

func singleLaunchArg(t *testing.T, args []string, flag string) string {
	t.Helper()
	i := slices.Index(args, flag)
	if i < 0 || i+1 == len(args) || slices.Contains(args[i+1:], flag) {
		t.Fatalf("args = %q, want one %s with a value", args, flag)
	}
	return args[i+1]
}

// AssertPermittedAgents checks that the denials leave Explore and web-fetch available.
func AssertPermittedAgents(t *testing.T, denied []string) {
	t.Helper()
	for _, tool := range denied {
		if tool == "Agent" || tool == "Agent(*)" || strings.HasPrefix(tool, "Agent(Explore") || strings.HasPrefix(tool, "Agent(web-fetch") {
			t.Errorf("disallowed tools include %s, want Explore and web-fetch permitted", tool)
		}
	}
}
