package claudeui

import (
	"os"
	"strings"
	"testing"
)

func TestParseDirDialog_Trust(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile("testdata/trust-w160.screen.txt")
	if err != nil {
		t.Fatal(err)
	}
	d, ok := ParseDirDialog(strings.Split(string(b), "\n"))
	const dir = "/private/var/folders/nn/f4vf5h416tx1qn5_d67kjsdw0000gn/T/gxwf-trust.KlJIka"
	if !ok || d.Kind != StartupTrust || d.Dir != dir || !strings.HasPrefix(d.ID, "trust-") || len(d.ID) != len("trust-")+12 {
		t.Fatalf("got %+v, %v", d, ok)
	}
	moved := strings.NewReplacer("❯ No, exit", "  No, exit", "  Yes, I trust", "❯ Yes, I trust").Replace(string(b))
	if again, _ := ParseDirDialog(strings.Split(moved, "\n")); again.ID != d.ID {
		t.Errorf("id after a cursor move = %q, want %q", again.ID, d.ID)
	}
	quoted := []string{"> why does it say", "Accessing workspace:", "/x", "Yes, I trust this folder"}
	if got, ok := ParseDirDialog(quoted); ok {
		t.Errorf("a quoted anchor parsed as %+v", got)
	}

	// The same dialog on a 60-column screen wraps the folder mid-word.
	const long = "/Users/david/.local/share/gx/tickets/gx/agent-runner-phase2/evidence/02-vt/claude-run/w60/cwd"
	wrapped, ok := ParseDirDialog(replayScreen(t, "trust-w60", 60, 30).Rows())
	oneRow, _ := ParseDirDialog(strings.Split(strings.Replace(string(b), dir, long, 1), "\n"))
	if !ok || wrapped.Dir != long || wrapped.ID != oneRow.ID {
		t.Errorf("wrapped = %+v, %v; on one row = %+v", wrapped, ok, oneRow)
	}
}

func TestParseDirDialog_TrustV2(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile("testdata/trust-v2-w160.screen.txt")
	if err != nil {
		t.Fatal(err)
	}
	rows := strings.Split(string(b), "\n")
	d, ok := ParseDirDialog(rows)
	const dir = "/private/tmp/claude-501/s/175754166462/scratchpad/trust.huNB8X"
	if !ok || d.Kind != StartupTrust || d.Dir != dir || !strings.HasPrefix(d.ID, "trust-") || d.Yes() != "Yes, I trust this folder" {
		t.Fatalf("got %+v, %v", d, ok)
	}
	if key := TrustKey(rows); key != "\x1b[B" {
		t.Errorf("key on the default cursor = %q, want Down", key)
	}
	onYes := strings.Split(strings.NewReplacer("❯ No, exit", "  No, exit", "  Yes, I trust", "❯ Yes, I trust").Replace(string(b)), "\n")
	if key := TrustKey(onYes); key != "\r" {
		t.Errorf("key on the trust option = %q, want Enter", key)
	}
	if again, _ := ParseDirDialog(onYes); again.ID != d.ID {
		t.Errorf("id after a cursor move = %q, want %q", again.ID, d.ID)
	}
}

func TestParseDirDialog_AddDir(t *testing.T) {
	t.Parallel()
	rows := []string{
		"Adding a new directory:", "",
		"/Users/x/Library/pnpm", "",
		"This session hasn't worked here before.", "",
		"  No, exit", "❯ Yes, add it",
	}
	d, ok := ParseDirDialog(rows)
	if !ok || d.Kind != StartupAddDir || d.Dir != "/Users/x/Library/pnpm" || !strings.HasPrefix(d.ID, "adddir-") || len(d.ID) != len("adddir-")+12 {
		t.Fatalf("got %+v, %v", d, ok)
	}
	moved := append(append([]string{}, rows[:6]...), "❯ No, exit", "  Yes, add it")
	if again, _ := ParseDirDialog(moved); again.ID != d.ID {
		t.Errorf("id after a cursor move = %q, want %q", again.ID, d.ID)
	}
	if _, ok := ParseDirDialog(rows[:1]); ok {
		t.Error("title alone must not parse")
	}
	other, _ := ParseDirDialog([]string{"Adding a new directory:", "/other", "❯ Yes, add it"})
	if other.ID == d.ID {
		t.Error("different directories share an id")
	}

	// Claude splits a long word anywhere, and drops the space it wraps at.
	screen := func(dirRows ...string) []string {
		return append(append([]string{rows[0], ""}, dirRows...), rows[3:]...)
	}
	for _, c := range []struct{ name, one, first, second, want string }{
		{"mid-word", "/Users/x/Library/pnpm", " /Users/x/Libr", " ary/pnpm", "/Users/x/Library/pnpm"},
		{"at a space", "/Users/x/My Docs", " /Users/x/My", " Docs", "/Users/x/MyDocs"},
	} {
		wrapped, ok := ParseDirDialog(screen(c.first, c.second))
		oneRow, _ := ParseDirDialog(screen(c.one))
		if !ok || wrapped.Dir != c.want || wrapped.ID != oneRow.ID {
			t.Errorf("%s: wrapped = %+v, %v; on one row = %+v", c.name, wrapped, ok, oneRow)
		}
	}
}
