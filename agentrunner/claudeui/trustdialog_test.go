package claudeui

import (
	"os"
	"strings"
	"testing"
)

func TestParseTrustDialog(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile("testdata/trust-w160.screen.txt")
	if err != nil {
		t.Fatal(err)
	}
	d, ok := ParseTrustDialog(strings.Split(string(b), "\n"))
	const dir = "/private/var/folders/nn/f4vf5h416tx1qn5_d67kjsdw0000gn/T/gxwf-trust.KlJIka"
	if !ok || d.Dir != dir || d.ID == "" {
		t.Fatalf("got %+v, %v", d, ok)
	}
	moved := strings.NewReplacer("❯ No, exit", "  No, exit", "  Yes, I trust", "❯ Yes, I trust").Replace(string(b))
	if again, _ := ParseTrustDialog(strings.Split(moved, "\n")); again.ID != d.ID {
		t.Errorf("id after a cursor move = %q, want %q", again.ID, d.ID)
	}
	quoted := []string{"> why does it say", "Accessing workspace:", "/x", "Yes, I trust this folder"}
	if got, ok := ParseTrustDialog(quoted); ok {
		t.Errorf("a quoted anchor parsed as %+v", got)
	}

	// The same dialog on a 60-column screen wraps the folder mid-word.
	const long = "/Users/david/.local/share/gx/tickets/gx/agent-runner-phase2/evidence/02-vt/claude-run/w60/cwd"
	wrapped, ok := ParseTrustDialog(replayScreen(t, "trust-w60", 60, 30).Rows())
	oneRow, _ := ParseTrustDialog(strings.Split(strings.Replace(string(b), dir, long, 1), "\n"))
	if !ok || wrapped.Dir != long || wrapped.ID != oneRow.ID {
		t.Errorf("wrapped = %+v, %v; on one row = %+v", wrapped, ok, oneRow)
	}
}
