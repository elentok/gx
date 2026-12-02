package claudeui

import "testing"

func TestParseAddDirDialog(t *testing.T) {
	rows := []string{
		"Adding a new directory:", "",
		"/Users/x/Library/pnpm", "",
		"This session hasn't worked here before.", "",
		"  No, exit", "❯ Yes, add it",
	}
	d, ok := ParseAddDirDialog(rows)
	if !ok || d.Dir != "/Users/x/Library/pnpm" || d.ID == "" {
		t.Fatalf("got %+v, %v", d, ok)
	}
	again, _ := ParseAddDirDialog(append([]string{}, rows[:6]...))
	if _, ok := ParseAddDirDialog(rows[:1]); ok {
		t.Error("title alone must not parse")
	}
	_ = again
	other, _ := ParseAddDirDialog([]string{"Adding a new directory:", "/other", "❯ Yes, add it"})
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
		wrapped, ok := ParseAddDirDialog(screen(c.first, c.second))
		oneRow, _ := ParseAddDirDialog(screen(c.one))
		if !ok || wrapped.Dir != c.want || wrapped.ID != oneRow.ID {
			t.Errorf("%s: wrapped = %+v, %v; on one row = %+v", c.name, wrapped, ok, oneRow)
		}
	}
}
