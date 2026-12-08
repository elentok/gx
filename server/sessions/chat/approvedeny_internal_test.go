package chat

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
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

func TestPermissionCard_BodyShowsTheDialogTextAsACodeBlock(t *testing.T) {
	t.Parallel()
	cards := PermissionCard([]string{
		"────────────────────", "Bash command", "  cat <<EOF", "  ```", "  EOF",
		"Do you want to proceed?", "❯ 1. Yes", "  2. No", "Esc to cancel",
	}, 0, "")
	if len(cards) != 1 {
		t.Fatal("the screen did not parse")
	}
	want := "Bash command\n\n````\ncat <<EOF\n```\nEOF\n````"
	if got := cards[0].Questions[0].Body; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
}

func TestPermissionCard_PlanIDBesideThePanelIgnoresWhatIsOutsideTheDialog(t *testing.T) {
	t.Parallel()
	// screen draws the diff panel beside above plus the plan dialog.
	screen := func(above, panel string) []string {
		rows := []string{
			above, "────────────────────", " Ready to code?", " Here is Claude's plan:", " - a step", "────────────────────",
			" Claude has written up a plan and is ready to execute. Would you like to proceed?",
			" ❯ 1. Yes", "   2. No", "", " ctrl+g to edit in Vim · ~/.claude/plans/p.md",
		}
		for i, r := range rows {
			beside := panel
			if i == 0 {
				beside = "  ✕"
			}
			rows[i] = r + strings.Repeat(" ", 100-ansi.StringWidth(r)) + "│" + beside
		}
		return rows
	}
	id := func(t *testing.T, rows []string) string {
		cards := PermissionCard(rows, 0, "")
		if len(cards) != 1 {
			t.Fatal("the screen did not parse")
		}
		return cards[0].ID
	}
	cases := map[string][]string{
		"panel text": screen("earlier output", " b.txt +2"),
		"rows above": screen("later output", " a.txt +1"),
		"both":       screen("later output", " b.txt +2"),
	}
	for name, rows := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got, want := id(t, rows), id(t, screen("earlier output", " a.txt +1")); got != want {
				t.Errorf("card id = %q, want %q", got, want)
			}
		})
	}
}
