package chat

import (
	"slices"
	"strings"
	"testing"
)

// The rows are literals: testutil/agentfake imports this package.
func TestApproveDenyCard_OnlyAnApprovableDialogGetsACard(t *testing.T) {
	t.Parallel()
	dialog := func(rows ...string) []string {
		return slices.Concat([]string{"────────────────────", "Bash command", "  rg foo", "Do you want to proceed?"}, rows, []string{"Esc to cancel"})
	}
	plan := []string{
		"────────────────────", " Ready to code?", " Here is Claude's plan:", " - a step", "────────────────────",
		" Claude has written up a plan and is ready to execute. Would you like to proceed?",
		" ❯ 1. Yes", "   2. No", "", " ctrl+g to edit in Vim · ~/.claude/plans/p.md",
	}
	cases := map[string]struct {
		rows []string
		want bool
	}{
		"approvable":    {dialog("❯ 1. Yes", "  2. No"), true},
		"cursor on 2":   {dialog("  1. Yes", "❯ 2. No"), false},
		"not plain Yes": {dialog("❯ 1. Yes, for this session", "  2. No"), false},
		"plan":          {plan, false},
	}
	for name, tc := range cases {
		cards := PermissionCard(tc.rows, 0, "")
		if len(cards) == 0 {
			t.Errorf("%s: the screen did not parse", name)
			continue
		}
		if got := len(approveDenyCard(tc.rows, cards)) == 1; got != tc.want {
			t.Errorf("%s: card = %v, want %v", name, got, tc.want)
		}
	}
}

func TestPermissionRequestID_DropsTheTurnAndHash(t *testing.T) {
	t.Parallel()
	card := PermissionCard([]string{"Bash command", "  rg foo", "Do you want to proceed?", "❯ 1. Yes", "  2. No"}, 3, "")[0]
	if got := PermissionRequestID(card.ID); got == "" || !strings.HasPrefix(card.ID, got+"-3-") {
		t.Errorf("request id = %q of card %q", got, card.ID)
	}
}
