package agentfake

import (
	"os"
	"strings"
	"sync"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/agentrunner/screen"
	"github.com/elentok/gx/harness"
)

// Fake harness names, registered by RegisterHarness.
const (
	HarnessKind agentrunner.Kind = "agentfake"
	// NoResumeHarnessKind is the fake harness that cannot resume.
	NoResumeHarnessKind agentrunner.Kind = "agentfake-no-resume"
)

// RegisterHarness registers the fake harnesses. Call it from TestMain, so
// the server and holder tests never name claude.
func RegisterHarness() {
	harness.Register(HarnessKind, Harness{})
	harness.Register(NoResumeHarnessKind, Harness{NoResume: true})
}

// Harness runs the fake program: the test binary itself, with ProgramEnv
// set. Its status comes from OSC 7501 reports alone.
type Harness struct {
	NoResume bool
	// Dir is the program's side-channel dir the in-process Watch reads. Empty
	// means ProgramDirEnv, as for a program that runs in this process's env.
	Dir string
}

// SwitchesModels marks the fake as a model-switching harness, like Claude. The
// no-resume fake is not one, so tests have a harness the switch refuses.
func (h Harness) SwitchesModels() bool { return !h.NoResume }

// NewComposerScanner is claude's: the fake draws, or is told to write, the
// same composer marker.
func (Harness) NewComposerScanner() harness.ComposerScanner {
	claude, _ := harness.Lookup(harness.Claude)
	return claude.(harness.ComposerScanning).NewComposerScanner()
}

func (Harness) Launch(opts harness.LaunchOptions) harness.Command {
	claude, _ := harness.Lookup(harness.Claude)
	return programCommand(claude.Launch(opts), opts)
}

func (h Harness) Resume(conversationID string, opts harness.LaunchOptions) (harness.Command, bool) {
	if h.NoResume {
		return harness.Command{}, false
	}
	claude, _ := harness.Lookup(harness.Claude)
	cmd, _ := claude.Resume(conversationID, opts)
	return programCommand(cmd, opts), true
}

// programCommand runs the fake with the arguments claude's own launch would
// get, so the normal-editor-mode override reaches it and the probe's memory of
// the session is the real one.
func programCommand(claude harness.Command, opts harness.LaunchOptions) harness.Command {
	return harness.Command{
		Name: os.Args[0],
		Args: claude.Args,
		Env:  append(os.Environ(), append([]string{ProgramEnv + "=1"}, opts.Env...)...),
	}
}

func (h Harness) Watch(pid int, _ time.Time, scr harness.Screen, _ <-chan struct{}) (harness.Watcher, error) {
	return &programWatcher{pid: pid, dir: h.Dir, startup: func() bool {
		return scr != nil && h.StartupScreen(nil, scr.Rows()).Dialog != harness.NoDialog
	}}, nil
}

func (Harness) StartupScreen(_, rows []string) harness.Startup {
	for _, row := range rows {
		if strings.Contains(row, ProgramTrustPrompt) {
			return harness.Startup{Dialog: harness.TrustDialog, Key: "\r"}
		}
	}
	return harness.Startup{}
}

// The input box renders like claude's, so the typing rules are claude's.
func (Harness) InputIsEmpty(styledRows []string) harness.InputState {
	return claudeTyping().InputIsEmpty(styledRows)
}

func (Harness) ClearKey() string { return claudeTyping().ClearKey() }

func (Harness) ReadyToType() bool { return true }

func claudeTyping() harness.Typing { return harness.ClaudeTyping() }

func (Harness) DisplayName(raw []byte) (string, bool) {
	return screen.Title(raw)
}

type programWatcher struct {
	pid int
	dir string
	// startup reports the trust dialog on screen, as claude's watcher does.
	startup func() bool
	mu      sync.Mutex
	status  harness.Status
	// idleSeen is set by the first idle report, the fake's ready rule.
	idleSeen    bool
	missedTurns int
}

// MissedTurnState is the report state that counts a missed turn and leaves
// the status as it was.
const MissedTurnState = "missedturn"

func (w *programWatcher) MissedTurns() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.missedTurns
}

// A report that moves no status still wakes the holder's watch stream.
var _ harness.MissedTurnWatcher = (*programWatcher)(nil)

// Ready is the OSC idle report: the fake has no pid file or input box.
func (w *programWatcher) Ready() harness.ReadySignal {
	if w.Status().State == harness.Blocked {
		return ""
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.idleSeen {
		return harness.ReadyOSC7501
	}
	return ""
}

func (w *programWatcher) Status() harness.Status {
	w.mu.Lock()
	st := w.status
	w.mu.Unlock()
	if st.State == harness.Starting && w.startup() {
		return harness.Status{State: harness.Blocked, Blocked: harness.BlockedDialog}
	}
	return st
}

// ConversationID rereads the program's file each time, so a program that
// took over a reused pid replaces a stale id.
func (w *programWatcher) ConversationID() string {
	dir := w.dir
	if dir == "" {
		dir = ProgramDir()
	}
	data, err := os.ReadFile(ProgramConversationPath(dir, w.pid))
	if err != nil {
		return ""
	}
	return string(data)
}

// OnChange never calls f: the program writes output whenever its status or
// conversation id changes.
func (w *programWatcher) OnChange(func()) {}

// Program ignores clear: the program sends it on exit, and Exited comes from
// the process's death.
func (w *programWatcher) Program(r harness.ProgramReport) {
	w.mu.Lock()
	defer w.mu.Unlock()
	switch r.State {
	case MissedTurnState:
		// A turn that began and ended between two polls: the status stays.
		w.missedTurns++
	case "working":
		w.status = harness.Status{State: harness.Working}
	case "done":
		w.status = harness.Status{State: harness.Idle}
		w.idleSeen = true
	case "background":
		// A turn that ended with a background task still running.
		w.status = harness.Status{State: harness.Working, Background: true}
		w.idleSeen = true
	case "idle":
		w.idleSeen = true
		// idle without done is an Esc-cancel, but only of a turn or a dialog.
		cancelled := w.status.State == harness.Working || w.status.State == harness.Blocked
		w.status = harness.Status{State: harness.Idle, Cancelled: cancelled}
	case "ratelimited":
		w.status = harness.Status{State: harness.RateLimited, Message: r.Message}
	case "error":
		w.status = harness.Status{State: harness.Blocked, Blocked: harness.BlockedError, Message: r.Message}
	case "blocked":
		kind := harness.BlockedQuestion
		switch harness.BlockedKind(r.Kind) {
		case harness.BlockedPermission, harness.BlockedDialog:
			kind = harness.BlockedKind(r.Kind)
		}
		w.status = harness.Status{State: harness.Blocked, Blocked: kind, Message: r.Message}
	}
}
