package claudeui_test

import (
	"testing"

	"github.com/elentok/gx/agentrunner/claudeui"
)

func TestExitWarning(t *testing.T) {
	t.Parallel()
	if !claudeui.ExitWarning([]string{"❯ ", "  Press Ctrl-C again to exit"}) {
		t.Error("the warning row did not count")
	}
	if claudeui.ExitWarning([]string{`⏺ It shows "Press Ctrl-C again to exit".`}) {
		t.Error("a quoted warning counted")
	}
}
