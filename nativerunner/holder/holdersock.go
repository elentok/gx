package holder

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/elentok/gx/agentrunner/screen"
	"github.com/elentok/gx/harness"
)

// claudeTyping is the holder child's typing rules; it reads the env the
// parent gave that child.
var claudeTyping = harness.ClaudeTyping()

// HolderSocketFile is the holder's unix socket in a pty agent directory.
const HolderSocketFile = "holder.sock"

// HolderProtocolVersion is the holder.sock protocol version ping reports.
const HolderProtocolVersion = 1

// The frozen core of holder.sock ops. A holder from any gx version serves
// these unchanged, so a gx upgrade never strands a live holder; anything new
// is an optional op the client checks with Supports first.
const (
	opPing   = "ping"
	opStatus = "status"
	opScreen = "screen"
	opKeys   = "keys"
	opStop   = "stop"
)

// OpDenyReason denies a permission prompt with a reason: Esc, wait for idle,
// then the reason as a prompt, as one step.
const OpDenyReason = "deny-reason"

// OpWatch upgrades the connection to a stream of StreamStatus messages, one
// per change, ending in StreamExit. A close without StreamExit means the
// holder died.
const OpWatch = "watch"

// OpTurnOSC is a marker, not an op: the holder's Turn includes the OSC
// working and sessionId bumps, and status carries the OSC state.
const OpTurnOSC = "turn-osc"

// OpScreenStyled returns the visible rows with their styling as SGR codes.
// The core screen op stays plain.
const OpScreenStyled = "screen-styled"

// OpComposerSeen reports the Composer seen flag: whether the agent's composer
// marker was in the raw output. Once set it stays set.
const OpComposerSeen = "composer-seen"

// OpPaste writes text to the child as one paste, bracketed when the child
// turned bracketed paste on.
const OpPaste = "paste"

// OpPersonKeys writes keys (or, with Paste set, a paste) to the child like
// keys, then wakes the watch streams with StreamInput, so gx's own nudges treat
// it as a person's input. Plain keys stay silent.
const OpPersonKeys = "person-keys"

// OpPersonCount is a marker, not an op: status carries how many times a person
// sent input (an attach key or paste, or person-keys), so a zero from this
// holder differs from one that does not count.
const OpPersonCount = "person-count"

// OpBatchBegin and OpBatchEnd bracket a gx batch: gx owns the input in
// between, and the attach that had it gets it back at the end.
const (
	OpBatchBegin = "batch-begin"
	OpBatchEnd   = "batch-end"
)

// holderOptionalOps are the optional ops this holder serves.
var holderOptionalOps = []string{OpDenyReason, OpWatch, OpAttach, OpTurnOSC, OpScreenStyled, OpPaste, OpPersonKeys, OpPersonCount, OpComposerSeen, OpBatchBegin, OpBatchEnd}

// typedTextMax is the longest text that goes to the child as plain keys. A
// tty read takes at most about 1 KB on macOS, and Claude Code keeps only the
// last read of unbracketed input that spans more than one, so longer text
// goes as a bracketed paste.
const typedTextMax = 512

// pasteSettle is how long TypeText waits after a paste. An Enter that lands
// while claude is still ingesting the paste is read as part of it (a newline,
// not a submit), so the caller's Enter needs this gap.
var pasteSettle = 500 * time.Millisecond

const (
	holderIOTimeout = 5 * time.Second
	// HolderStopGrace is how long stop waits for the child to exit on
	// SIGTERM before it kills it.
	HolderStopGrace = 5 * time.Second
)

// holderDenyTimeout bounds each wait in deny-reason: for idle after Esc, and
// for claude to pick the reason up after it is typed.
var holderDenyTimeout = 3 * time.Second

// One request and one response per connection, each a JSON object.
type holderRequest struct {
	Op         string `json:"op"`
	Keys       string `json:"keys,omitempty"`
	Scrollback int    `json:"scrollback,omitempty"`
	Reason     string `json:"reason,omitempty"`
	// Paste makes person-keys send Keys as a paste.
	Paste bool `json:"paste,omitempty"`
}

// StatusResponse lets a caller of StatusReply name the reply it got.
type StatusResponse = holderResponse

type holderResponse struct {
	Error   string   `json:"error,omitempty"`
	Version int      `json:"version,omitempty"`
	Ops     []string `json:"ops,omitempty"`
	// Pid is the child's pid, reported by ping.
	Pid int `json:"pid,omitempty"`
	// HolderPid, HolderStart and ChildStart are reported by ping. The starts are
	// Unix seconds from syshealth.ProcessStart, zero when the read failed.
	HolderPid   int      `json:"holder_pid,omitempty"`
	HolderStart int64    `json:"holder_start,omitempty"`
	ChildStart  int64    `json:"child_start,omitempty"`
	Screen      []string `json:"screen,omitempty"`
	Scrollback  []string `json:"scrollback,omitempty"`
	// Read is the sizes behind a screen-styled read. A holder without it
	// reads as trusted.
	Read *ReadState `json:"read,omitempty"`
	// Claude is nil until claude's pid status file first appears.
	Claude *harness.PidStatus `json:"claude,omitempty"`
	Turn   int                `json:"turn,omitempty"`
	// Program is claude's last session-wide OSC 7501 state, empty before one
	// and after clear.
	Program string `json:"program,omitempty"`
	// RateLimited, RateLimitMessage and RateLimitAt carry the transcript's
	// rate-limit API error the agent has not moved past. A holder without them
	// reads as not limited, or as a zero time, so no op negotiation is needed.
	RateLimited      bool      `json:"rate_limited,omitempty"`
	RateLimitMessage string    `json:"rate_limit_message,omitempty"`
	RateLimitAt      time.Time `json:"rate_limit_at,omitzero"`
	// Exited is claude's exit code, reported by status once claude exits.
	Exited *int `json:"exited,omitempty"`
	// Watched is the watcher's status for a harness with no pid status file,
	// such as Codex. A holder without it reads as none.
	Watched *streamStatus `json:"watched,omitempty"`
	// ComposerSeen is the composer-seen op's answer.
	ComposerSeen bool `json:"composer_seen,omitempty"`
	// PersonInputs is OpPersonCount's count.
	PersonInputs int64 `json:"person_inputs,omitempty"`
}

// denyBusyMessage is the keys error while a deny-reason step runs. The
// response shape is frozen, so the client tells the refusal apart by this text.
const denyBusyMessage = "deny-reason in progress"

// ErrHolderDenyBusy is the client's error for a keys op the holder refused
// because a deny-reason step is running. Nothing was written.
var ErrHolderDenyBusy = errors.New(denyBusyMessage)

// ClaudeExitedError is status's error once claude has exited. The holder
// writes exit-code only after its final flush, so this is how a caller tells a
// normal exit from a holder failure until then.
type ClaudeExitedError struct{ Code int }

func (e *ClaudeExitedError) Error() string { return fmt.Sprintf("claude exited (code %d)", e.Code) }

// holderServer answers holder.sock requests for one child.
type holderServer struct {
	// composer is the Composer seen flag, set once by the output scan.
	composer *composerSeen
	scr      *screen.Screen
	ptmx     *os.File
	proc     *os.Process
	// holderStart and childStart are read once; zero means the read failed.
	holderStart, childStart int64
	// pid is nil for a harness whose watcher has no pid status.
	pid     harness.PidStatusWatcher
	watcher harness.Watcher
	name    *displayName
	// session and log key and receive the vim probe's decisions.
	session string
	log     *slog.Logger
	frames  *frameHub
	// readHook runs before each screen-styled read; nil in a real holder.
	readHook func(*frameHub) error
	// inputs wakes the watch streams when a client types on an attach.
	inputs signalHub
	// personInputs counts a person's keys and pastes, never gx's own typing or
	// the mouse.
	personInputs atomic.Int64
	// changes wakes the watch streams when what they send may have changed:
	// on the watcher's own changes and on output, which drives the rest.
	changes signalHub
	ops     []string
	// denyStep is claimed for a whole deny-reason step, so only one runs.
	denyStep atomic.Bool
	// denying is set while a step runs, once attach input is held; keys is
	// refused meanwhile. A client that sees it may type at once, so it must
	// not show before the hold or that input would reach claude ahead of Esc.
	denying atomic.Bool
	// exited closes once the child has exited and exitCode is set.
	exited   chan struct{}
	exitCode int
	// finished closes once the holder has saved the child's exit, so a watch
	// stream's StreamExit never beats the last-screen file.
	finished chan struct{}

	mu        sync.Mutex
	finishing bool
	// streams counts watch and attach streams still sending, which finish
	// waits for.
	streams sync.WaitGroup
}

func (h *holderServer) serve(ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go h.handle(conn)
	}
}

func (h *holderServer) handle(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(holderIOTimeout))
	var req holderRequest
	dec := json.NewDecoder(conn)
	if err := dec.Decode(&req); err != nil {
		return
	}
	if req.Op == OpWatch && slices.Contains(h.ops, OpWatch) {
		h.watch(conn)
		return
	}
	if req.Op == OpAttach && slices.Contains(h.ops, OpAttach) {
		// The decoder may have read past the request into the first stream
		// messages.
		h.attach(conn, bufio.NewReader(io.MultiReader(dec.Buffered(), conn)))
		return
	}
	resp, after := h.answer(req)
	// deny-reason can outlast the first deadline.
	_ = conn.SetDeadline(time.Now().Add(holderIOTimeout))
	_ = json.NewEncoder(conn).Encode(resp)
	if after != nil {
		after()
	}
}

// answer returns the response to req and, for stop, the action to run once
// the response is sent.
func (h *holderServer) answer(req holderRequest) (holderResponse, func()) {
	switch req.Op {
	case opPing:
		return holderResponse{
			Version: HolderProtocolVersion, Ops: h.ops, Pid: h.proc.Pid,
			HolderPid: os.Getpid(), HolderStart: h.holderStart, ChildStart: h.childStart,
		}, nil
	case opStatus:
		// The pid file's last status outlives claude, and the holder keeps
		// answering while it flushes, so an exit must not read as idle.
		select {
		case <-h.exited:
			// Error too, so an older client still fails the call.
			exited := &ClaudeExitedError{Code: h.exitCode}
			return holderResponse{Error: exited.Error(), Exited: &exited.Code}, nil
		default:
		}
		if h.pid == nil {
			cur := newStreamStatus(h.watcher.Status(), h.watcher.ConversationID(), h.name.get(), h.ready())
			turn := 0
			if tw, ok := h.watcher.(harness.TurnWatcher); ok {
				turn = tw.Turns()
			}
			return holderResponse{Watched: &cur, Turn: turn, PersonInputs: h.personInputs.Load()}, nil
		}
		claude, turn := h.pid.PidState()
		message, at, limited := h.pid.RateLimitMessage()
		return holderResponse{
			Claude: claude, Turn: turn, Program: h.pid.ProgramState(),
			RateLimited: limited, RateLimitMessage: message, RateLimitAt: at,
			PersonInputs: h.personInputs.Load(),
		}, nil
	case opScreen:
		return holderResponse{Screen: h.scr.Rows(), Scrollback: h.scr.ScrollbackTail(req.Scrollback)}, nil
	case opKeys:
		if h.denying.Load() {
			return holderResponse{Error: denyBusyMessage}, nil
		}
		if _, err := h.ptmx.Write([]byte(req.Keys)); err != nil {
			return holderResponse{Error: err.Error()}, nil
		}
		h.frames.gxKeyed()
		return holderResponse{}, nil
	case opStop:
		return holderResponse{}, h.stop
	}
	if req.Op == OpScreenStyled && slices.Contains(h.ops, OpScreenStyled) {
		if h.readHook != nil {
			if err := h.readHook(h.frames); err != nil {
				return holderResponse{Error: err.Error()}, nil
			}
		}
		state := h.frames.readState()
		return holderResponse{Screen: h.scr.StyledRows(), Read: &state}, nil
	}
	if req.Op == OpComposerSeen && slices.Contains(h.ops, OpComposerSeen) {
		return holderResponse{ComposerSeen: h.composer.seen()}, nil
	}
	if req.Op == OpPaste && slices.Contains(h.ops, OpPaste) {
		if h.denying.Load() {
			return holderResponse{Error: denyBusyMessage}, nil
		}
		if _, err := h.ptmx.Write(h.pasted(req.Keys)); err != nil {
			return holderResponse{Error: err.Error()}, nil
		}
		h.frames.gxKeyed()
		return holderResponse{}, nil
	}
	if req.Op == OpBatchBegin && slices.Contains(h.ops, OpBatchBegin) {
		h.frames.beginBatch()
		return holderResponse{}, nil
	}
	if req.Op == OpBatchEnd && slices.Contains(h.ops, OpBatchEnd) {
		if err := h.frames.endBatch(); err != nil {
			return holderResponse{Error: err.Error()}, nil
		}
		return holderResponse{}, nil
	}
	if req.Op == OpPersonKeys && slices.Contains(h.ops, OpPersonKeys) {
		if h.denying.Load() {
			return holderResponse{Error: denyBusyMessage}, nil
		}
		data := []byte(req.Keys)
		if req.Paste {
			data = h.pasted(req.Keys)
		}
		// Counted before the write, so the count never lags what the child read.
		h.personInputs.Add(1)
		if _, err := h.ptmx.Write(data); err != nil {
			return holderResponse{Error: err.Error()}, nil
		}
		h.frames.gxKeyed()
		h.inputs.notify()
		return holderResponse{}, nil
	}
	if req.Op == OpDenyReason && slices.Contains(h.ops, OpDenyReason) {
		if err := h.denyReason(req.Reason); err != nil {
			return holderResponse{Error: err.Error()}, nil
		}
		return holderResponse{}, nil
	}
	return holderResponse{Error: fmt.Sprintf("unsupported op %q", req.Op)}, nil
}

// denyReason holds the served status at the prompt's blocked status until
// claude has taken the reason, so a status reader never sees the idle gap
// between Esc and the reason, nor the one before claude starts on it.
func (h *holderServer) denyReason(reason string) error {
	if h.pid == nil {
		return errors.New("deny-reason needs claude's pid status")
	}
	// A second deny-reason would press its own Esc into the first one's step.
	if !h.denyStep.CompareAndSwap(false, true) {
		return ErrHolderDenyBusy
	}
	defer h.denyStep.Store(false)
	h.pid.Hold()
	defer h.pid.Release()
	// Attach input waits for the step's bytes; terminal replies do not.
	h.scr.HoldInput()
	h.denying.Store(true)
	defer func() {
		h.denying.Store(false)
		h.scr.ReleaseInput()
	}()
	if _, err := h.ptmx.Write([]byte("\x1b")); err != nil {
		return err
	}
	typedAt, ok := h.pid.WaitLive(holderDenyTimeout, func(s harness.PidStatus, _ int) bool { return s.Status == harness.ClaudeIdle })
	if !ok {
		return errors.New("claude did not go idle after Esc")
	}
	// Esc can leave vim mode in NORMAL, where the reason would run as commands.
	ready := claudeTyping.ReadyToType(harness.TypingIO{
		Rows:     func() ([]string, error) { return h.scr.StyledRows(), nil },
		SendKeys: func(keys string) error { _, err := h.ptmx.Write([]byte(keys)); return err },
		Session:  h.session,
		Log:      h.log,
		Caller:   "deny-reason",
	})
	if !ready {
		return errors.New("claude input not ready to type the reason")
	}
	typed := []byte(reason)
	if len(reason) > typedTextMax {
		typed = h.pasted(reason)
	}
	if _, err := h.ptmx.Write(typed); err != nil {
		return err
	}
	// Enter apart from the text, so claude reads it as a submit rather than
	// part of a paste.
	if _, err := h.ptmx.Write([]byte("\r")); err != nil {
		return err
	}
	if _, ok := h.pid.WaitLive(holderDenyTimeout, func(_ harness.PidStatus, turn int) bool { return turn > typedAt }); !ok {
		return errors.New("claude did not take the reason")
	}
	return nil
}

// pasted is text as the child reads a paste of it: bracketed when the child
// turned bracketed paste on.
func (h *holderServer) pasted(text string) []byte {
	if !h.scr.BracketedPaste() {
		return []byte(text)
	}
	return []byte(ansi.BracketedPasteStart + text + ansi.BracketedPasteEnd)
}

// watch streams the Watch's status until the holder finishes, then the exit.
// The status op is frozen, so this is its push-based successor.
func (h *holderServer) watch(conn net.Conn) {
	if h.startStream() {
		defer h.streams.Done()
	}
	_ = conn.SetDeadline(time.Time{})
	// The client sends nothing more; its reads end when it hangs up.
	gone := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, conn)
		close(gone)
	}()
	send := func(typ StreamType, v any) error {
		_ = conn.SetWriteDeadline(time.Now().Add(holderIOTimeout))
		return writeStreamMessage(conn, typ, v)
	}
	inputs := h.inputs.subscribe()
	defer h.inputs.unsubscribe(inputs)
	// Subscribed before the first read, so no change slips in between.
	changes := h.changes.subscribe()
	defer h.changes.unsubscribe(changes)
	var last *streamStatus
	for {
		cur := newStreamStatus(h.watcher.Status(), h.watcher.ConversationID(), h.name.get(), h.ready())
		// Read only while blocked, so a working session's output is not parsed.
		if cur.State == harness.Blocked {
			cur.Dialog = dialogSignal(h.scr.Rows())
		}
		if mw, ok := h.watcher.(harness.MissedTurnWatcher); ok {
			cur.MissedTurns = mw.MissedTurns()
		}
		if last == nil || cur != *last {
			if send(StreamStatus, cur) != nil {
				return
			}
			last = &cur
		}
		select {
		case <-h.finished:
			_ = send(StreamExit, streamExit{Code: h.exitCode})
			return
		case <-gone:
			return
		case <-inputs:
			if send(StreamInput, struct{}{}) != nil {
				return
			}
		case <-changes:
		}
	}
}

// signalHub wakes every subscriber without blocking; signals a subscriber
// has not taken yet collapse into one. The zero value is ready to use.
type signalHub struct {
	mu   sync.Mutex
	subs map[chan struct{}]struct{}
}

func (s *signalHub) subscribe() chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.subs == nil {
		s.subs = map[chan struct{}]struct{}{}
	}
	ch := make(chan struct{}, 1)
	s.subs[ch] = struct{}{}
	return ch
}

func (s *signalHub) unsubscribe(ch chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.subs, ch)
}

func (s *signalHub) notify() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for ch := range s.subs {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// Write notifies on each write, so the hub can follow the pty's output.
func (s *signalHub) Write(p []byte) (int, error) {
	s.notify()
	return len(p), nil
}

// startStream counts a new stream unless the holder is finishing, when the
// stream sends its exit at once and finish need not wait for it.
func (h *holderServer) startStream() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.finishing {
		return false
	}
	h.streams.Add(1)
	return true
}

// finish queues the last output's frame, tells the streams the exit is saved
// and waits for them to send it.
func (h *holderServer) finish() {
	h.frames.flush()
	h.mu.Lock()
	h.finishing = true
	h.mu.Unlock()
	close(h.finished)
	h.streams.Wait()
}

// stop ends the child's whole session; the holder exits once the child does.
func (h *holderServer) stop() {
	pgid := -h.proc.Pid
	_ = syscall.Kill(pgid, syscall.SIGTERM)
	select {
	case <-h.exited:
	case <-time.After(HolderStopGrace):
		_ = syscall.Kill(pgid, syscall.SIGKILL)
	}
}

// HolderClient talks to a live holder over holder.sock.
type HolderClient struct {
	sock    string
	version int
	ops     []string
	pid     int

	holderPid               int
	holderStart, childStart int64
}

// DialHolder pings the holder serving dir's holder.sock.
func DialHolder(dir string) (*HolderClient, error) {
	c := &HolderClient{sock: SocketPath(dir)}
	resp, err := c.call(holderRequest{Op: opPing})
	if err != nil {
		return nil, err
	}
	c.version, c.ops, c.pid = resp.Version, resp.Ops, resp.Pid
	c.holderPid, c.holderStart, c.childStart = resp.HolderPid, resp.HolderStart, resp.ChildStart
	return c, nil
}

// Version is the protocol version the holder reported.
func (c *HolderClient) Version() int { return c.version }

// ChildPID is the pid of the agent the holder runs.
func (c *HolderClient) ChildPID() int { return c.pid }

// HolderPID is the holder's own pid, 0 when an older holder did not report it.
func (c *HolderClient) HolderPID() int { return c.holderPid }

// HolderStart is the holder's start time in Unix seconds. ok is false when an
// older holder did not report it or the holder could not read it.
func (c *HolderClient) HolderStart() (start int64, ok bool) { return c.holderStart, c.holderStart != 0 }

// ChildStart is the agent's start time in Unix seconds, with the same ok rule
// as HolderStart.
func (c *HolderClient) ChildStart() (start int64, ok bool) { return c.childStart, c.childStart != 0 }

// Supports reports whether the holder serves the optional op. Callers check
// it before an optional op and fall back to the core ops, or refuse just that
// action, when an older holder lacks it.
func (c *HolderClient) Supports(op string) bool { return slices.Contains(c.ops, op) }

// Status returns claude's last pid file status, nil before the file first
// appears, and the number of status changes the holder has seen.
func (c *HolderClient) Status() (*harness.PidStatus, int, error) {
	claude, turn, _, err := c.StatusWithProgram()
	return claude, turn, err
}

// StatusWithProgram is Status plus the OSC state from the same reply, so the
// two never come from different moments.
func (c *HolderClient) StatusWithProgram() (*harness.PidStatus, int, string, error) {
	resp, err := c.StatusReply()
	return resp.Claude, resp.Turn, resp.Program, err
}

func (c *HolderClient) StatusReply() (holderResponse, error) {
	resp, err := c.call(holderRequest{Op: opStatus})
	if resp.Exited != nil {
		return holderResponse{}, &ClaudeExitedError{Code: *resp.Exited}
	}
	return resp, err
}

// WatchedStatus is what the watcher of a harness with no pid status file
// reports.
type WatchedStatus struct {
	Status         harness.Status
	ConversationID string
	Ready          harness.ReadySignal
}

// Watched is the watcher's status, nil from a holder that serves a pid status
// file instead.
func (c *HolderClient) Watched() (*WatchedStatus, error) {
	resp, err := c.StatusReply()
	return resp.WatchedView(), err
}

func (r holderResponse) WatchedView() *WatchedStatus {
	if r.Watched == nil {
		return nil
	}
	return &WatchedStatus{Status: r.Watched.status(), ConversationID: r.Watched.ConversationID, Ready: r.Watched.Ready}
}

// RateLimitMessage returns the message of the transcript's rate-limit API
// error and its timestamp, limited false when there is none. A holder without
// the fields reports not limited, or a zero at.
func (c *HolderClient) RateLimitMessage() (message string, at time.Time, limited bool, err error) {
	resp, err := c.call(holderRequest{Op: opStatus})
	return resp.RateLimitMessage, resp.RateLimitAt, resp.RateLimited, err
}

// ProgramState returns the last session-wide OSC 7501 state the holder
// stored. It is empty from a holder without OpTurnOSC.
func (c *HolderClient) ProgramState() (string, error) {
	resp, err := c.call(holderRequest{Op: opStatus})
	return resp.Program, err
}

// Screen returns the visible screen rows and up to the last scrollback rows
// that scrolled off it, oldest first.
func (c *HolderClient) Screen(scrollback int) (rows, scrolled []string, err error) {
	resp, err := c.call(holderRequest{Op: opScreen, Scrollback: scrollback})
	return resp.Screen, resp.Scrollback, err
}

// StyledScreen runs the optional screen-styled op; check Supports first. Rows
// carry their styling as SGR codes.
func (c *HolderClient) StyledScreen() ([]string, error) {
	rows, _, err := c.StyledScreenRead()
	return rows, err
}

// StyledScreenRead is StyledScreen with the sizes behind the read: Resized
// means the pty was resized and the child has not output since, so the rows
// are untrusted.
func (c *HolderClient) StyledScreenRead() ([]string, ReadState, error) {
	resp, err := c.call(holderRequest{Op: OpScreenStyled})
	var state ReadState
	if resp.Read != nil {
		state = *resp.Read
	}
	return resp.Screen, state, err
}

// ComposerSeen runs the optional composer-seen op. known is false for a
// holder without the op, which reads as unknown, never as not seen.
func (c *HolderClient) ComposerSeen() (seen, known bool, err error) {
	if !c.Supports(OpComposerSeen) {
		return false, false, nil
	}
	resp, err := c.call(holderRequest{Op: OpComposerSeen})
	if err != nil {
		return false, false, err
	}
	return resp.ComposerSeen, true, nil
}

// BatchBegin and BatchEnd run the optional batch ops; a holder without them
// does nothing, so older holders keep working.
func (c *HolderClient) BatchBegin() error {
	if !c.Supports(OpBatchBegin) {
		return nil
	}
	_, err := c.call(holderRequest{Op: OpBatchBegin})
	return err
}

func (c *HolderClient) BatchEnd() error {
	if !c.Supports(OpBatchEnd) {
		return nil
	}
	_, err := c.call(holderRequest{Op: OpBatchEnd})
	return err
}

// Batch runs fn with gx owning the input, and always ends the batch.
func (c *HolderClient) Batch(fn func() error) error {
	if err := c.BatchBegin(); err != nil {
		return err
	}
	return errors.Join(fn(), c.BatchEnd())
}

// PersonInputs is how many times a person sent input. known is false for a
// holder that does not count, which is never read as zero.
func (c *HolderClient) PersonInputs() (count int64, known bool, err error) {
	if !c.Supports(OpPersonCount) {
		return 0, false, nil
	}
	resp, err := c.StatusReply()
	return resp.PersonInputs, err == nil, err
}

// SendKeys writes keys to the child's terminal as typed input.
func (c *HolderClient) SendKeys(keys string) error {
	_, err := c.call(holderRequest{Op: opKeys, Keys: keys})
	return err
}

// Paste runs the optional paste op; check Supports first.
func (c *HolderClient) Paste(text string) error {
	_, err := c.call(holderRequest{Op: OpPaste, Keys: text})
	return err
}

// TypeText writes text to the child's input box. Text over typedTextMax goes
// as a paste when the holder serves it, so the child reads all of it; an
// older holder gets plain keys. To claude, a paste that starts with a
// "/command" has the command typed as keys: claude reads a pasted one as plain
// text and runs no skill.
func (c *HolderClient) TypeText(text string) error { return c.TypeTextBy(text, false) }

// TypeTextBy is TypeText, going by paste whatever the length when paste is
// set (a harness whose newline typed as a key would submit).
func (c *HolderClient) TypeTextBy(text string, paste bool) error {
	return c.typeText(text, paste, c.SendKeys, c.Paste)
}

// SendPersonKeys is SendKeys that counts as a person's input: watchers get
// StreamInput. A holder without OpPersonKeys gets plain keys.
func (c *HolderClient) SendPersonKeys(keys string) error {
	if !c.Supports(OpPersonKeys) {
		return c.SendKeys(keys)
	}
	_, err := c.call(holderRequest{Op: OpPersonKeys, Keys: keys})
	return err
}

// TypePersonTextBy is TypeTextBy that counts as a person's input.
func (c *HolderClient) TypePersonTextBy(text string, paste bool) error {
	if !c.Supports(OpPersonKeys) {
		return c.TypeTextBy(text, paste)
	}
	return c.typeText(text, paste, c.SendPersonKeys, func(t string) error {
		_, err := c.call(holderRequest{Op: OpPersonKeys, Keys: t, Paste: true})
		return err
	})
}

func (c *HolderClient) typeText(text string, paste bool, keys, pasteText func(string) error) error {
	if (paste || len(text) > typedTextMax) && c.Supports(OpPaste) {
		if head := commandHead.FindString(text); head != "" && c.runsClaude() {
			// A line break typed as a key would submit, so it stays in the paste.
			head = strings.TrimSuffix(head, "\n")
			// Plain keys even for a person: the paste counts the one input.
			if err := c.SendKeys(head); err != nil {
				return err
			}
			text = text[len(head):]
		}
		if err := pasteText(text); err != nil {
			return err
		}
		time.Sleep(pasteSettle)
		return nil
	}
	return keys(text)
}

// commandHead is a leading "/command" and the blank after it. A path such as
// /Users/me/file does not match.
var commandHead = regexp.MustCompile(`^/[\w:-]+[ \n]`)

// runsClaude reports whether the child is claude: the holder reports a watched
// status only for a harness with no pid status file, such as Codex.
func (c *HolderClient) runsClaude() bool {
	watched, err := c.Watched()
	return err == nil && watched == nil
}

// Stop ends the child; the holder then records its exit and exits.
func (c *HolderClient) Stop() error {
	_, err := c.call(holderRequest{Op: opStop})
	return err
}

// DenyWithReason runs the optional deny-reason op; check Supports first.
func (c *HolderClient) DenyWithReason(reason string) error {
	_, err := c.callWithin(holderRequest{Op: OpDenyReason, Reason: reason}, holderIOTimeout+2*holderDenyTimeout)
	return err
}

// Watch opens the optional watch stream; check Supports first.
func (c *HolderClient) Watch() (*HolderWatch, error) {
	conn, err := c.openStream(OpWatch)
	if err != nil {
		return nil, err
	}
	return &HolderWatch{conn: conn}, nil
}

// openStream sends the request for a streaming op and hands back the
// connection the stream runs on.
func (c *HolderClient) openStream(op string) (net.Conn, error) {
	conn, err := net.DialTimeout("unix", c.sock, holderIOTimeout)
	if err != nil {
		return nil, err
	}
	_ = conn.SetWriteDeadline(time.Now().Add(holderIOTimeout))
	if err := json.NewEncoder(conn).Encode(holderRequest{Op: op}); err != nil {
		_ = conn.Close()
		return nil, err
	}
	_ = conn.SetWriteDeadline(time.Time{})
	return conn, nil
}

// HolderWatch is a live watch stream.
type HolderWatch struct {
	conn net.Conn
}

// WatchMessage is one message off a watch stream. Status, ConversationID and
// DisplayName are set for StreamStatus, ExitCode for StreamExit.
type WatchMessage struct {
	Type           StreamType
	Status         harness.Status
	ConversationID string
	// DisplayName is "" until the child sets one.
	DisplayName string
	// Ready is "" until the harness reports its input ready.
	Ready harness.ReadySignal
	// Dialog identifies the dialog on a blocked session's screen, "" with none
	// and from a holder that does not report it.
	Dialog string
	// MissedTurns counts turns the watcher saw only as a moved stamp, 0 from a
	// holder that does not report it.
	MissedTurns int
	ExitCode    int
}

// Next blocks for the next message, skipping types it does not know. An
// error before a StreamExit means the holder died.
func (w *HolderWatch) Next() (WatchMessage, error) {
	for {
		typ, payload, err := readStreamMessage(w.conn)
		if err != nil {
			return WatchMessage{}, err
		}
		switch typ {
		case StreamStatus:
			var s streamStatus
			if err := json.Unmarshal(payload, &s); err != nil {
				return WatchMessage{}, err
			}
			return WatchMessage{Type: typ, Status: s.status(), ConversationID: s.ConversationID, DisplayName: s.DisplayName, Ready: s.Ready, Dialog: s.Dialog, MissedTurns: s.MissedTurns}, nil
		case StreamExit:
			var e streamExit
			if err := json.Unmarshal(payload, &e); err != nil {
				return WatchMessage{}, err
			}
			return WatchMessage{Type: typ, ExitCode: e.Code}, nil
		case StreamInput:
			return WatchMessage{Type: typ}, nil
		}
	}
}

func (w *HolderWatch) Close() error { return w.conn.Close() }

func (c *HolderClient) call(req holderRequest) (holderResponse, error) {
	return c.callWithin(req, holderIOTimeout)
}

// ErrHolderUnreachable is a dial that timed out on every try: the holder may
// be alive but slow, so unlike a refused or missing socket it is not proof
// the holder is dead.
var ErrHolderUnreachable = errors.New("holder unreachable")

// UnreachableStatusDialsEnv makes the first n status calls of this process
// fail as a holder that does not answer its dial, then work: the fixture's
// slow-holder knob. A real timeout would cost three retries of holderIOTimeout
// per call.
const UnreachableStatusDialsEnv = "GX_HOLDER_UNREACHABLE_STATUS_DIALS"

var (
	unreachableStatusDials atomic.Int64
	unreachableArmed       atomic.Bool
)

// ArmUnreachableStatusDials starts the env knob's count. The launch makes its
// own status calls and must not spend the drops, so the run arms the knob when
// it starts waiting for the finish.
func ArmUnreachableStatusDials() { unreachableArmed.Store(true) }

// statusDialDropped reports whether this status call is one of the first n the
// env asks to fail, counting from the arming.
func statusDialDropped(op string) bool {
	if op != opStatus || !unreachableArmed.Load() {
		return false
	}
	n, err := strconv.Atoi(os.Getenv(UnreachableStatusDialsEnv))
	return err == nil && unreachableStatusDials.Add(1) <= int64(n)
}

var (
	dialAttempts = 3
	dialBackoff  = 500 * time.Millisecond
	// holderDial is a variable so a test can delay or fail the dial.
	holderDial = net.DialTimeout
)

// dial retries only timeouts; a refused or missing socket fails at once.
func (c *HolderClient) dial() (net.Conn, error) {
	var err error
	for i := range dialAttempts {
		if i > 0 {
			time.Sleep(dialBackoff * time.Duration(i))
		}
		var conn net.Conn
		conn, err = holderDial("unix", c.sock, holderIOTimeout)
		if err == nil {
			return conn, nil
		}
		var ne net.Error
		if !errors.As(err, &ne) || !ne.Timeout() {
			return nil, err
		}
	}
	return nil, fmt.Errorf("%w: %w", ErrHolderUnreachable, err)
}

func (c *HolderClient) callWithin(req holderRequest, timeout time.Duration) (holderResponse, error) {
	var resp holderResponse
	if statusDialDropped(req.Op) {
		return resp, fmt.Errorf("%w: dropped by %s", ErrHolderUnreachable, UnreachableStatusDialsEnv)
	}
	conn, err := c.dial()
	if err != nil {
		return resp, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return resp, err
	}
	if err := json.NewDecoder(conn).Decode(&resp); err != nil {
		return resp, fmt.Errorf("holder %s: %w", req.Op, err)
	}
	if resp.Error == denyBusyMessage {
		return resp, fmt.Errorf("holder %s: %w", req.Op, ErrHolderDenyBusy)
	}
	if resp.Error != "" {
		return resp, errors.New("holder " + req.Op + ": " + resp.Error)
	}
	return resp, nil
}
