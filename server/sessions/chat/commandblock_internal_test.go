package chat

import (
	"os"
	"strings"
	"testing"
)

func TestPermissionCard_CapturedDialogFencesOnlyTheCommand(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../../agentrunner/claudeui/testdata/permission-w160.screen.txt")
	if err != nil {
		t.Fatal(err)
	}
	cards := PermissionCard(strings.Split(string(raw), "\n"), 0, "")
	if len(cards) != 1 {
		t.Fatal("the screen did not parse")
	}
	want := "Bash command\n\nRemove nonexistent file if present and echo marker\n\n```\nrm -f gxwf-nonexistent.txt && echo gxwf-done\n```"
	if got := cards[0].Questions[0].Body; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
}

func TestPermissionCard_CommandRowsKeepTheirSpacingAndWraps(t *testing.T) {
	t.Parallel()
	rule := strings.Repeat("╌", 30)
	cards := PermissionCard([]string{
		strings.Repeat("─", 30),
		" Bash command",
		" Write __init__.py",
		rule,
		" cat <<EOF > a.py",
		" def f():",
		"     return  1",
		"",
		" EOF",
		" echo aaaaaaaaaaaaaaaaaaaaaaaa",
		" bbbb",
		rule,
		" This command requires approval",
		" Do you want to proceed?", " ❯ 1. Yes", "   2. No",
	}, 0, "")
	if len(cards) != 1 {
		t.Fatal("the screen did not parse")
	}
	want := "Bash command\n\nWrite \\_\\_init\\_\\_.py\n\n```\ncat <<EOF > a.py\ndef f():\n    return  1\n\nEOF\n" +
		"echo aaaaaaaaaaaaaaaaaaaaaaaabbbb\n```\n\nThis command requires approval"
	if got := cards[0].Questions[0].Body; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
	// A card answered before this change must still match its dialog.
	if got, want := cards[0].DialogID, "5d1b42b8f9725973"; got != want {
		t.Errorf("dialog id = %q, want %q", got, want)
	}
}
