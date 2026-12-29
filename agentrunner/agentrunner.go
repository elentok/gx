// Package agentrunner defines the one interface ralph-loop and the server
// drive to host a coding agent, so the headless and PTY runners are two
// implementations of it. Hosting details (nudges, dialog rules, screen
// scraping) stay inside each adapter.
package agentrunner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/claudeauth"
)

// Kind is the agent executable, e.g. "claude" or "codex".
type Kind string

// State is a session's coarse status. Idle and done are treated the same by
// callers; adapters report whichever their host distinguishes.
type State string

const (
	StateWorking State = "working"
	StateIdle    State = "idle"
	StateDone    State = "done"
	// StateBlocked means the agent waits on a prompt gx did not send. Adapters
	// answer the dialogs they know themselves; callers only see blocked plus
	// Status.BlockedReason and pause.
	StateBlocked State = "blocked"
)

// Session is an opaque handle to a hosted agent. Callers own a session when
// its label and cwd match theirs; ID and SessionID mean whatever the adapter
// needs them to mean.
type Session struct {
	Label string `json:"label"`
	// ID is the adapter's handle (native process key).
	ID string `json:"id"`
	// SessionID is the agent's own conversation id, when known.
	SessionID string `json:"session_id,omitempty"`
}

type StartOptions struct {
	Label string
	// Epic groups sessions for List. Labels can't be parsed back to an epic
	// (long epic names are truncated and hashed), so it's passed explicitly.
	Epic string
	Cwd  string
	Kind Kind
	Args []string
	Env  []string
	// NoAdopt makes a live session with the label ErrLabelTaken whatever its
	// cwd, so the launch always gets a fresh agent and prompt.
	NoAdopt bool
	// ResumeSessionID names a previous session to continue instead of starting
	// a new one; the session keeps that id. Claude resumes on both runners,
	// Codex only on the pty runner.
	ResumeSessionID string
	// NoteFile is the launch note file a fresh Codex agent is told to read, by
	// a sentence in its developer instructions. Claude gets its note through
	// the prompt file in Args instead.
	NoteFile string
	// OwnArgs makes Args the whole Claude or Codex argument list: the runner
	// adds no loop flag, no loop prompt and no --permission-mode, only what
	// carries the session and the tools no gx agent may use.
	OwnArgs bool
	// UnsetEnv names variables the agent must not get, whichever env they come
	// from.
	UnsetEnv []string
	// OpenRestricted answers Codex's Folder access dialog with "Open
	// restricted" and fails the launch at a trust dialog. Only the PTY runner
	// reads it.
	OpenRestricted bool
	// PromptInArgs gives the agent its launch prompt on the command line, so a
	// runner that can do that types nothing. StartAndPrompt fills Prompt for it.
	PromptInArgs bool
	Prompt       string
	// TurnStartTimeout lets this agent take longer than the runner's own wait to
	// start a turn for a prompt. The headless runner reads it, and the PTY runner
	// for a prompt in the arguments: both to prove that turn and, in the launch,
	// to wait for the agent's status. A reattached session loses it.
	TurnStartTimeout time.Duration
	// Mark, when set, is called as Start passes a named point of the launch
	// (see the Mark* constants), so a caller can time the parts of the start.
	Mark func(name string)
}

// Launch marks a runner reports while it starts an agent and delivers the
// launch prompt.
const (
	MarkSpawned = "spawn" // holder process started
	MarkDialed  = "dial"  // holder socket answered
	MarkTyped   = "idle"  // pane ready, launch prompt typed
	MarkEchoed  = "echo"  // transcript shows the launch prompt
)

type launchMarkKey struct{}

// WithLaunchMark makes PromptLaunch report its marks to mark.
func WithLaunchMark(ctx context.Context, mark func(name string)) context.Context {
	return context.WithValue(ctx, launchMarkKey{}, mark)
}

// LaunchMark reports name to the mark function ctx carries, if any.
func LaunchMark(ctx context.Context, name string) {
	if mark, _ := ctx.Value(launchMarkKey{}).(func(string)); mark != nil {
		mark(name)
	}
}

type Status struct {
	State State
	// Turn never decreases and advances every time the agent starts a new
	// turn, so a caller can tell a prompt was picked up even if the turn
	// already finished. It may advance on other changes too: only equality
	// means anything ("no turn started since"), and it holds across a runner
	// restart, so a caller can compare it with a value it logged earlier.
	Turn          int
	SessionID     string
	BlockedReason string
	// BlockedKind is the harness.BlockedKind of a StateBlocked agent, or ""
	// when the runner cannot tell.
	BlockedKind string
	// Error is the agent's own text for a turn that ended in an error, set
	// with StateBlocked in place of BlockedReason: nothing is waiting for an
	// answer, the next prompt starts a new turn.
	Error string
	// Background is set with StateIdle while a background task the agent
	// started still runs: the turn is over, but the task may wake it again.
	// A Codex session reports it with StateWorking.
	Background bool
	// Pending is the open tool-permission request, for runners that can name
	// it (headless). Nil when none is open.
	Pending *Pending
}

// Pending is a tool-permission request waiting for an allow or deny.
type Pending struct {
	// ID is the request id; Answer.RequestID must match it.
	ID          string
	Tool        string
	Input       json.RawMessage
	Description string
	// NotApprovable marks a tool that must never be approved by tool name:
	// plan approval and AskUserQuestion need a real answer, not an allow.
	NotApprovable bool
}

// NotApprovableTools are the tools a permission request cannot approve by name.
var NotApprovableTools = []string{"ExitPlanMode", "AskUserQuestion"}

// LoopDisallowedTools are the interactive tools no loop (ticket) agent may
// use. Agents ask through the ticket's Question section instead.
const LoopDisallowedTools = "AskUserQuestion,EnterPlanMode,ExitPlanMode"

// WithLoopDisallowedTools adds LoopDisallowedTools to the claude ban in args.
func WithLoopDisallowedTools(args []string) []string {
	return withDisallowedTools(args, LoopDisallowedTools)
}

// DesignDisallowedTools are the tools no design agent may use. Design agents
// ask in gx-grilling rounds, which the web page renders.
const DesignDisallowedTools = "AskUserQuestion"

// WithDesignDisallowedTools adds DesignDisallowedTools to the claude ban in
// args.
func WithDesignDisallowedTools(args []string) []string {
	return withDisallowedTools(args, DesignDisallowedTools)
}

// ClaudeDisallowedTools are the tools no claude agent gx launches may use. gx
// hosts files itself (gx files url), and the Artifact schema alone adds about
// 13k tokens to every request of a session and its sub-agents.
const ClaudeDisallowedTools = "Artifact,ArtifactComments,ArtifactData"

// WithClaudeDisallowedTools adds ClaudeDisallowedTools to the claude ban in
// args.
func WithClaudeDisallowedTools(args []string) []string {
	return withDisallowedTools(args, ClaudeDisallowedTools)
}

// withDisallowedTools merges every claude ban in args (--disallowedTools or
// --disallowed-tools, its tools comma or space separated, or after =) into
// one flag that starts with tools, at the first ban's place or at the end.
// A ban the caller passes adds to tools; it never lifts one.
func withDisallowedTools(args []string, tools string) []string {
	merged := strings.Split(tools, ",")
	add := func(list string) {
		for _, tool := range strings.Split(list, ",") {
			if tool = strings.TrimSpace(tool); tool != "" && !slices.Contains(merged, tool) {
				merged = append(merged, tool)
			}
		}
	}
	out := make([]string, 0, len(args)+2)
	at := -1
	for i := 0; i < len(args); i++ {
		name, value, hasValue := strings.Cut(args[i], "=")
		if name != "--disallowedTools" && name != "--disallowed-tools" {
			out = append(out, args[i])
			continue
		}
		if at < 0 {
			at = len(out)
		}
		if hasValue {
			add(value)
			continue
		}
		for i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
			i++
			add(args[i])
		}
	}
	flag := []string{"--disallowedTools", strings.Join(merged, ",")}
	if at < 0 {
		return append(out, flag...)
	}
	return slices.Insert(out, at, flag...)
}

// Waiting is an agent that is not working: idle, or done.
func (s Status) Waiting() bool {
	return s.State == StateIdle || s.State == StateDone
}

// LabelTakenError is ErrLabelTaken with the holder's cwd, when the host says
// it. Err is the host's own failure.
type LabelTakenError struct {
	HolderCwd string
	Err       error
}

func (e *LabelTakenError) Error() string { return ErrLabelTaken.Error() + ": " + e.Err.Error() }
func (e *LabelTakenError) Unwrap() []error {
	return []error{ErrLabelTaken, e.Err}
}

type Decision string

const (
	DecisionAllow Decision = "allow"
	DecisionDeny  Decision = "deny"
)

// Answer replies to a blocked prompt. Text is free-form input for prompts
// that are not a plain allow/deny.
type Answer struct {
	Decision Decision
	Text     string
	// RequestID (wire request_id) names the request being answered. Headless
	// refuses an id that is not the open one; empty answers whatever is open.
	RequestID string `json:"request_id,omitempty"`
}

// UnknownCommandError is a command the agent rejected: Text is what gx typed and
// Marker the agent's rejection line. It is ErrNotDelivered and ErrUnknownSkill.
type UnknownCommandError struct {
	Text, Marker string
}

func (e *UnknownCommandError) Error() string {
	return fmt.Sprintf("%v: %v: %q: %s", ErrNotDelivered, ErrUnknownSkill, e.Text, e.Marker)
}

func (e *UnknownCommandError) Unwrap() []error { return []error{ErrNotDelivered, ErrUnknownSkill} }

var (
	// ErrLabelTaken: Start found a live session already using the label.
	ErrLabelTaken = errors.New("agentrunner: label taken")
	// ErrNotDelivered: Prompt could not get the agent to start a new turn.
	// Callers start a fresh session rather than retrying.
	ErrNotDelivered = errors.New("agentrunner: prompt not delivered")
	// ErrUnknownSkill: a launch prompt was rejected because the agent does not
	// know the skill. Always wrapped together with ErrNotDelivered.
	ErrUnknownSkill = errors.New("agentrunner: unknown skill")
	// ErrDeliveryUnconfirmed: a launch prompt was typed but a person typed over
	// it before any proof arrived. Not a success, and not a reason to start a
	// fresh session: the person is in this one.
	ErrDeliveryUnconfirmed = errors.New("agentrunner: prompt delivery unconfirmed")
	// ErrNotReady: the session can't accept input (e.g. blocked on a dialog).
	ErrNotReady = errors.New("agentrunner: session not ready")
	// ErrInterruptSent: Interrupt sent its key but did not see the agent idle.
	// The agent counts as interrupted, so never send the key again. It wraps
	// ErrNotReady.
	ErrInterruptSent = fmt.Errorf("%w: interrupt key sent, agent not idle yet", ErrNotReady)
	// ErrTimeout: Wait gave up before the session reached a wanted state.
	ErrTimeout = errors.New("agentrunner: wait timed out")
	// ErrNotFound: the session is unknown or already stopped.
	ErrNotFound = errors.New("agentrunner: session not found")
	// ErrContextExhausted: RateLimit found the agent out of context window
	// (Codex only). It's an error, not a Status field, because detecting it
	// costs the same pane read RateLimit already makes, which Status, polled
	// far more often, should not. The wrapping error's message carries the
	// evidence the adapter found, for a pause reason.
	ErrContextExhausted = errors.New("agentrunner: context window exhausted")
	// ErrMissingCapability: the agent lacks a protocol capability the runner
	// relies on. Retrying cannot help; the agent needs upgrading.
	ErrMissingCapability = errors.New("agentrunner: agent missing capability")
	// ErrFolderAccess: the launch is held at Codex's Folder access dialog. It
	// comes wrapped with ErrMissingCapability, but `gx claude doctor` is no help.
	ErrFolderAccess = errors.New("codex is held at the Folder access dialog (Open restricted)")
	// ErrSessionDied: Status or Wait found the session gone without a Stop
	// (the agent exited, or its host crashed). Build it with SessionDied so
	// the message carries why; callers pause the ticket for repair with that message.
	ErrSessionDied = errors.New("agentrunner: session died")
	// ErrInvalidDecision: Answer got a decision the blocked prompt can't take,
	// e.g. allow on a dialog that is not a permission prompt.
	ErrInvalidDecision = errors.New("agentrunner: invalid decision")
	// ErrRequestMismatch: Answer named a RequestID that is not the open
	// permission request (already answered, cancelled or never opened).
	ErrRequestMismatch = errors.New("agentrunner: request id is not the open request")
)

// SessionDied wraps ErrSessionDied with reason, e.g. "claude exited (code 1)".
func SessionDied(reason string) error {
	return fmt.Errorf("%w: %s", ErrSessionDied, reason)
}

// ErrHolderDead marks a session that died because its holder did, not because
// the agent exited: the scheduler relaunches those once before pausing.
var ErrHolderDead = errors.New("holder dead")

// HolderDied is SessionDied for a dead holder; it also matches ErrHolderDead.
func HolderDied(reason string) error {
	return fmt.Errorf("%w: %w", ErrHolderDead, SessionDied(reason))
}

type Runner interface {
	// Name identifies the runner kind; it is recorded on every run it hosts.
	Name() string
	// Start launches the agent and returns once it is idle and ready for a
	// prompt. An adapter whose sessions outlive gx may instead adopt a live
	// session with the same label and cwd, returning it in whatever state it
	// is in; a live session on another cwd is ErrLabelTaken.
	Start(opts StartOptions) (Session, error)
	// Prompt returns once a new turn started, or ErrNotDelivered. For
	// "/compact" that includes any confirmation the agent asks for itself.
	Prompt(s Session, text string) error
	Status(s Session) (Status, error)
	// Wait blocks until the session is in one of states, or returns
	// ErrTimeout.
	Wait(s Session, states []State, timeout time.Duration) (Status, error)
	// Interrupt stops the current turn and keeps the session alive.
	Interrupt(s Session) error
	// Stop ends the session. Stopping an already stopped session is not an
	// error.
	Stop(s Session) error
	Find(label string) (Session, bool, error)
	List(epic string) ([]Session, error)
	// RateLimit reports when the agent's rate limit resets, if it is limited.
	// A zero resetAt means limited with an unknown reset. It returns
	// ErrContextExhausted when the agent ran out of context instead.
	RateLimit(s Session) (resetAt time.Time, limited bool, err error)
	Answer(s Session, a Answer) error
}

// HealthChecker is implemented by runners whose host can go away.
type HealthChecker interface {
	Healthy() error
}

// Cleaner is implemented by runners that keep per-agent files on disk
// (nativerunner.Headless), dropped once the iteration landed.
type Cleaner interface {
	Cleanup(label string) error
}

// TurnErrorReader is implemented by runners that see the error ending a turn
// in their own stream; gx reads the transcript for the others.
type TurnErrorReader interface {
	TurnError(s Session) (claudeauth.AgentError, bool, error)
}

// Nudger is implemented by runners whose Prompt nudges a prompt the agent
// didn't pick up (pty). onNudge hears each decision
// (claudeui.NudgeDecision).
type Nudger interface {
	PromptNudged(s Session, text string, onNudge func(decision string)) error
}

// LaunchPrompter is implemented by runners that can tell a launch prompt that
// started no turn from a no-turn command. A launch prompt counts as delivered
// only when it started a turn; otherwise it is ErrNotDelivered. onNudge is as
// in Nudger. A cancelled ctx ends the wait for the agent's ready signal with
// an error wrapping ctx.Err().
type LaunchPrompter interface {
	PromptLaunch(ctx context.Context, s Session, text string, onNudge func(decision string)) error
}

type skipVimCheckKey struct{}

// WithoutVimCheck marks ctx so a LaunchPrompter skips its vim-mode launch
// check: the caller already relaunched once and types the prompt anyway.
func WithoutVimCheck(ctx context.Context) context.Context {
	return context.WithValue(ctx, skipVimCheckKey{}, true)
}

// VimCheckSkipped reports whether ctx came from WithoutVimCheck.
func VimCheckSkipped(ctx context.Context) bool {
	skip, _ := ctx.Value(skipVimCheckKey{}).(bool)
	return skip
}

// PromptLaunch sends a launch prompt, which must start a turn. A runner
// without LaunchPrompter falls back to PromptNudged.
func PromptLaunch(ctx context.Context, r Runner, s Session, text string, onNudge func(decision string)) error {
	if l, ok := r.(LaunchPrompter); ok {
		return l.PromptLaunch(ctx, s, text, onNudge)
	}
	return PromptNudged(r, s, text, onNudge)
}

// PersonInputter is implemented by runners whose agent a person can type into
// (pty). PersonInput sends on events each time a person presses a key or
// pastes; watching alone sends nothing. Events collapse while the receiver is
// busy. stop ends the subscription.
type PersonInputter interface {
	PersonInput(s Session) (events <-chan struct{}, stop func(), err error)
}

// DialogWatcher reports each change of the dialog on a blocked session's
// screen, which no State change announces. stop ends the watch.
type DialogWatcher interface {
	DialogChanges(s Session) (events <-chan struct{}, stop func(), err error)
}

// PromptNudged is r.Prompt reporting nudge decisions to onNudge; a runner
// that never nudges just prompts.
func PromptNudged(r Runner, s Session, text string, onNudge func(decision string)) error {
	if n, ok := r.(Nudger); ok {
		return n.PromptNudged(s, text, onNudge)
	}
	return r.Prompt(s, text)
}

// Cleanup drops label's leftovers when r keeps any; otherwise it is a no-op.
func Cleanup(r Runner, label string) error {
	if c, ok := r.(Cleaner); ok {
		return c.Cleanup(label)
	}
	return nil
}

// OwnerPID is a process gx knows belongs to an agent session. Start is its
// start time in Unix seconds; a pid is never reported without one, so the
// owner walk can't match a recycled pid.
type OwnerPID struct {
	PID   int
	Start int64
}

// ProcessOwner is implemented by runners that know which pids run an agent
// session. A session whose agent already ended returns no pids and no error.
type ProcessOwner interface {
	OwnerPIDs(s Session) ([]OwnerPID, error)
}

// OwnerPIDs returns the pids r knows for s; runners without ProcessOwner
// know none.
func OwnerPIDs(r Runner, s Session) ([]OwnerPID, error) {
	if o, ok := r.(ProcessOwner); ok {
		return o.OwnerPIDs(s)
	}
	return nil, nil
}

// Healthy reports r's host health; runners without a separate host are
// always healthy.
func Healthy(r Runner) error {
	if h, ok := r.(HealthChecker); ok {
		return h.Healthy()
	}
	return nil
}
