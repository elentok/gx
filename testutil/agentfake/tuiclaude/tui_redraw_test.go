package tuiclaude

import . "github.com/elentok/gx/testutil/agentfake"

import (
	"io"
	"strings"
	"testing"
	"time"
)

func TestTUIClaude_WaitingDialogIgnoresAPasteButTakesKeys(t *testing.T) {
	f := startTUIFake(t, tuiLaunchArgs)
	f.waitStatus(StatusIdle, "")
	send := func(keys string) {
		t.Helper()
		if _, err := io.WriteString(f.stdin, keys); err != nil {
			t.Fatal(err)
		}
	}
	redrawn := func() {
		t.Helper()
		f.control(Control{Action: ActionBlock})
		f.control(Control{Action: ActionRedraw, Dialog: BashPermissionDialog("ls")})
		f.waitStatus(StatusWaiting, "permission prompt")
	}
	paste := PasteStart + "pasted 1" + PasteEnd

	redrawn()
	const footer = "Esc to cancel"
	f.waitScreen(footer)
	// Ctrl+U redraws the dialog, so a second footer proves the paste was read.
	send(paste + string(rune(CtrlU)))
	f.waitFor("the dialog drawn again", func() bool { return strings.Count(f.screen.String(), footer) == 2 })
	f.waitStatus(StatusWaiting, "permission prompt")
	send("1")
	f.waitStatus(StatusBusy, "")

	redrawn()
	send(string(rune(EscKey)))
	f.waitStatus(StatusIdle, "")
	if screen := f.screen.String(); strings.Contains(screen, "pasted") {
		t.Errorf("the ignored paste reached the screen: %q", screen)
	}
}

func TestTUIClaude_RedrawDelayHoldsBackTheScreenAfterAKey(t *testing.T) {
	const delay = 500 * time.Millisecond
	f := startTUIFake(t, tuiLaunchArgs, TUIRedrawDelayEnv+"="+delay.String())
	f.waitFor("pid file", func() bool { return f.pidFile() != nil })

	start := time.Now()
	if _, err := io.WriteString(f.stdin, "zqx"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(f.screen.String(), "zqx") {
		t.Fatalf("screen shows the typed text before the delay: %q", f.screen.String())
	}
	f.waitScreen("zqx")
	if got := time.Since(start); got < delay {
		t.Fatalf("screen changed after %v, want at least %v", got, delay)
	}
}
