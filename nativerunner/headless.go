package nativerunner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/agentrunner/deliver"
	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner/proctable"
	"github.com/elentok/gx/proccap"
)

// runnerName is the Runner value recorded in meta.json.
const runnerName = string(agentrunner.ChoiceHeadless)

// Headless agent directory layout, shared with reattach.
const (
	StdinFile = "stdin"
	OutFile   = "out.jsonl"
	ErrFile   = "stderr.log"
)

// Headless runs claude as `claude -p` speaking stream-json, detached in its
// own session so it outlives the server.
type Headless struct {
	// Root holds one agent directory per label.
	Root string
	// Claude is the claude executable; defaults to "claude" on PATH.
	Claude string
	// PollInterval is how often out.jsonl is checked for new events.
	PollInterval time.Duration
	// StopGrace is how long Stop waits after SIGTERM before SIGKILL.
	StopGrace time.Duration
	// InterruptGrace is how long Stop lets a working agent wind down after an
	// interrupt before it sends SIGTERM.
	InterruptGrace time.Duration
	// PromptTimeout is how long Prompt waits for claude to start the turn.
	PromptTimeout time.Duration
	// Procs checks agent liveness on reattach; defaults to ps.
	Procs proctable.ProcessTable
	// N is the configured runner wait; zero means agentrunner.DefaultN.
	N time.Duration
	// ProcCap is read at each launch: claude's process tree may grow its
	// headroom above the process count at that moment. The zero value means no cap.
	ProcCap proccap.Source

	// log receives the reason a launch goes uncapped (see SetLog); read it
	// through logger.
	log atomic.Pointer[slog.Logger]

	mu       sync.Mutex
	sessions map[string]*headlessSession
	// starting holds labels whose Start is still launching.
	starting map[string]struct{}
}

var _ agentrunner.Runner = (*Headless)(nil)

// WaitN is N, the configured runner wait.
func (h *Headless) WaitN() time.Duration {
	if h.N <= 0 {
		return agentrunner.DefaultN
	}
	return h.N
}

type headlessSession struct {
	session agentrunner.Session
	epic    string
	// pid leads claude's process group (setsid).
	pid      int
	pidStart string
	// stdin is the FIFO's write end. The server is its only writer;
	// writeMu keeps a large prompt and an interrupt from interleaving.
	stdin   *os.File
	writeMu sync.Mutex
	exited  chan struct{}
	tailed  chan struct{}
	// turnStartTimeout is the launch's StartOptions.TurnStartTimeout.
	turnStartTimeout time.Duration
	// Guarded by Headless.mu. changed is closed and replaced on every
	// update so Wait and Prompt can block on it.
	track   tracker
	changed chan struct{}
	stopped bool
}

func (h *Headless) Start(opts agentrunner.StartOptions) (agentrunner.Session, error) {
	if err := h.reserve(opts.Label); err != nil {
		return agentrunner.Session{}, err
	}
	// The label stays reserved until the session is in h.sessions or the
	// launch failed, so the slow steps below run without holding h.mu.
	defer h.release(opts.Label)

	dir := filepath.Join(h.Root, opts.Label)
	sessionID := opts.ResumeSessionID
	if sessionID == "" {
		var err error
		if sessionID, err = NewUUID(); err != nil {
			return agentrunner.Session{}, err
		}
	}
	files, err := openAgentFiles(dir)
	if err != nil {
		return agentrunner.Session{}, err
	}
	defer files.closeOutputs()
	launched := false
	defer func() {
		if !launched {
			files.stdin.Close()
		}
	}()

	// Only events claude writes from now on belong to this session.
	offset, err := lineBoundary(files.out)
	if err != nil {
		return agentrunner.Session{}, err
	}
	cmd, err := h.spawn(opts, sessionID, files)
	if err != nil {
		return agentrunner.Session{}, err
	}
	pid := cmd.Process.Pid
	meta := Meta{Runner: runnerName, PID: pid, SessionID: sessionID, Label: opts.Label, Epic: opts.Epic, Cwd: opts.Cwd, Offset: offset}
	if err := RecordLaunch(h.procs(), dir, &meta); err != nil {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		_ = cmd.Wait()
		return agentrunner.Session{}, err
	}
	launched = true

	// Input waits in the FIFO until claude reads it, so the agent can take a
	// prompt as soon as it is launched.
	ss := newSession(meta, files.stdin)
	ss.turnStartTimeout = opts.TurnStartTimeout
	go func() {
		_ = cmd.Wait()
		close(ss.exited)
	}()
	h.mu.Lock()
	h.follow(ss, filepath.Join(dir, OutFile), offset)
	h.mu.Unlock()
	return ss.session, nil
}

// reserve claims label for a Start in progress.
func (h *Headless) reserve(label string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	_, live := h.sessions[label]
	if _, starting := h.starting[label]; live || starting {
		return fmt.Errorf("%w: %s", agentrunner.ErrLabelTaken, label)
	}
	if h.starting == nil {
		h.starting = map[string]struct{}{}
	}
	h.starting[label] = struct{}{}
	return nil
}

func (h *Headless) release(label string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.starting, label)
}

// agentFiles are the open files of one agent directory.
type agentFiles struct {
	stdin, out, stderr *os.File
}

// closeOutputs closes the files claude inherited; the parent keeps only stdin.
func (f agentFiles) closeOutputs() {
	f.out.Close()
	f.stderr.Close()
}

// openAgentFiles prepares dir and opens the FIFO and log files. On error
// nothing is left open.
func openAgentFiles(dir string) (agentFiles, error) {
	var f agentFiles
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return f, err
	}
	fifo := filepath.Join(dir, StdinFile)
	if err := os.Remove(fifo); err != nil && !errors.Is(err, os.ErrNotExist) {
		return f, err
	}
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		return f, fmt.Errorf("mkfifo: %w", err)
	}
	ok := false
	defer func() {
		if ok {
			return
		}
		for _, c := range []*os.File{f.stdin, f.out, f.stderr} {
			if c != nil {
				c.Close()
			}
		}
		_ = os.Remove(fifo)
	}()
	var err error
	// Read-write so neither side blocks on open and claude never sees EOF
	// when the server exits.
	if f.stdin, err = os.OpenFile(fifo, os.O_RDWR, 0); err != nil {
		return f, err
	}
	if f.out, err = os.OpenFile(filepath.Join(dir, OutFile), os.O_RDWR|os.O_APPEND|os.O_CREATE, 0o644); err != nil {
		return f, err
	}
	if f.stderr, err = os.OpenFile(filepath.Join(dir, ErrFile), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644); err != nil {
		return f, err
	}
	ok = true
	return f, nil
}

// SetLog names the logger for uncapped launches. The server owns the logger and
// builds its runners before it exists, so it is set after, and is safe to call
// while the runner is in use.
func (h *Headless) SetLog(l *slog.Logger) { h.log.Store(l) }

// logger is the SetLog logger; nil, which logs nothing, until one is set.
func (h *Headless) logger() *slog.Logger { return h.log.Load() }

// spawn starts claude detached in its own session.
func (h *Headless) spawn(opts agentrunner.StartOptions, sessionID string, f agentFiles) (*exec.Cmd, error) {
	claude := h.Claude
	if claude == "" {
		claude = "claude"
	}
	// The two flags fail together. A conversation claude cannot find makes it
	// exit with no turn, which fails the launch prompt.
	sessionFlag := "--session-id"
	if opts.ResumeSessionID != "" {
		sessionFlag = "--resume"
	}
	env := withoutEnv(LaunchEnv(os.Environ(), opts.Env), opts.UnsetEnv)
	// A bare name is found on the launch PATH, never the server's.
	if !strings.Contains(claude, "/") {
		path, err := brief.LookPath(env, claude)
		if err != nil {
			return nil, fmt.Errorf("%s is not on PATH", claude)
		}
		claude = path
	}
	name, args := proccap.CappedCommand(h.ProcCap.Limit(h.logger()), claude, launchArgs(sessionFlag, sessionID, opts.Args, opts.OwnArgs))
	cmd := exec.Command(name, args...)
	cmd.Dir = opts.Cwd
	cmd.Env = env
	cmd.Stdin = f.stdin
	cmd.Stdout = f.out
	cmd.Stderr = f.stderr
	if err := StartDetached(cmd); err != nil {
		return nil, err
	}
	return cmd, nil
}

func newSession(meta Meta, stdin *os.File) *headlessSession {
	return &headlessSession{
		session:  agentrunner.Session{Label: meta.Label, ID: meta.Label, SessionID: meta.SessionID},
		epic:     meta.Epic,
		pid:      meta.PID,
		pidStart: meta.PIDStart,
		stdin:    stdin,
		exited:   make(chan struct{}),
		tailed:   make(chan struct{}),
		track:    tracker{sessionID: meta.SessionID},
		changed:  make(chan struct{}),
	}
}

// follow registers ss and starts folding out.jsonl from offset into it; the
// caller holds h.mu.
func (h *Headless) follow(ss *headlessSession, out string, offset int64) {
	go h.tail(ss, out, offset)
	if h.sessions == nil {
		h.sessions = map[string]*headlessSession{}
	}
	h.sessions[ss.session.Label] = ss
}

func (h *Headless) procs() proctable.ProcessTable { return proctable.OrPS(h.Procs) }

// lineBoundary returns the end of out, first ending a partial last line left
// by an earlier run so it can't merge with this session's first event.
func lineBoundary(out *os.File) (int64, error) {
	end, err := out.Seek(0, io.SeekEnd)
	if err != nil || end == 0 {
		return end, err
	}
	last := make([]byte, 1)
	if _, err := out.ReadAt(last, end-1); err != nil {
		return 0, err
	}
	if last[0] == '\n' {
		return end, nil
	}
	n, err := out.Write([]byte{'\n'})
	return end + int64(n), err
}

// launchArgs puts the flags that carry the stream-json session ahead of extra,
// and the loop's flags too unless extra is the whole launch (ownArgs).
func launchArgs(sessionFlag, sessionID string, extra []string, ownArgs bool) []string {
	args := []string{
		"-p",
		"--input-format", "stream-json",
		"--output-format", "stream-json",
		"--verbose",
		sessionFlag, sessionID,
	}
	// Headless runs claude itself, so the harness never adds its tool ban.
	if ownArgs {
		// No --permission-prompt-tool either: no person may be asked to allow a
		// tool the launch does not.
		return agentrunner.WithClaudeDisallowedTools(append(args, extra...))
	}
	args = append(args, "--permission-mode", "auto", "--permission-prompt-tool", "stdio")
	args = agentrunner.WithLoopDisallowedTools(append(args, extra...))
	return harness.WithGXSystemPrompt(agentrunner.WithClaudeDisallowedTools(args))
}

// tail follows out.jsonl from offset and folds each complete line into the
// session's status. Once claude has exited and the file is read to the end, the
// session is done.
func (h *Headless) tail(ss *headlessSession, path string, offset int64) {
	defer close(ss.tailed)
	f, err := os.Open(path)
	if err != nil {
		h.update(ss, func(t *tracker) { t.exited = true })
		return
	}
	defer f.Close()
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		h.update(ss, func(t *tracker) { t.exited = true })
		return
	}

	ticker := time.NewTicker(h.pollInterval())
	defer ticker.Stop()

	var pending []byte
	buf := make([]byte, 64*1024)
	readAll := func() {
		for {
			n, err := f.Read(buf)
			pending = append(pending, buf[:n]...)
			if n == 0 || err != nil {
				break
			}
		}
		for {
			i := bytes.IndexByte(pending, '\n')
			if i < 0 {
				return
			}
			line := pending[:i]
			pending = pending[i+1:]
			if e, ok := parseEvent(line); ok {
				h.update(ss, func(t *tracker) { t.apply(e) })
			}
		}
	}
	for {
		select {
		case <-ss.exited:
			readAll()
			h.update(ss, func(t *tracker) { t.exited = true })
			return
		case <-ticker.C:
			readAll()
		}
	}
}

func (h *Headless) pollInterval() time.Duration {
	if h.PollInterval <= 0 {
		return 100 * time.Millisecond
	}
	return h.PollInterval
}

func (h *Headless) update(ss *headlessSession, fn func(*tracker)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	fn(&ss.track)
	close(ss.changed)
	ss.changed = make(chan struct{})
}

// live returns the session s names; the caller holds h.mu.
func (h *Headless) live(s agentrunner.Session) (*headlessSession, error) {
	ss, ok := h.sessions[s.Label]
	if !ok || ss.session.ID != s.ID {
		return nil, fmt.Errorf("%w: %s", agentrunner.ErrNotFound, s.Label)
	}
	return ss, nil
}

// Prompt writes one user message to claude's stdin and returns once claude
// started a turn for it.
func (h *Headless) Prompt(s agentrunner.Session, text string) error {
	return h.prompt(s, text, false)
}

var _ agentrunner.LaunchPrompter = (*Headless)(nil)

// PromptLaunch is Prompt for a launch prompt, which must start a turn: a "/"
// command that leaves claude idle with no turn, or that claude rejects as
// unknown, is ErrNotDelivered. Headless never nudges, so onNudge is unused.
func (h *Headless) PromptLaunch(_ context.Context, s agentrunner.Session, text string, _ func(string)) error {
	return h.prompt(s, text, true)
}

func (h *Headless) prompt(s agentrunner.Session, text string, launch bool) error {
	h.mu.Lock()
	ss, err := h.live(s)
	h.mu.Unlock()
	if err != nil {
		return err
	}
	before, err := h.awaitNotBusy(ss)
	if err != nil {
		return err
	}
	uuid, err := NewUUID()
	if err != nil {
		return err
	}
	h.mu.Lock()
	unknown := ss.track.unknownCommands
	h.mu.Unlock()
	// Claude echoes uuid as command_uuid in its command_lifecycle events.
	err = ss.send(map[string]any{
		"type":    "user",
		"uuid":    uuid,
		"message": map[string]any{"role": "user", "content": text},
	})
	if err != nil {
		return fmt.Errorf("%w: %v", agentrunner.ErrNotDelivered, err)
	}
	if deliver.IsSlash(text) {
		return h.awaitSlash(ss, uuid, before.Turn, launch, unknown)
	}
	return h.awaitTurn(ss, uuid, before.Turn)
}

// awaitNotBusy waits up to N for a running turn or a queued gx command to
// end, and returns the status to send against. A prompt sent into a busy
// claude is only queued, and would run after Prompt reported it undelivered.
// A background task alone is not busy, though Status reports it working.
func (h *Headless) awaitNotBusy(ss *headlessSession) (agentrunner.Status, error) {
	deadline := time.NewTimer(h.WaitN())
	defer deadline.Stop()
	for {
		h.mu.Lock()
		st, capErr := ss.track.status(), ss.track.capabilityErr()
		busy, changed := ss.track.busy(), ss.changed
		h.mu.Unlock()
		switch {
		case capErr != nil:
			return st, capErr
		case st.State == agentrunner.StateBlocked:
			return st, agentrunner.ErrNotReady
		case st.State == agentrunner.StateDone:
			return st, agentrunner.ErrNotDelivered
		case !busy:
			return st, nil
		}
		select {
		case <-changed:
		case <-deadline.C:
			return st, fmt.Errorf("%w: busy for %v", agentrunner.ErrNotReady, h.WaitN())
		}
	}
}

// awaitSlash waits for a "/" command sent once; it is never resent, since most
// commands start no turn and a resend would run them twice. Delivered means
// uuid started (a bare queued event is too early: Turn moves on started), a
// turn that began, a dialog that blocked claude, or claude still idle after N.
// A launch prompt must start a turn, so idle after N, or an "Unknown command:"
// since unknown was counted, is ErrNotDelivered.
func (h *Headless) awaitSlash(ss *headlessSession, uuid string, turn int, launch bool, unknown int) error {
	deadline := time.NewTimer(h.WaitN())
	defer deadline.Stop()
	for {
		h.mu.Lock()
		capErr := ss.track.capabilityErr()
		moved := ss.track.started(uuid) || ss.track.turn > turn || ss.track.blocked
		rejected := launch && ss.track.unknownCommands > unknown
		exited, busy, changed := ss.track.exited, ss.track.busy(), ss.changed
		h.mu.Unlock()
		switch {
		case capErr != nil:
			return capErr
		case rejected && !moved:
			return fmt.Errorf("%w: claude rejected the launch prompt as an unknown command", agentrunner.ErrNotDelivered)
		case moved:
			return nil
		case exited:
			return fmt.Errorf("%w: claude exited", agentrunner.ErrNotDelivered)
		}
		select {
		case <-changed:
		case <-deadline.C:
			if busy {
				return fmt.Errorf("%w: slash command started no turn and claude is not idle", agentrunner.ErrNotDelivered)
			}
			if launch {
				return fmt.Errorf("%w: launch prompt started no turn", agentrunner.ErrNotDelivered)
			}
			return nil
		}
	}
}

// awaitTurn waits for claude to start command uuid. A turn that began since
// the prompt also counts: slash commands like /compact may run without a
// command lifecycle. Headless Start returns before claude sends init, so the
// first prompt is where a missing capability shows up; it wins over a started
// turn, which without msg_lifecycle_v1 is only ever seen through assistant
// output.
func (h *Headless) awaitTurn(ss *headlessSession, uuid string, turn int) error {
	timeout := h.PromptTimeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	timeout = max(timeout, ss.turnStartTimeout)
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	for {
		h.mu.Lock()
		capErr := ss.track.capabilityErr()
		started := ss.track.started(uuid) || ss.track.turn > turn
		exited, changed := ss.track.exited, ss.changed
		h.mu.Unlock()
		switch {
		case capErr != nil:
			return capErr
		case started:
			return nil
		case exited:
			return fmt.Errorf("%w: claude exited", agentrunner.ErrNotDelivered)
		}
		select {
		case <-changed:
		case <-deadline.C:
			return fmt.Errorf("%w: no turn started within %v", agentrunner.ErrNotDelivered, timeout)
		}
	}
}

// send writes one stream-json message to claude's stdin. It runs outside
// Headless.mu: a full FIFO blocks until claude reads, and the tailer must
// keep updating status meanwhile.
func (ss *headlessSession) send(msg any) error {
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	ss.writeMu.Lock()
	defer ss.writeMu.Unlock()
	_, err = ss.stdin.Write(append(data, '\n'))
	return err
}

func (h *Headless) Status(s agentrunner.Session) (agentrunner.Status, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	ss, err := h.live(s)
	if err != nil {
		return agentrunner.Status{}, err
	}
	return ss.track.status(), nil
}

func (h *Headless) Wait(s agentrunner.Session, states []agentrunner.State, timeout time.Duration) (agentrunner.Status, error) {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	for {
		h.mu.Lock()
		ss, err := h.live(s)
		if err != nil {
			h.mu.Unlock()
			return agentrunner.Status{}, err
		}
		st, changed := ss.track.status(), ss.changed
		h.mu.Unlock()
		if slices.Contains(states, st.State) {
			return st, nil
		}
		select {
		case <-changed:
		case <-deadline.C:
			return st, agentrunner.ErrTimeout
		}
	}
}

// Stop terminates claude's whole process group. A working agent is
// interrupted first and gets InterruptGrace to end its turn, then SIGTERM
// and StopGrace to exit cleanly.
func (h *Headless) Stop(s agentrunner.Session) error {
	h.mu.Lock()
	ss, ok := h.sessions[s.Label]
	if !ok || ss.session.ID != s.ID || ss.stopped {
		h.mu.Unlock()
		return nil
	}
	ss.stopped = true
	working := ss.track.status().State == agentrunner.StateWorking
	h.mu.Unlock()

	if working && ss.interrupt() == nil {
		grace := h.InterruptGrace
		if grace <= 0 {
			grace = 10 * time.Second
		}
		_, _ = h.Wait(s, []agentrunner.State{agentrunner.StateIdle, agentrunner.StateDone}, grace)
	}

	procs := h.procs()
	signalGroup(procs, ss.pid, ss.pidStart, ss.session.SessionID, syscall.SIGTERM)
	grace := h.StopGrace
	if grace <= 0 {
		grace = 5 * time.Second
	}
	select {
	case <-ss.exited:
	case <-time.After(grace):
		signalGroup(procs, ss.pid, ss.pidStart, ss.session.SessionID, syscall.SIGKILL)
		if err := awaitExit(ss.exited, grace, ss.pid); err != nil {
			h.mu.Lock()
			ss.stopped = false
			h.mu.Unlock()
			return err
		}
	}
	<-ss.tailed
	ss.stdin.Close()

	h.mu.Lock()
	delete(h.sessions, s.Label)
	h.mu.Unlock()
	return h.Cleanup(s.Label)
}

func (h *Headless) Find(label string) (agentrunner.Session, bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	ss, ok := h.sessions[label]
	if !ok {
		return agentrunner.Session{}, false, nil
	}
	return ss.session, true, nil
}

func (h *Headless) List(epic string) ([]agentrunner.Session, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []agentrunner.Session
	for _, ss := range h.sessions {
		if ss.epic == epic {
			out = append(out, ss.session)
		}
	}
	slices.SortFunc(out, func(a, b agentrunner.Session) int { return strings.Compare(a.Label, b.Label) })
	return out, nil
}

// Interrupt ends claude's current turn through the control protocol; a
// signal would end the whole process, not just the turn.
func (h *Headless) Interrupt(s agentrunner.Session) error {
	h.mu.Lock()
	ss, err := h.live(s)
	h.mu.Unlock()
	if err != nil {
		return err
	}
	return ss.interrupt()
}

func (ss *headlessSession) interrupt() error {
	id, err := NewUUID()
	if err != nil {
		return err
	}
	return ss.send(map[string]any{
		"type":       "control_request",
		"request_id": id,
		"request":    map[string]any{"subtype": "interrupt"},
	})
}

func (h *Headless) RateLimit(s agentrunner.Session) (time.Time, bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	ss, err := h.live(s)
	if err != nil {
		return time.Time{}, false, err
	}
	return ss.track.resetAt, !ss.track.resetAt.IsZero(), nil
}

func (h *Headless) Name() string { return runnerName }

// Answer replies to the open permission request. Text is the reason shown to
// claude when denying; an allow ignores it. gx never answers on its own.
func (h *Headless) Answer(s agentrunner.Session, a agentrunner.Answer) error {
	var behavior map[string]any
	switch a.Decision {
	case agentrunner.DecisionAllow:
	case agentrunner.DecisionDeny:
		msg := a.Text
		if msg == "" {
			msg = "denied by the user"
		}
		behavior = map[string]any{"behavior": "deny", "message": msg}
	default:
		return fmt.Errorf("headless runner: unknown decision %q", a.Decision)
	}

	h.mu.Lock()
	ss, err := h.live(s)
	if err != nil {
		h.mu.Unlock()
		return err
	}
	p := ss.track.permission
	if a.RequestID != "" && (p == nil || p.requestID != a.RequestID) {
		h.mu.Unlock()
		return fmt.Errorf("%w: %s", agentrunner.ErrRequestMismatch, a.RequestID)
	}
	if p == nil {
		h.mu.Unlock()
		return fmt.Errorf("%w: no permission request is open", agentrunner.ErrNotReady)
	}
	// Claimed under the lock so two answers can't both go out.
	ss.track.permission = nil
	h.mu.Unlock()

	if behavior == nil {
		behavior = map[string]any{"behavior": "allow", "updatedInput": p.input}
	}
	err = ss.send(map[string]any{
		"type": "control_response",
		"response": map[string]any{
			"subtype":    "success",
			"request_id": p.requestID,
			"response":   behavior,
		},
	})
	h.update(ss, func(t *tracker) {
		if err != nil {
			t.permission = p
			return
		}
		t.blocked = false
		if t.answered == nil {
			t.answered = map[string]bool{}
		}
		t.answered[p.requestID] = true
	})
	if err != nil {
		return err
	}
	return h.recordAnswered(s.Label, p.requestID)
}

// recordAnswered saves id in the agent's meta.json, so a restart's replay of
// out.jsonl doesn't reopen the request.
func (h *Headless) recordAnswered(label, id string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	dir := filepath.Join(h.Root, label)
	meta, err := readMeta(dir)
	if err != nil {
		return err
	}
	meta.Answered = append(meta.Answered, id)
	return WriteMeta(dir, meta)
}
