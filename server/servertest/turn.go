package servertest

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/transcript"
)

// Turn is one agent turn: the `agent prompt` the server sent to a launched agent.
type Turn struct {
	Address string // the ticket the skill prompt names
	Cwd     string // the worktree the agent's tab was opened in
	Text    string // the whole prompt, notes included

	control   turnControl
	h         *ptyHooks
	sessionID string // the agent's conversation id
	// status reads the agent's state from its runner.
	status func() (agentrunner.Status, error)
}

// newTurn builds the Turn for an `agent prompt` whose text names the ticket as
// its first argument.
func newTurn(h *ptyHooks, text, cwd, sessionID string) *Turn {
	_, rest, _ := strings.Cut(text, " ")
	addr, _, _ := strings.Cut(rest, "\n")
	addr = strings.TrimPrefix(addr, "--ticket ") // gx-merge's form
	return &Turn{Address: addr, Cwd: cwd, Text: text, h: h, sessionID: sessionID}
}

// turnControl is what a hook asked of the turn besides ending it. The harness
// applies it to the TUI fake once the prompt is in, since the hook runs before
// the prompt reaches the fake.
type turnControl struct {
	// busy keeps the turn open past the prompt instead of ending it at once.
	busy bool
	// after is sent once the prompt is in.
	after *agentfake.Control
	// held is set by Hold, whose release waits for the prompt.
	held *heldPrompt
}

// heldPrompt is a held turn's prompt: done closes once it started or failed (err).
type heldPrompt struct {
	done chan struct{}
	err  error
}

func (p *heldPrompt) settle(err error) {
	p.err = err
	close(p.done)
}

// heldPromptWait bounds how long a release waits for its turn's prompt.
const heldPromptWait = 30 * time.Second

// Stall makes the turn start and never end: the run stays working.
func (t *Turn) Stall() { t.control = turnControl{busy: true} }

// Block makes the agent wait on a permission prompt for reason.
func (t *Turn) Block(reason string) {
	t.control = turnControl{busy: true, after: &agentfake.Control{
		Action: agentfake.ActionBlock, Dialog: agentfake.BashPermissionDialog(reason),
	}}
}

// Exit makes the agent process exit with code, ending the session.
func (t *Turn) Exit(code int) {
	t.control = turnControl{busy: true, after: &agentfake.Control{Action: agentfake.ActionExit, Code: code}}
}

// Hold keeps the turn open until the returned release is called, which ends
// it. The prompt goes in only after the hook returns and release waits for it,
// so the hook must not call release itself.
func (t *Turn) Hold() (release func()) {
	held := &heldPrompt{done: make(chan struct{})}
	t.control = turnControl{busy: true, held: held}
	return func() {
		select {
		case <-held.done:
		case <-time.After(heldPromptWait):
			t.h.tb.Errorf("servertest: release the held turn: its prompt is not in after %s", heldPromptWait)
			return
		}
		if held.err != nil {
			t.h.tb.Errorf("servertest: release the held turn: its prompt failed: %v", held.err)
			return
		}
		err := agentfake.SendTUIControl(t.h.getenv("HOME"), t.sessionID, agentfake.Control{Action: agentfake.ActionFinish})
		if err != nil {
			t.h.tb.Errorf("servertest: release the held turn: %v", err)
		}
	}
}

// WaitWorking waits until the fake's pid file says busy, then for the runner to
// report working: the runner alone says working while claude starts, then idle.
// For a Claude turn that stays open (Stall, Block or Hold); not for the hook.
func (t *Turn) WaitWorking() error {
	if err := waitTUIBusy(t.h, t.sessionID); err != nil {
		return err
	}
	if Poll(heldPromptWait, func() bool {
		st, err := t.status()
		return err == nil && st.State == agentrunner.StateWorking
	}) {
		return nil
	}
	return fmt.Errorf("session %s did not turn working within %s", t.sessionID, heldPromptWait)
}

// waitTUIBusy waits for the TUI fake running sessionID to report, in its pid
// status file, that it started a turn.
func waitTUIBusy(h *ptyHooks, sessionID string) error {
	pattern := filepath.Join(h.getenv("CLAUDE_CONFIG_DIR"), "sessions", "*.json")
	if Poll(heldPromptWait, func() bool {
		files, _ := filepath.Glob(pattern)
		return slices.ContainsFunc(files, func(path string) bool {
			var pf agentfake.PidFile
			body, err := os.ReadFile(path)
			return err == nil && json.Unmarshal(body, &pf) == nil &&
				pf.SessionID == sessionID && pf.Status == agentfake.StatusBusy
		})
	}) {
		return nil
	}
	return fmt.Errorf("session %s did not turn busy within %s", sessionID, heldPromptWait)
}

// Transcript appends an assistant line saying text to the agent's conversation
// transcript, where the server reads the agent's last words.
func (t *Turn) Transcript(text string) { t.TranscriptWithTokens(text, 0) }

// TranscriptWithTokens is Transcript on a reply that read inputTokens of
// context; zero leaves the usage out.
func (t *Turn) TranscriptWithTokens(text string, inputTokens int) {
	// An implement launch expects sonnet, so the model guard lets this reply pass.
	t.TranscriptOnModel(text, "claude-sonnet-5-5", inputTokens)
}

// TranscriptOnModel is TranscriptWithTokens on a reply from model, which is
// left out along with the usage.
func (t *Turn) TranscriptOnModel(text, model string, inputTokens int) {
	now := time.Now().UTC()
	message := map[string]any{
		"role":    "assistant",
		"content": []map[string]any{{"type": "text", "text": text}},
	}
	if inputTokens > 0 {
		message["model"] = model
		message["usage"] = map[string]any{"input_tokens": inputTokens}
	}
	line, _ := json.Marshal(map[string]any{
		"type": "assistant",
		// The chat read keys messages on uuid and orders them by timestamp.
		"uuid":      fmt.Sprintf("turn-%d", now.UnixNano()),
		"timestamp": now.Format(time.RFC3339Nano),
		"message":   message,
	})
	// Recovery looks under HOME, the chat read under CLAUDE_CONFIG_DIR.
	for _, path := range []string{
		transcript.PathIn(t.h.getenv("HOME"), t.Cwd, t.sessionID),
		filepath.Join(t.h.getenv("CLAUDE_CONFIG_DIR"), "projects", transcript.Slugify(t.Cwd), t.sessionID+".jsonl"),
	} {
		if err := appendLine(path, append(line, '\n')); err != nil {
			t.h.tb.Errorf("servertest: write the transcript: %v", err)
		}
	}
}

func appendLine(path string, line []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(line)
	return errors.Join(err, f.Close())
}

// ptyHooks is what the PTY runner's wrapper and its turns share with the
// harness. It outlives a Restart, which builds fresh runners over it.
type ptyHooks struct {
	// tb reports a failure from a goroutine that is not the test's.
	tb testing.TB
	// env is the server's Config.Env.
	env []string
	// turn is the OnTurn hook run on a prompt.
	turn atomic.Pointer[func(*Turn)]
	// failStart, stops and stopGate back FailNextStart, Stops and BlockStops.
	failStart atomic.Pointer[error]
	// failPrompts and failPromptErr back FailNextPrompts.
	failPrompts   atomic.Int32
	failPromptErr atomic.Pointer[error]
	stops         atomic.Int32
	stopGate      atomic.Pointer[chan struct{}]

	startsMu sync.Mutex
	starts   []AgentStart
}

func (p *ptyHooks) getenv(key string) string { return harness.LookupEnv(p.env, key) }

// ptyOnly reports whether the harness runs on PTY; otherwise it fails the test
// naming hook.
func (h *Harness) ptyOnly(hook string) bool {
	if h.pty == nil {
		h.tb.Errorf("servertest: Harness.%s is not supported here; it needs the PTY runner", hook)
	}
	return h.pty != nil
}

// FailNextStart makes the next agent start fail with err, so the launch fails
// the way a runner start error does. PTY only.
func (h *Harness) FailNextStart(err error) {
	if h.ptyOnly("FailNextStart") {
		h.pty.failStart.Store(&err)
	}
}

// FailNextPrompts makes the next n plain prompts (not launch prompts, such as
// the stall nudge) fail with err before anything is typed. PTY only.
func (h *Harness) FailNextPrompts(n int, err error) {
	if h.ptyOnly("FailNextPrompts") {
		h.pty.failPromptErr.Store(&err)
		h.pty.failPrompts.Store(int32(n))
	}
}

// takeFailedPrompt reports the error the next plain prompt fails with, if any.
func (h *ptyHooks) takeFailedPrompt() error {
	for {
		n := h.failPrompts.Load()
		if n <= 0 {
			return nil
		}
		if h.failPrompts.CompareAndSwap(n, n-1) {
			return *h.failPromptErr.Load()
		}
	}
}

// Stops is how many times the server stopped an agent. PTY only.
func (h *Harness) Stops() int {
	if !h.ptyOnly("Stops") {
		return 0
	}
	return int(h.pty.stops.Load())
}

// BlockStops holds every agent stop, after it is counted, until release is
// called. The test's end releases it too. PTY only.
func (h *Harness) BlockStops() (release func()) {
	if !h.ptyOnly("BlockStops") {
		return func() {}
	}
	gate := make(chan struct{})
	h.pty.stopGate.Store(&gate)
	var once sync.Once
	release = func() { once.Do(func() { close(gate) }) }
	h.tb.Cleanup(release)
	return release
}

// AgentStart is one agent launch the server made.
type AgentStart struct {
	Label string // the agent's name, e.g. epic-a-iter-01
	Cwd   string // the worktree the agent started in
	Kind  string // the agent kind, e.g. claude
}

// Starts is every agent launch so far, in order; none off the PTY runner.
func (h *Harness) Starts() []AgentStart {
	if h.pty == nil {
		return nil
	}
	h.pty.startsMu.Lock()
	defer h.pty.startsMu.Unlock()
	return slices.Clone(h.pty.starts)
}

func (h *ptyHooks) recordStart(s AgentStart) {
	h.startsMu.Lock()
	defer h.startsMu.Unlock()
	h.starts = append(h.starts, s)
}

// OnTurn runs agent for every turn (e.g. a commit in t.Cwd). The agent is idle
// again when the hook returns.
func (h *Harness) OnTurn(agent func(t *Turn)) {
	if h.pty != nil {
		h.pty.turn.Store(&agent)
		return
	}
	// A test on its own runner never launches through PTY, so the hook would
	// never run and the test could pass without its script.
	h.tb.Errorf("servertest: Harness.OnTurn needs the PTY runner")
}

// RegisterTurn makes the harness's agents take no-op turns and returns what the
// server launched: the starts, the prompt texts and the cwd of the latest start.
func RegisterTurn(h *Harness) (starts func() []AgentStart, prompts func() []string, cwd func() string) {
	var mu sync.Mutex
	var texts []string
	h.OnTurn(func(turn *Turn) {
		mu.Lock()
		defer mu.Unlock()
		texts = append(texts, turn.Text)
	})
	prompts = func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(texts)
	}
	cwd = func() string {
		if all := h.Starts(); len(all) > 0 {
			return all[len(all)-1].Cwd
		}
		return ""
	}
	return h.Starts, prompts, cwd
}
