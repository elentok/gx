package dialogkeys

import (
	"testing"

	"github.com/elentok/gx/agentrunner/claudeui"
)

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
