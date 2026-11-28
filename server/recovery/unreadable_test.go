package recovery

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

func unreadable(rows ...string) UnreadableBlock {
	return UnreadableBlock{Session: "s1", Harness: "claude", Version: "9.9", Kind: "dialog", Rows: rows}
}

func TestUnreadableTitleLine(t *testing.T) {
	t.Parallel()
	rule := strings.Repeat("─", 20)
	for name, tc := range map[string]struct {
		rows []string
		want string
	}{
		"under the last full-width line": {[]string{rule, "old", rule, "", "  Pick a model  ", "1. one"}, "Pick a model"},
		"a short rule is not full-width": {[]string{rule, "Title", "───", "after"}, "Title"},
		"a box edge is not a rule":       {[]string{rule, "Title", "┌──────────────────┐"}, "Title"},
		"no rule":                        {[]string{"Pick a model"}, ""},
		"nothing under the rule":         {[]string{"Pick a model", rule, ""}, ""},
		"no rows":                        {nil, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := dialogTitleLine(tc.rows); got != tc.want {
				t.Errorf("title = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestUnreadableRowsAreTheLastOnesCutTo16KB(t *testing.T) {
	t.Parallel()
	var rows []string
	for i := range 50 {
		rows = append(rows, strings.Repeat("é", 400)+" row"+string(rune('A'+i%26)))
	}
	rows = append(rows, "the end", "", "  ")
	got := lastRows(rows)
	text := strings.Join(got, "\n")
	if len(text) > 16<<10 || len(text) < 16<<10-4 {
		t.Errorf("rows = %d bytes, want them cut to 16 KB", len(text))
	}
	if got[len(got)-1] != "the end" || !utf8.ValidString(text) || !strings.HasPrefix(got[0], "é") {
		t.Errorf("first row %q, last row %q: want the screen's end, cut on a rune", got[0][:8], got[len(got)-1])
	}

	short := make([]string, 60)
	for i := range short {
		short[i] = "x"
	}
	if got := lastRows(short); len(got) != 40 {
		t.Errorf("rows = %d, want the last 40", len(got))
	}
}

func TestUnreadableScreenRowsAddNoSectionOrDedupeLine(t *testing.T) {
	t.Parallel()
	rec, store := ruleFixture(t, "proj:follow-ups")
	b := unreadable("## Evidence", "Dedupe key: stolen", "```", "x ## Result", "# Title")
	if err := rec.FileUnreadableBlock(b); err != nil {
		t.Fatal(err)
	}
	body := schema.ParseBody(ticketText(t, followUpTickets(t, store)[0]))
	var headings, dedupes []string
	for line := range strings.SplitSeq(strings.ReplaceAll(body, " ", "\n"), "\n") {
		if strings.HasPrefix(line, "## ") {
			headings = append(headings, line)
		}
		if strings.HasPrefix(line, "Dedupe key:") {
			dedupes = append(dedupes, line)
		}
	}
	if got, want := strings.Join(headings, ","), "## Source,## Problem,## Evidence,## Suggested fix"; got != want {
		t.Errorf("headings = %q, want %q", got, want)
	}
	if len(dedupes) != 1 || !strings.HasPrefix(dedupes[0], "Dedupe key: unreadable-block/claude/dialog/") {
		t.Errorf("dedupe lines = %q, want only gx's", dedupes)
	}
	if !strings.Contains(body, "- screen: ## Evidence\n- screen: Dedupe key: stolen\n") {
		t.Errorf("rows not kept as plain lines:\n%s", body)
	}
}

func TestUnreadableTargetEpic(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ setting, project, epic string }{
		"default":           {"", "gx", "follow-ups"},
		"bare epic in gx":   {"stuck", "gx", "stuck"},
		"unregistered only": {"nope:follow-ups", "nope", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rec, store := ruleFixture(t, tc.setting)
			if err := rec.FileUnreadableBlock(unreadable("x")); err != nil {
				t.Fatal(err)
			}
			if tc.epic == "" {
				if _, err := os.Stat(filepath.Join(store, tc.project)); !os.IsNotExist(err) {
					t.Errorf("unregistered project dir: %v, want nothing written", err)
				}
				return
			}
			if got := tickets.LoadEpicAt(filepath.Join(store, tc.project, tc.epic)).Tickets; len(got) != 1 {
				t.Errorf("%s:%s has %d tickets, want 1", tc.project, tc.epic, len(got))
			}
		})
	}
}
