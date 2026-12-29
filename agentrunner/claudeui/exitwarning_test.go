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
	// claude 2.1.355 words it differently, below the input box and status line.
	if !claudeui.ExitWarning([]string{"❯ ", "───", "  ? for shortcuts", "  ctrl+c again to exit"}) {
		t.Error("the new warning row did not count")
	}
	if claudeui.ExitWarning([]string{`⏺ It shows "ctrl+c again to exit".`}) {
		t.Error("a quoted new warning counted")
	}
}
