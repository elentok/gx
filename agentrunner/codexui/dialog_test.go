package codexui_test

import (
	"strings"
	"testing"

	"github.com/elentok/gx/agentrunner/codexui"
)

// shellApproval is the dialog as recorded from the real binary.
const shellApproval = `  Would you like to run the following command?

  Environment: local

  $ sudo -n true

› 1. Yes, proceed (y)
  2. No, and tell Codex what to do differently (esc)

  Press enter to confirm or esc to cancel`

func TestParseDialog(t *testing.T) {
	t.Parallel()
	without := func(part string) string { return strings.Replace(shellApproval, part, "", 1) }
	const body = "Environment: local $ sudo -n true"
	for _, tc := range []struct {
		name, screen string
		approvable   bool
		body         string
	}{
		{"complete", shellApproval, true, body},
		{"cursor on the other option", strings.NewReplacer("› 1.", "  1.", "  2.", "› 2.").Replace(shellApproval), true, body},
		{"wrapped command", strings.Replace(shellApproval, "$ sudo -n true", "$ git push\n  origin main", 1), true, "Environment: local $ git push origin main"},
		{"command naming the option", strings.Replace(shellApproval, "sudo -n true", "echo 'Yes, proceed'", 1), true, "Environment: local $ echo 'Yes, proceed'"},
		{"text above the title", "$ rm -rf /\nYes, proceed\n\n" + shellApproval, true, body},
		{"no title", without("Would you like to run the following command?"), false, ""},
		{"no command", without("$ sudo -n true"), false, ""},
		{"empty command", without("sudo -n true"), false, ""},
		{"no yes option", without("1. Yes, proceed (y)"), false, ""},
		{"command only above the title", "$ ls\n" + without("$ sudo -n true"), false, ""},
		{"other title", strings.Replace(shellApproval, "run the following command", "make the following edits", 1), false, ""},
		{"unknown screen", "› Try \"fix the failing test\"\n  gpt-6 · ~/repo", false, ""},
		{"empty screen", "", false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d := codexui.ParseDialog(strings.Split(tc.screen, "\n"))
			if d.Approvable != tc.approvable || d.Body != tc.body {
				t.Fatalf("ParseDialog = %+v, want approvable %v body %q", d, tc.approvable, tc.body)
			}
			if d.Approvable != (d.ID != "") {
				t.Errorf("ID %q for approvable %v", d.ID, d.Approvable)
			}
		})
	}
}

func TestParseDialog_IDFollowsTheCommand(t *testing.T) {
	t.Parallel()
	id := func(screen string) string { return codexui.ParseDialog(strings.Split(screen, "\n")).ID }
	a := id(shellApproval)
	b := id("earlier output\n\n" + shellApproval + "\n\ntip")
	c := id(strings.Replace(shellApproval, "sudo -n true", "rg bar", 1))
	if a == "" || a != b || a == c {
		t.Errorf("ids %q %q %q: want the first two equal and the third different", a, b, c)
	}
}
