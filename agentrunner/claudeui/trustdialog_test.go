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
}
