package codexdoctor

import (
	"fmt"
	"strings"
	"time"

	"github.com/elentok/gx/agentrunner/codexui"
	"github.com/elentok/gx/agentrunner/screen"
	"github.com/elentok/gx/harness"
)

// screenReads replays frames onto a screen the size of the session's pty and
// reports whether read accepts it after any of them.
func screenReads(frames []Frame, read func(rows []string) bool) bool {
	scr := screen.NewScreen(ptyCols, ptyRows)
	for _, f := range frames {
		_, _ = scr.Write(f.Data)
		if read(scr.Rows()) {
			return true
		}
	}
	return false
}

// lastScreen replays frames the same way and returns the last screen that was
// not blank, since an exiting codex can clear it.
func lastScreen(frames []Frame) string {
	scr := screen.NewScreen(ptyCols, ptyRows)
	defer scr.Close()
	var last string
	for _, f := range frames {
		_, _ = scr.Write(f.Data)
		if s := strings.TrimRight(strings.Join(scr.Rows(), "\n"), " \n"); s != "" {
			last = s
		}
	}
	return last
}

func readsQuestion(rows []string) bool {
	_, ok := codexui.ParseOverlay(rows)
	return ok
}

func readsApproval(rows []string) bool {
	return codexui.ParseDialog(rows).Approvable
}

// blockedStatuses is each Blocked status gx's Codex watcher takes from the
// OSC 7501 reports in frames.
func blockedStatuses(frames []Frame) ([]harness.Status, error) {
	watcher, err := codexHarness().Watch(0, time.Time{}, nil, nil)
	if err != nil {
		return nil, err
	}
	var parser harness.ProgramStatusParser
	var blocked []harness.Status
	for _, f := range frames {
		_, reports := parser.Feed(f.Data)
		for _, r := range reports {
			if r.App != "codex" || r.State == "" {
				continue
			}
			watcher.Program(r)
			if s := watcher.Status(); s.State == harness.Blocked {
				blocked = append(blocked, s)
			}
		}
	}
	return blocked, nil
}

func checkQuestionDialog(in Input) (string, bool) {
	var o codexui.Overlay
	found := screenReads(in.Frames, func(rows []string) (ok bool) {
		o, ok = codexui.ParseOverlay(rows)
		return ok
	})
	if !found {
		return fmt.Sprintf("gx read no question overlay in %d frames", len(in.Frames)), false
	}
	return fmt.Sprintf("read question %d/%d with %d rows", o.Number, o.Total, o.Rows), true
}

func checkPermissionDialog(in Input) (string, bool) {
	var d codexui.Dialog
	found := screenReads(in.Frames, func(rows []string) bool {
		d = codexui.ParseDialog(rows)
		return d.Approvable
	})
	if !found {
		return fmt.Sprintf("gx read no approval dialog in %d frames", len(in.Frames)), false
	}
	return fmt.Sprintf("read the approval dialog %q", d.Body), true
}

// checkBlockedReport wants a report gx turns into Blocked on a permission. gx
// reads any other kind as a question, so a lost kind fails here.
func checkBlockedReport(in Input) (string, bool) {
	blocked, err := blockedStatuses(in.Frames)
	if err != nil {
		return err.Error(), false
	}
	if len(blocked) == 0 {
		return "no OSC 7501 state=blocked report from app=codex reached the PTY", false
	}
	for _, s := range blocked {
		if s.Blocked == harness.BlockedPermission {
			return "the session reads Blocked on a permission", true
		}
	}
	return fmt.Sprintf("the approval dialog reads Blocked on a %s, want a permission", blocked[0].Blocked), false
}
