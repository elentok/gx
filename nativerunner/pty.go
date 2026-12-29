package nativerunner

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/agentrunner/claudeui"
	"github.com/elentok/gx/agentrunner/deliver"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/nativerunner/proctable"
	"github.com/elentok/gx/nativerunner/typedprompt"
	"github.com/elentok/gx/proccap"
)

// ptyRunnerName is the Runner value a pty agent records in meta.json.
const ptyRunnerName = string(agentrunner.ChoicePTY)

// Pty runs interactive claude in a pty owned by a `gx agent-holder` process,
// started in its own session so it outlives the server. The holder serves
// claude's state and screen over holder.sock.
type Pty struct {
	// Root holds one agent directory per label. Keep it short: holder.sock
	// lives in it and unix socket paths are limited in length.
	Root string
	// Holder is the command that runs `gx agent-holder`; defaults to this
	// executable.
	Holder []string
	// Claude is the claude executable; defaults to "claude" on PATH.
	Claude string
	// Codex is the codex executable; defaults to "codex" on PATH.
	Codex string
	// PollInterval is how often the holder is asked for claude's state.
	PollInterval time.Duration
	// StartTimeout bounds Start's wait for claude to turn idle.
	StartTimeout time.Duration
	// PromptGrace bounds each wait of Prompt for Turn to move; defaults to
	// deliver.DefaultNudgeCaps.Grace.
	PromptGrace time.Duration
	// StopGrace is how long Stop waits for the holder to exit before it
	// kills it.
	StopGrace time.Duration
	// DoublePressWindow is how long after an interrupting Ctrl+C another one may
	// still quit claude; zero means defaultDoublePressWindow.
	DoublePressWindow time.Duration
	// Procs stamps pid start times; defaults to ps.
	Procs proctable.ProcessTable
	// exits watches every adopted holder with one poller.
	exits proctable.ExitWatcher
	// BackgroundTasks reports whether the claude behind s, launched in cwd,
	// still runs a background task. Nil reads the transcript under the HOME in
	// Env, and means no gating without one.
	BackgroundTasks func(s agentrunner.Session, cwd string) bool
	// N is the configured runner wait; zero means agentrunner.DefaultN.
	N time.Duration
	// Env (KEY=VALUE) is appended to each holder child's env and is where
	// the typing check reads claude's config dir and home. Empty means no
	// config, never the process env.
	Env []string
	// LaunchTimings are a launch prompt's retype window and landed-check timings;
	// a zero field means the default.
	LaunchTimings deliver.LaunchTimings
	// ProcCap is read at each launch: the holder's process tree may grow its
	// headroom above the process count at that moment. The zero value means no cap.
	ProcCap proccap.Source
	// AllowDialogs starts claude without the loop's tool bans and system prompt,
	// so it may ask a person. Only the doctor sets it, to draw those dialogs.
	AllowDialogs bool

	// log receives the vim probe's decisions (see SetLog); read it through logger.
	log atomic.Pointer[slog.Logger]

	reg ptyRegistry

	envProbeOnce sync.Once
	envProbe     func(agentrunner.Session, string) bool
}

var (
	_ agentrunner.Runner  = (*Pty)(nil)
	_ agentrunner.Cleaner = (*Pty)(nil)
)

type ptySession struct {
	session   agentrunner.Session
	epic      string
	cwd       string
	kind      agentrunner.Kind
	holder    *holder.HolderClient
	holderPID int
	claudePID int
	// The start times meta.json records; blank until launch records them.
	holderStart string
	claudeStart string
	// argPrompt is the launch prompt Start put on the command line, and
	// turnStartTimeout how long that one may take to start.
	argPrompt        string
	turnStartTimeout time.Duration
	// codexHome is CODEX_HOME as the child got it, and spawnedAt a time before
	// the spawn. A reattached session has neither.
	codexHome string
	spawnedAt time.Time
	// resumeSessionID identifies the existing Codex rollout before SessionStart runs.
	resumeSessionID string
	// folder answers the launch's Codex folder dialogs.
	folder harness.FolderAccess
	// exited closes once the holder process is gone.
	exited  chan struct{}
	stopped bool
	// sentPresses is the probe's `i` count at the last send: an `i` pressed
	// after it may still sit in the input.
	sentPresses atomic.Int64
	// owesClear is set while an interrupted claude may still hold the cancelled
	// prompt in its input.
	owesClear atomic.Bool
	// interruptedAt is when the last interrupting Ctrl+C went out; nil if none did.
	interruptedAt atomic.Pointer[time.Time]
	// died is set once a step left claude in a state gx can't trust; every
	// later call fails with it, so the loop pauses the ticket for repair.
	died error
}

func (p *Pty) Name() string { return ptyRunnerName }

// SetLog names the logger for the vim probe's decisions. The server owns the
// logger and builds its runners before it exists, so it is set after, and is
// safe to call while the runner is in use.
func (p *Pty) SetLog(l *slog.Logger) { p.log.Store(l) }

// logger is the SetLog logger; nil, which logs nothing, until one is set.
func (p *Pty) logger() *slog.Logger { return p.log.Load() }

func (p *Pty) Start(opts agentrunner.StartOptions) (agentrunner.Session, error) {
	if err := p.reg.reserve(opts.Label); err != nil {
		return agentrunner.Session{}, err
	}
	defer p.reg.release(opts.Label)

	if s, adopted, err := p.heldLabel(opts); adopted || err != nil {
		return s, err
	}
	dir := filepath.Join(p.Root, opts.Label)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return agentrunner.Session{}, err
	}
	// Clear the previous launch's socket, exit code, prompt, and Codex session
	// marker before the new holder starts.
	if err := removeAll(dir, []string{holder.HolderSocketFile, holder.ExitCodeFile, typedprompt.File, harness.CodexSessionFile}); err != nil {
		return agentrunner.Session{}, err
	}
	sessionID := opts.ResumeSessionID
	if sessionID == "" {
		var err error
		if sessionID, err = NewUUID(); err != nil {
			return agentrunner.Session{}, err
		}
	}
	l := p.launcher()
	spawnedAt := time.Now()
	cmd, err := l.spawn(opts, dir, sessionID)
	if err != nil {
		return agentrunner.Session{}, err
	}
	if opts.Mark != nil {
		opts.Mark(agentrunner.MarkSpawned)
	}
	ss := &ptySession{
		session:   agentrunner.Session{Label: opts.Label, ID: opts.Label, SessionID: sessionID},
		epic:      opts.Epic,
		kind:      ptyKind(opts),
		holderPID: cmd.Process.Pid,
		exited:    make(chan struct{}),

		argPrompt:        argPrompt(opts),
		turnStartTimeout: opts.TurnStartTimeout,
		codexHome:        harness.CodexHomeIn(cmd.Env),
		spawnedAt:        spawnedAt,
		resumeSessionID:  opts.ResumeSessionID,
		folder:           harness.FolderAccess{OpenRestricted: opts.OpenRestricted},
	}
	go func() {
		_ = cmd.Wait()
		close(ss.exited)
	}()
	if err := l.launch(ss, dir, opts.Cwd, ptyKind(opts), opts.Mark); err != nil {
		if ss.kind == harness.Codex {
			err = l.codexLaunchErr(ss, dir, err)
		}
		killLaunch(ss.claudePID, ss.holderPID)
		<-ss.exited
		return agentrunner.Session{}, err
	}
	p.reg.put(ss)
	return ss.session, nil
}

// Reattach adopts the pty agent a previous server launched under label. The
// holder kept claude's state and Turn, so nothing is replayed. Only core ops
// are used, so a holder from an older gx is adopted too.
//
// A dead pty agent is always VerdictDied, never VerdictFinished: interactive
// claude stays alive after its turn, so it never exits as a normal finish.
//
// The ps lookup and holder dial run unlocked, since they can take seconds and
// would block every other session's calls.
func (p *Pty) Reattach(label string) (agentrunner.Session, Verdict, error) {
	s, outcome, err := p.adopt(label)
	if err != nil {
		return agentrunner.Session{}, 0, err
	}
	if outcome == adoptedLive {
		return s, VerdictLive, nil
	}
	return agentrunner.Session{}, VerdictDied, nil
}

// ptyKind is the harness a launch runs; an empty Kind means claude.
func ptyKind(opts agentrunner.StartOptions) agentrunner.Kind {
	if opts.Kind == "" {
		return harness.Claude
	}
	return opts.Kind
}

// ptyLaunchArgs puts the runner's flags ahead of extra. With ownArgs that is
// only the settings: extra is otherwise the whole launch.
func ptyLaunchArgs(extra []string, dir string, allowDialogs, ownArgs bool) ([]string, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	settings, err := json.Marshal(map[string]any{
		// The main screen keeps a scrollback to read back.
		"tui": "default",
		// The claude.ai synced skills (docx, pptx, ...) are never used and cost
		// about 3k tokens in every turn's prefix. claude reads only the last
		// --settings flag, so a caller's own --settings replaces this whole map.
		"syncClaudeAiSkills": false,
		// The statusline command records the usage limits into the agent dir.
		"statusLine": map[string]any{
			"type":    "command",
			"command": shellQuote(exe) + " claude statusline --agent-dir " + shellQuote(dir),
		},
	})
	if err != nil {
		return nil, err
	}
	if ownArgs {
		return append([]string{"--settings", string(settings)}, extra...), nil
	}
	args := append([]string{
		"--permission-mode", "auto",
		"--settings", string(settings),
	}, extra...)
	if allowDialogs {
		return args, nil
	}
	return harness.WithGXSystemPrompt(agentrunner.WithLoopDisallowedTools(args)), nil
}

// shellQuote single-quotes s for the shell that runs the statusline command.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// killLaunch SIGKILLs each nonzero pid's whole session unchecked. Only a
// failed launch uses it: meta.json may not hold the start times yet.
func killLaunch(pids ...int) {
	for _, pid := range pids {
		if pid > 0 {
			_ = syscall.Kill(-pid, syscall.SIGKILL)
		}
	}
}

// killSessions SIGKILLs claude's and the holder's whole sessions, each pid
// re-checked by signalGroup first.
func (p *Pty) killSessions(ss *ptySession) {
	procs := proctable.OrPS(p.Procs)
	signalGroup(procs, ss.claudePID, ss.claudeStart, ss.session.SessionID, syscall.SIGKILL)
	signalGroup(procs, ss.holderPID, ss.holderStart, ss.session.SessionID, syscall.SIGKILL)
}

// awaitHolderGone polls until ss's holder pid is gone, for at most grace.
func (p *Pty) awaitHolderGone(ss *ptySession, grace time.Duration) error {
	procs := proctable.OrPS(p.Procs)
	deadline := time.Now().Add(grace)
	for {
		proc, ok, err := procs.Lookup(ss.holderPID)
		if err == nil && (!ok || proc.Start != ss.holderStart) {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("stop: pid %d did not exit within %v", ss.holderPID, grace)
		}
		time.Sleep(p.pollInterval())
	}
}

// died maps a failed holder call to ErrNotReady when the holder refused keys
// during a deny-reason, else to ErrSessionDied: the agent's exit code when
// the holder reported or saved one, so the agent exited, else the holder failure
// itself. Codex's also carries its last screen.
func (p *Pty) died(ss *ptySession, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, holder.ErrHolderDenyBusy) {
		return fmt.Errorf("%w: %v", agentrunner.ErrNotReady, err)
	}
	if errors.Is(err, holder.ErrHolderUnreachable) {
		// A slow holder is not a dead one; the caller retries the poll.
		return err
	}
	var exited *holder.ClaudeExitedError
	isExit := errors.As(err, &exited)
	if ss.kind == harness.Codex {
		var wait time.Duration
		if isExit {
			// The holder reports the exit before it has saved the files.
			wait = codexExitFilesWait
		}
		dir := filepath.Join(p.Root, ss.session.Label)
		if text, ok := codexExit(dir, ss.exited, p.pollInterval(), wait); ok {
			return agentrunner.SessionDied(text)
		}
		if isExit {
			return agentrunner.SessionDied(codexExitedText(fmt.Sprint(exited.Code)))
		}
	}
	if isExit {
		return agentrunner.SessionDied(exited.Error())
	}
	code, rerr := os.ReadFile(filepath.Join(p.Root, ss.session.Label, holder.ExitCodeFile))
	if rerr == nil {
		return agentrunner.SessionDied(fmt.Sprintf("claude exited (code %s)", strings.TrimSpace(string(code))))
	}
	return agentrunner.HolderDied(fmt.Sprintf("holder failed: %v", err))
}

// Status maps claude's pid status file, as the holder last read it.
func (p *Pty) Status(s agentrunner.Session) (agentrunner.Status, error) {
	ss, err := p.reg.live(s)
	if err != nil {
		return agentrunner.Status{}, err
	}
	resp, err := ss.holder.StatusReply()
	if err != nil {
		return agentrunner.Status{}, p.died(ss, err)
	}
	claude := resp.Claude
	st := agentrunner.Status{State: agentrunner.StateWorking, Turn: resp.Turn, SessionID: ss.session.SessionID}
	if w := resp.WatchedView(); w != nil {
		st = watchedStatus(st, *w)
		if st.State == agentrunner.StateBlocked && w.Status.Blocked == harness.BlockedPermission {
			if st.Pending, err = p.codexPending(ss); err != nil {
				return agentrunner.Status{}, err
			}
		}
		return st, nil
	}
	if claude == nil {
		return st, nil
	}
	switch claude.Status {
	case harness.ClaudeIdle:
		// Idle, not Working, with a background task: Wait must return so the
		// finish gate sees the task, logs the hold and lets recovery raise it.
		st.State = agentrunner.StateIdle
		st.Background = p.turns().backgroundTasks(ss)
	case harness.ClaudeShell:
		st.State, st.Background = agentrunner.StateIdle, true
	case harness.ClaudeWaiting:
		st.State, st.BlockedReason = agentrunner.StateBlocked, claude.WaitingFor
		// Only here, on demand: the screen is never read on a timer for it.
		if claude.WaitingFor == holder.PermissionPrompt {
			st.BlockedKind = string(harness.BlockedPermission)
			d, err := p.screenDialog(ss)
			if err != nil {
				return agentrunner.Status{}, err
			}
			if d.Approvable() {
				st.Pending = &agentrunner.Pending{ID: d.ID, Tool: d.Header, Description: d.Body}
			}
		}
	}
	return st, nil
}

// screenDialog reads the dialog on the holder's screen right now.
func (p *Pty) screenDialog(ss *ptySession) (claudeui.DialogView, error) {
	rows, _, err := ss.holder.Screen(0)
	if err != nil {
		return claudeui.DialogView{}, p.died(ss, err)
	}
	return claudeui.ReadDialog(rows), nil
}

func (p *Pty) Wait(s agentrunner.Session, states []agentrunner.State, timeout time.Duration) (agentrunner.Status, error) {
	deadline := time.Now().Add(timeout)
	for {
		st, err := p.Status(s)
		if err != nil || slices.Contains(states, st.State) {
			return st, err
		}
		if time.Now().After(deadline) {
			return st, agentrunner.ErrTimeout
		}
		time.Sleep(p.pollInterval())
	}
}

// Stop asks the holder to end claude; a holder that doesn't exit in time is
// killed along with claude.
func (p *Pty) Stop(s agentrunner.Session) error {
	ss := p.reg.claimStop(s)
	if ss == nil {
		return nil
	}

	grace := p.StopGrace
	if grace <= 0 {
		// Longer than the holder's own grace for claude, plus its final flush.
		grace = 2 * holder.HolderStopGrace
	}
	if ss.holder == nil || p.reg.hasDied(ss) {
		// A silent or dead holder can't be asked, and its exited may never
		// close, so kill it and wait on the pid itself.
		p.killSessions(ss)
		if err := p.awaitHolderGone(ss, grace); err != nil {
			return p.reg.stopFailed(ss, err)
		}
	} else {
		wait := grace
		if ss.holder.Stop() != nil {
			wait = 0
		}
		select {
		case <-ss.exited:
		case <-time.After(wait):
			p.killSessions(ss)
			if err := awaitExit(ss.exited, grace, ss.holderPID); err != nil {
				return p.reg.stopFailed(ss, err)
			}
		}
	}

	p.killLeftovers(ss)
	p.reg.remove(s.Label)
	return p.Cleanup(s.Label)
}

// Cleanup removes label's holder.sock, which a crashed holder leaves behind.
// It never kills: while the holder may still run, it fails and keeps the
// socket.
func (p *Pty) Cleanup(label string) error {
	dir := filepath.Join(p.Root, label)
	meta, err := readMeta(dir)
	if err != nil && !errors.Is(err, agentrunner.ErrNotFound) {
		return err
	}
	if err == nil {
		live, err := pidAlive(proctable.OrPS(p.Procs), meta.HolderPID, meta.HolderPIDStart, meta.SessionID)
		if err != nil {
			return fmt.Errorf("cleanup %s: holder pid %d: %w", label, meta.HolderPID, err)
		}
		if live {
			return fmt.Errorf("cleanup %s: holder pid %d still runs", label, meta.HolderPID)
		}
	}
	return removeAll(dir, layouts[ptyRunnerName].transient)
}

var _ agentrunner.Nudger = (*Pty)(nil)

// Prompt types text plus Enter and returns once Turn moved past its value
// before, nudging and retyping through deliver.Deliver (called via pr.deliver).
func (p *Pty) Prompt(s agentrunner.Session, text string) error {
	return p.PromptNudged(s, text, nil)
}

func (p *Pty) PromptNudged(s agentrunner.Session, text string, onNudge func(string)) error {
	ss, err := p.reg.live(s)
	if err != nil {
		return err
	}
	// Before the turn is read, so the Esc's status change is not delivery.
	if err := p.turns().closeRateLimitMenu(ss); err != nil {
		return err
	}
	turn, err := p.turns().awaitNotBusy(ss)
	if err != nil {
		return err
	}
	if ss.owesClear.Load() {
		// Not busy is not enough: the clear must not reach an open dialog.
		if err := p.turns().awaitIdle(ss); err != nil {
			return err
		}
		if err := p.clearInterrupted(ss); err != nil {
			return err
		}
	}
	pr := &ptyRelay{p: p, ss: ss, turn: turn}
	// Without the watch op a person's keys go unseen, as on any older holder.
	if person, stop, err := p.PersonInput(s); err == nil {
		defer stop()
		pr.person = person
	}
	if err := pr.awaitEmptyInput(p.promptGrace()); err != nil {
		return notDelivered(err)
	}
	policy := deliver.PolicyFor(text)
	if policy.Slash != nil {
		caps := p.slashCaps(ss.kind)
		policy.Slash = &caps
	} else {
		// One bare-Enter nudge and one retype, then ErrNotDelivered: the default caps
		// would hold a stuck prompt for minutes before the loop hears of it.
		policy.Caps = deliver.NudgeCaps{Grace: p.promptGrace(), Nudges: 2, Retypes: 1}
	}
	policy.Report = deliver.ReportDecisions(onNudge)
	err = pr.deliver(text, policy)
	if errors.Is(err, errPersonInput) {
		return nil
	}
	return notDelivered(err)
}

// Interrupt picks its key by state: Ctrl+C when busy, a lone Esc when blocked
// (it denies the dialog), nothing otherwise. After a key it waits up to N for
// idle, then presses Ctrl+C once: claude restores the cancelled prompt into the
// input line, and it would prefix the next prompt. Ctrl+U clears one line per
// press, so it can't empty a multi-line prompt; Ctrl+C on an idle prompt clears
// it all. It is sent once and only after idle, since a second quick Ctrl+C
// quits claude. For the same reason no Ctrl+C goes out while claude shows its
// exit warning, and the clear after a Ctrl+C first waits out DoublePressWindow,
// as claude may paint the warning after it reads as idle. So an interrupt may
// return that much later. The session is kept, so smart-zone can send /compact
// next with no further wait. When idle is not seen, or the warning does not
// clear, in time it returns ErrInterruptSent, and the next Prompt sends the
// clear.
func (p *Pty) Interrupt(s agentrunner.Session) error {
	ss, err := p.reg.live(s)
	if err != nil {
		return err
	}
	resp, err := ss.holder.StatusReply()
	if err != nil {
		return p.died(ss, err)
	}
	claude, program := resp.Claude, effectiveProgram(resp)
	var key string
	switch {
	case program == "blocked" || (program == "" && claude != nil && claude.Status == harness.ClaudeWaiting):
		key = "\x1b"
	case program == "working" || (program == "" && claude != nil && claude.Status == harness.ClaudeBusy):
		key = "\x03"
	default:
		return nil
	}
	if key == "\x03" && resp.WatchedView() == nil {
		warned, err := p.exitWarned(ss)
		if err != nil {
			return err
		}
		if warned {
			return fmt.Errorf("%w: claude shows its exit warning", agentrunner.ErrNotReady)
		}
	}
	if err := ss.holder.SendKeys(key); err != nil {
		return p.died(ss, err)
	}
	if key == "\x03" {
		now := time.Now()
		ss.interruptedAt.Store(&now)
	}
	// A second Ctrl+C would quit Codex, so it never owes one.
	if resp.WatchedView() == nil {
		ss.owesClear.Store(true)
	}
	err = p.turns().awaitIdle(ss)
	if err == nil {
		err = p.clearInterrupted(ss)
	}
	if errors.Is(err, agentrunner.ErrNotReady) || errors.Is(err, holder.ErrHolderUnreachable) {
		return fmt.Errorf("%w: %w", agentrunner.ErrInterruptSent, err)
	}
	return err
}

// exitWarned reports whether claude's exit warning is on the screen right now.
func (p *Pty) exitWarned(ss *ptySession) (bool, error) {
	rows, _, err := ss.holder.Screen(0)
	if err != nil {
		return false, p.died(ss, err)
	}
	return claudeui.ExitWarning(rows), nil
}

// awaitNoExitWarning waits up to N for claude's exit warning to leave the screen.
func (p *Pty) awaitNoExitWarning(ss *ptySession) error {
	deadline := time.Now().Add(p.WaitN())
	for {
		warned, err := p.exitWarned(ss)
		if err != nil || !warned {
			return err
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%w: exit warning still shows after %s", agentrunner.ErrNotReady, p.WaitN())
		}
		select {
		case <-ss.exited:
			return p.died(ss, errors.New("holder exited"))
		case <-time.After(p.pollInterval()):
		}
	}
}

const defaultDoublePressWindow = 2 * time.Second

// awaitDoublePressWindow returns once a second Ctrl+C can no longer pair with
// the interrupting one.
func awaitDoublePressWindow(p *Pty, ss *ptySession) error {
	at := ss.interruptedAt.Load()
	if at == nil {
		return nil
	}
	window := p.DoublePressWindow
	if window == 0 {
		window = defaultDoublePressWindow
	}
	select {
	case <-ss.exited:
		return p.died(ss, errors.New("holder exited"))
	case <-time.After(time.Until(at.Add(window))):
		return nil
	}
}

// clearInterrupted sends the one Ctrl+C an interrupt still owes, if any, once
// the double-press window has passed and the exit warning is gone. The caller
// has seen claude idle.
func (p *Pty) clearInterrupted(ss *ptySession) error {
	if !ss.owesClear.Load() {
		return nil
	}
	if err := awaitDoublePressWindow(p, ss); err != nil {
		return err
	}
	if err := p.awaitNoExitWarning(ss); err != nil {
		return err
	}
	if !ss.owesClear.CompareAndSwap(true, false) {
		return nil
	}
	if err := ss.holder.SendKeys("\x03"); err != nil {
		ss.owesClear.Store(true)
		return p.died(ss, err)
	}
	return nil
}

// Answer answers the session's dialog; see holderAnswerer.AnswerClaude and
// AnswerCodex.
func (p *Pty) Answer(s agentrunner.Session, a agentrunner.Answer) error {
	ss, err := p.reg.live(s)
	if err != nil {
		return err
	}
	if ss.kind == harness.Codex {
		return p.answerer(ss).AnswerCodex(a)
	}
	return p.answerer(ss).AnswerClaude(a)
}

// envValue is the last value of key in a KEY=VALUE list, as exec resolves
// duplicates.
func envValue(env []string, key string) string {
	var v string
	for _, kv := range env {
		if k, val, ok := strings.Cut(kv, "="); ok && k == key {
			v = val
		}
	}
	return v
}

// exitPollInterval is the slow holder-exit poll; a configured PollInterval
// (tests) shrinks it too so they needn't wait a second.
func (p *Pty) exitPollInterval() time.Duration {
	if p.PollInterval > 0 {
		return p.PollInterval
	}
	return proctable.ExitPollInterval
}

func (p *Pty) pollInterval() time.Duration {
	if p.PollInterval <= 0 {
		return 100 * time.Millisecond
	}
	return p.PollInterval
}

// WaitN is N, the configured runner wait.
func (p *Pty) WaitN() time.Duration {
	if p.N <= 0 {
		return agentrunner.DefaultN
	}
	return p.N
}

func (p *Pty) promptGrace() time.Duration {
	if p.PromptGrace <= 0 {
		return deliver.DefaultNudgeCaps.Grace
	}
	return p.PromptGrace
}

func (p *Pty) startTimeout() time.Duration {
	if p.StartTimeout <= 0 {
		return 30 * time.Second
	}
	return p.StartTimeout
}
