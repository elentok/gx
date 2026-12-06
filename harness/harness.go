// Package harness is what runs inside an interactive agent session: how to
// launch and resume it, how to read its status, its startup dialogs and its
// display name. A runner decides how a session is hosted; a harness decides
// what runs in it.
package harness

import (
	"fmt"
	"time"

	"github.com/elentok/gx/agentrunner"
)

// Harness is one agent executable's side of an interactive session.
type Harness interface {
	// Launch is the command for a new session.
	Launch(opts LaunchOptions) Command
	// Resume is the command for a saved conversation; ok is false when the
	// harness can't resume.
	Resume(conversationID string, opts LaunchOptions) (cmd Command, ok bool)
	// Watch follows the session whose child is pid, spawned at spawned and
	// shown on scr, until stop closes.
	Watch(pid int, spawned time.Time, scr Screen, stop <-chan struct{}) (Watcher, error)
	// StartupScreen classifies a pre-session screen: the scrolled-off tail
	// and the visible rows.
	StartupScreen(scrolled, rows []string) Startup
	// DisplayName reads the session's name from its raw terminal output.
	DisplayName(raw []byte) (string, bool)
}

// LaunchOptions are the caller's parts of a launch.
type LaunchOptions struct {
	// SessionID is the conversation id a new session starts with.
	SessionID string
	// Args follow the harness's own args.
	Args []string
	// OwnArgs says Args are the whole launch: Codex adds no developer
	// instructions and no writable dirs to them. Claude ignores it.
	OwnArgs bool
	// Env is added to the cleaned-up environment.
	Env []string
	// Cwd is the dir the session runs in. Codex resume takes it as --cd.
	Cwd string
	// FilesOnly gives a fresh Codex launch the files sentence alone instead of
	// the loop prompt. Zero value keeps the loop prompt.
	FilesOnly bool
	// NoteFile is the launch note file a fresh Codex launch is told to read:
	// its sentence follows the prompt. Empty adds nothing. Resume ignores it.
	NoteFile string
}

// Command is what to run for a session.
type Command struct {
	Name string
	Args []string
	Env  []string
}

// Screen is the session's terminal as its host renders it.
type Screen interface {
	Rows() []string
	ScrollbackTail(n int) []string
}

// Watcher reports what a Watch has seen so far.
type Watcher interface {
	Status() Status
	// ConversationID is "" until the harness reports one.
	ConversationID() string
	// Program takes each OSC 7501 report the child writes, in order.
	Program(r ProgramReport)
	// OnChange sets f, called after each change to Status or ConversationID
	// the Watcher sees apart from the child's output, such as a file it
	// follows. A change the output drives may skip it.
	OnChange(f func())
	// Ready names the signal that first showed the input ready for a prompt
	// after launch, "" until one has. It is separate from Status and "" while
	// Status is Blocked.
	Ready() ReadySignal
}

// ReadySignal is what showed a session's input ready for a prompt.
type ReadySignal string

const (
	ReadyPidFile  ReadySignal = "pid"
	ReadyOSC7501  ReadySignal = "osc7501"
	ReadyComposer ReadySignal = "composer"
)

// TitleWatcher is a Watcher that also reads the child's OSC 0 window title,
// raw and whole. A host checks Watch's result for it.
type TitleWatcher interface {
	Watcher
	// Title takes each new title, in order.
	Title(title string)
}

// TurnWatcher is a Watcher with no pid status file that counts task starts,
// for a prompt to see its task begin.
type TurnWatcher interface {
	Watcher
	Turns() int
}

// AskDirSetter is a Watcher that reads ask-holds markers from the holder's
// state dir, so a host gives it that dir after Watch.
type AskDirSetter interface {
	SetAskDir(dir string)
}

// MissedTurnWatcher is a Watcher that counts turns that began and ended
// between two of its reads.
type MissedTurnWatcher interface {
	MissedTurns() int
}

// PidStatusWatcher is a Watcher that follows a claude-style pid status file
// and can freeze it. A host checks Watch's result for it: only such a watcher
// backs the frozen status and deny-reason ops.
type PidStatusWatcher interface {
	Watcher
	// PidState returns the last status read, nil before the file first
	// appears, and the turn count.
	PidState() (*PidStatus, int)
	// ProgramState is the last session-wide OSC 7501 state, "" before one or
	// after clear.
	ProgramState() string
	// RateLimitMessage is the message of the transcript's rate-limit API error
	// the agent has not moved past, and at is that error's own timestamp, which
	// the message's reset clock is relative to. limited is false when there is
	// none.
	RateLimitMessage() (message string, at time.Time, limited bool)
	// MenuOpen reports a usage limit menu on screen, which takes no prompt.
	MenuOpen() bool
	// Hold freezes what PidState and Status report until Release.
	Hold()
	Release()
	// WaitLive waits up to timeout for the live status to meet cond and
	// returns the live turn it met it at.
	WaitLive(timeout time.Duration, cond func(s PidStatus, turn int) bool) (int, bool)
}

// State is a Session status, less Exited: the server derives that from
// process death.
type State int

const (
	Starting State = iota
	Working
	Idle
	Blocked
	RateLimited
)

// BlockedKind is what a Blocked session waits on.
type BlockedKind string

const (
	BlockedPermission BlockedKind = "permission"
	BlockedQuestion   BlockedKind = "question"
	// BlockedDialog is a dialog that asks the agent's person nothing: a
	// pre-session dialog, or an open slash picker.
	BlockedDialog BlockedKind = "dialog"
	// BlockedError is a turn that ended in an error other than a usage limit.
	// Its input is ready: a prompt starts the next turn.
	BlockedError BlockedKind = "error"
)

// Status is a Session status as a harness reports it.
type Status struct {
	State State
	// Background is set while Working with a background task running.
	Background bool
	// Cancelled is set while Idle after an Esc-cancel rather than a finished
	// turn.
	Cancelled bool
	// Blocked and Message are set while Blocked.
	Blocked BlockedKind
	Message string
	// ResetAt is when a RateLimited session's limit lifts; zero when unknown.
	ResetAt time.Time
}

// Dialog is a pre-session dialog a harness can answer by key.
type Dialog int

const (
	NoDialog Dialog = iota
	TrustDialog
	HooksReviewDialog
	UpdateDialog
	ModelNudgeDialog
	DaemonDialog
	// AddDirDialog is claude's "Adding a new directory" dialog.
	AddDirDialog
	// RestrictedDialog is Codex's "Folder access" dialog for an untrusted
	// folder; see FolderAccess.
	RestrictedDialog
)

// Startup is a classified pre-session screen; Key answers Dialog.
type Startup struct {
	Dialog Dialog
	Key    string
	// Settle, when set, is how long the dialog must sit untouched before a
	// key goes in, and how long to wait between keys: it refuses keys typed
	// too soon after opening or after a refused key. Zero means the default
	// repeat spacing.
	Settle time.Duration
}

// Claude is the claude harness's name.
const Claude agentrunner.Kind = "claude"

// registered holds harnesses added at run time. Only test binaries add any,
// so a fake never ships in the production registry.
var registered = map[agentrunner.Kind]Harness{}

// Register adds h as kind. It is not safe to call while sessions run: call
// it from TestMain, before any Lookup.
func Register(kind agentrunner.Kind, h Harness) {
	registered[kind] = h
}

// ModelSwitcher marks a registered harness whose sessions switch models like
// Claude's. Test fakes that wrap Claude's launch implement it.
type ModelSwitcher interface{ SwitchesModels() bool }

// SwitchesModels says whether sessions of the named harness have a model list
// and can switch models: Claude, Codex, and registered harnesses that say so.
func SwitchesModels(name string) bool {
	kind := agentrunner.Kind(name)
	if kind == Claude || kind == Codex {
		return true
	}
	h, ok := registered[kind]
	if !ok {
		return false
	}
	s, ok := h.(ModelSwitcher)
	return ok && s.SwitchesModels()
}

// Lookup returns the harness for kind.
func Lookup(kind agentrunner.Kind) (Harness, error) {
	switch kind {
	case Claude:
		return claudeHarness{}, nil
	case Codex:
		return codexHarness{}, nil
	}
	if h, ok := registered[kind]; ok {
		return h, nil
	}
	return nil, fmt.Errorf("unknown harness %q", kind)
}
