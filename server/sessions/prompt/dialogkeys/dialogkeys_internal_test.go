package dialogkeys

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/agentrunner/claudeui"
	"github.com/elentok/gx/server/wire"
)

// The titled single-question screen has no tab bar; its card answers by the
// same rows as the tabbed layout: pick row 2, or type into the last row.
func TestDialogKeysTitledSingle(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../../../agentrunner/claudeui/testdata/ask-title-single.screen.txt")
	if err != nil {
		t.Fatal(err)
	}
	d, ok := claudeui.ParseAskDialog(strings.Split(string(raw), "\n"))
	if !ok {
		t.Fatal("the titled screen is not read")
	}
	if len(d.Tabs) != 1 {
		t.Errorf("tabs = %d, want 1 (no review step)", len(d.Tabs))
	}

	picks, text, err := dialogPicks(d, wire.SessionAnswer{Choice: "2"})
	if err != nil || !slices.Equal(picks, []int{1}) || text != "" {
		t.Errorf("pick 2 = %v %q %v, want [1]", picks, text, err)
	}
	picks, text, err = dialogPicks(d, wire.SessionAnswer{Choice: "other", Text: "wait a day"})
	if err != nil || !slices.Equal(picks, []int{3}) || text != "wait a day" {
		t.Errorf("other = %v %q %v, want [3] with the text", picks, text, err)
	}
	if got := rowOf(d); got != 0 {
		t.Errorf("cursor row = %d, want 0", got)
	}
}

func TestDirDialogOpen(t *testing.T) {
	t.Parallel()
	trust := []string{
		"Accessing workspace:", "", "/x/repo", "",
		"Quick safety check: Is this a project you created or one you trust?",
		"❯ No, exit", "  Yes, I trust this folder",
	}
	addDir := []string{"Adding a new directory:", "", "/x/pnpm", "", "  No, exit", "❯ Yes, add it"}
	for name, c := range map[string]struct {
		rows []string
		kind claudeui.Startup
		want bool
	}{
		"trust, still trust":     {trust, claudeui.StartupTrust, true},
		"add dir, still add dir": {addDir, claudeui.StartupAddDir, true},
		"add dir, then trust":    {trust, claudeui.StartupAddDir, false},
		"trust, then add dir":    {addDir, claudeui.StartupTrust, false},
		"trust, no dialog":       {[]string{"❯ "}, claudeui.StartupTrust, false},
		"add dir, no dialog":     {[]string{"❯ "}, claudeui.StartupAddDir, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := dirDialogOpen(c.rows, c.kind); got != c.want {
				t.Errorf("dirDialogOpen = %v, want %v", got, c.want)
			}
		})
	}
}
