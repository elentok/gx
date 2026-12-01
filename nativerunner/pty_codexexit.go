package nativerunner

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/nativerunner/proctable"
)

const (
	// codexExitFilesWait bounds the wait for a holder that is still saving
	// Codex's exit, which first reads the rest of the pty.
	codexExitFilesWait = 5 * time.Second
	// codexExitRows is how much of the last screen the exit reason carries.
	codexExitRows = 5
)

// codexExit is Codex's exit as the holder saved it in dir: the code and the end
// of the last screen. It waits for those files up to wait, or until exited
// closes.
func codexExit(dir string, exited <-chan struct{}, poll, wait time.Duration) (string, bool) {
	deadline := time.After(wait)
	for last := false; ; {
		// The holder writes exit-code last, so the screen is whole once it is
		// there.
		code, err := os.ReadFile(filepath.Join(dir, holder.ExitCodeFile))
		if err == nil && len(code) > 0 {
			text := codexExitedText(strings.TrimSpace(string(code)))
			if screen := lastScreenRows(dir); screen != "" {
				text += ": " + screen
			}
			return text, true
		}
		if last {
			return "", false
		}
		select {
		case <-exited:
			last = true
		case <-deadline:
			last = true
		case <-time.After(poll):
		}
	}
}

func codexExitedText(code string) string {
	return fmt.Sprintf("codex exited (code %s)", code)
}

// lastScreenRows joins the last non-blank rows of dir's saved screen on one
// line, or is "" when there is no screen.
func lastScreenRows(dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, holder.ScreenFile))
	if err != nil {
		return ""
	}
	var rows []string
	for row := range strings.SplitSeq(string(data), "\n") {
		if row = strings.TrimSpace(row); row != "" {
			rows = append(rows, row)
		}
	}
	return strings.Join(rows[max(0, len(rows)-codexExitRows):], " ")
}

// codexLaunchErr replaces a failed launch's err with Codex's exit, when it was
// one. Call it before killLaunch, which would stop the holder saving the exit.
func (l ptyLauncher) codexLaunchErr(ss *ptySession, dir string, err error) error {
	var wait time.Duration
	// Any launch step can fail on a Codex that is gone while its holder still
	// saves the exit.
	if ss.claudePID > 0 {
		if _, alive, lerr := proctable.OrPS(l.procs).Lookup(ss.claudePID); lerr == nil && !alive {
			wait = codexExitFilesWait
		}
	}
	if text, ok := codexExit(dir, ss.exited, l.poll, wait); ok {
		return fmt.Errorf("pty start: %s", text)
	}
	var exited *holder.ClaudeExitedError
	if errors.As(err, &exited) {
		return fmt.Errorf("pty start: %s", codexExitedText(fmt.Sprint(exited.Code)))
	}
	return err
}
