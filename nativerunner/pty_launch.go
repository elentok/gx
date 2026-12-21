package nativerunner

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/agentrunner/claudeui"
	"github.com/elentok/gx/agentrunner/codexui"
	"github.com/elentok/gx/agentrunner/deliver"
	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/nativerunner/proctable"
	"github.com/elentok/gx/proccap"
	"github.com/elentok/gx/transcript"
)

var _ agentrunner.LaunchPrompter = (*Pty)(nil)

// PromptLaunch is PromptNudged for a launch prompt, which must start a turn.
// A Claude "/" command is typed once, its Enter pressed again while a trusted
// read still shows it in the input, and then proved by the transcript: its
// first user record must be the command (see claudeui.CheckLaunchDelivered).
// Deliver retypes it while the pane shows the unknown-command marker. A person typing over it is unconfirmed unless
// the transcript already shows the command. Other prompts, Codex, and runners
// without a Claude home keep the PromptNudged path.
func (p *Pty) PromptLaunch(ctx context.Context, s agentrunner.Session, text string, onNudge func(string)) error {
	home := envValue(p.Env, "HOME")
	ss, err := p.reg.live(s)
	if err != nil {
		return err
	}
	if ss.argPrompt != "" && text == ss.argPrompt {
		return p.proveArgPrompt(ctx, s, ss, text)
	}
	codex := ss.kind == harness.Codex
	if !codex && !agentrunner.VimCheckSkipped(ctx) {
		io := HolderTypingIO(ss.holder)
		io.Session = s.SessionID
		io.Log = p.logger()
		io.Caller = "pty-launch"
		if harness.CheckVimLaunch(io) {
			return &claudeui.VimEditorError{}
		}
	}
	if (codex && ss.codexHomeOr(p.Env) == "") || (!codex && (home == "" || (ss.kind != "" && ss.kind != harness.Claude) || !deliver.IsSlash(text))) {
		return p.PromptNudged(s, text, onNudge)
	}
	turn, err := p.turns().awaitNotBusy(ss)
	if err != nil {
		return err
	}
	pr := &ptyRelay{p: p, ctx: ctx, ss: ss, turn: turn}
	if person, stop, err := p.PersonInput(s); err == nil {
		defer stop()
		pr.person = person
	}
	if err := pr.awaitEmptyInput(p.promptGrace()); err != nil {
		return notDelivered(err)
	}
	// A resumed Codex launch appends to its old rollout, so the offset is taken
	// before the first send.
	var firstUser func() (string, bool, error)
	if codex {
		firstUser = p.codexFirstUser(ss, false)
	} else {
		loc, err := p.claudeTranscript(ss)
		if err != nil {
			return err
		}
		firstUser = claudeui.NewSessionRecordSource(loc.SessionID, loc.Find)
	}
	// Deliver types and retypes while the pane says the skill is unknown; the
	// transcript proof below owns what follows.
	marker := claudeui.UnknownCommandMarker
	if codex {
		marker = codexui.UnknownCommandMarker
	}
	// Claude gets the slash shape: a swallowed Enter is pressed again on a
	// trusted read that still shows gx's text. Codex sends once and watches
	// for its marker. The proof below decides the rest.
	slash := p.slashCaps(ss.kind)
	policy := deliver.Policy{Slash: &slash, Launch: p.launcher().retypeCaps(marker), Report: func(d claudeui.NudgeDecision) {
		if onNudge != nil {
			onNudge(string(d))
		}
	}}
	// A person's keys during the watch go to the proof, which keeps a command
	// the transcript already shows and else reports it unconfirmed. An
	// undecided send may have run, so a relaunch could run it twice: the
	// transcript proof decides it.
	if err := pr.deliver(text, policy); errors.Is(err, deliver.ErrMaybeUnsent) {
		cmp.Or(p.logger(), slog.Default()).Info("launch prompt undecided, the transcript decides", "session", s.SessionID, "err", err)
	} else if err != nil && !errors.Is(err, errPersonInput) {
		return notDelivered(err)
	}
	agentrunner.LaunchMark(ctx, agentrunner.MarkTyped)
	if codex {
		err := p.proveCodexLaunch(ctx, pr, firstUser, text)
		if err == nil {
			agentrunner.LaunchMark(ctx, agentrunner.MarkEchoed)
		}
		return err
	}
	proof := claudeui.LaunchProof{FirstUser: firstUser, CheckPasted: true}
	return proveClaudeLaunch(ctx, pr, proof, text, p.launcher().launchCaps(), p.promptGrace())
}

// proveArgPrompt is PromptLaunch for a prompt that is in the launch arguments:
// nothing is typed, so it only waits for the record and the turn.
func (p *Pty) proveArgPrompt(ctx context.Context, s agentrunner.Session, ss *ptySession, text string) error {
	// typed from the start: a person's key counts as one after gx's prompt.
	pr := &ptyRelay{p: p, ctx: ctx, ss: ss, typed: true}
	if person, stop, err := p.PersonInput(s); err == nil {
		defer stop()
		pr.person = person
	}
	var proof claudeui.LaunchProof
	if ss.kind == harness.Codex {
		proof = claudeui.LaunchProof{FirstUser: p.codexFirstUser(ss, true), UnknownMarker: codexui.UnknownCommandMarker}
	} else {
		loc, err := p.claudeTranscript(ss)
		if err != nil {
			return err
		}
		proof = claudeui.LaunchProof{FirstUser: claudeui.NewFreshRecordSource(loc.Find)}
	}
	// Nothing can be resent, so a slow start gets turnStartTimeout for both the
	// record and the turn.
	caps := p.launcher().launchCaps()
	caps.Grace = max(caps.Grace, ss.turnStartTimeout)
	return proveClaudeLaunch(ctx, pr, proof, text, caps, max(p.promptGrace(), ss.turnStartTimeout))
}

// claudeTranscript locates the transcript of the claude session ss.
func (p *Pty) claudeTranscript(ss *ptySession) (*transcript.Locator, error) {
	projects, err := harness.ClaudeProjectsDirIn(p.Env)
	if err != nil {
		return nil, err
	}
	return &transcript.Locator{ProjectsDir: projects, Cwd: ss.cwd, SessionID: ss.session.SessionID}, nil
}

// proveClaudeLaunch waits for the transcript to show text and then for its
// turn. proof carries the record source; the rest of it is filled here.
func proveClaudeLaunch(ctx context.Context, pr *ptyRelay, proof claudeui.LaunchProof, text string, caps claudeui.LaunchProofCaps, startGrace time.Duration) error {
	proof.Pane, proof.Now, proof.Sleep = pr.pane, time.Now, time.Sleep
	err := claudeui.CheckLaunchDelivered(ctx, proof, text, caps)
	if errors.Is(err, errPersonInput) {
		// The person's keys end the wait; the transcript may still show the
		// command from before they typed.
		if content, ok, rerr := proof.FirstUser(); rerr != nil || !ok || !claudeui.LaunchedBy(content, text) {
			return fmt.Errorf("%w: %q: a person typed before the transcript showed the command", agentrunner.ErrDeliveryUnconfirmed, text)
		}
		return nil
	}
	if err != nil {
		return err
	}
	// The command is in the transcript; a launch prompt must also start a turn.
	agentrunner.LaunchMark(ctx, agentrunner.MarkEchoed)
	started, err := pr.waitStart(startGrace)
	switch {
	case errors.Is(err, errPersonInput):
		return nil
	case err != nil:
		return err
	case !started:
		return fmt.Errorf("%w: %q started no turn", agentrunner.ErrNotDelivered, text)
	}
	return nil
}

// codexHomeOr is the Codex home ss's agent got. An adopted session does not
// know it, so it reads the one in runnerEnv.
func (ss *ptySession) codexHomeOr(runnerEnv []string) string {
	return cmp.Or(ss.codexHome, harness.CodexHomeIn(runnerEnv))
}

// codexFirstUser returns the first user record written after we send the prompt.
// It locates the rollout by SessionStart id, resume id, or cwd and spawn time.
// With inArgs the prompt may be there already, so the whole rollout counts.
func (p *Pty) codexFirstUser(ss *ptySession, inArgs bool) func() (string, bool, error) {
	codexHome := ss.codexHomeOr(p.Env)
	dir := filepath.Join(p.Root, ss.session.Label)
	since := ss.spawnedAt
	if since.IsZero() {
		since = time.Now().Add(-time.Second)
	}
	locate := func() (string, bool, error) {
		if id := cmp.Or(harness.ReadCodexSessionID(dir), ss.resumeSessionID); id != "" {
			return codexsession.RolloutPathIn(codexHome, id)
		}
		return codexsession.LocateRollout(codexHome, ss.cwd, since)
	}
	var baselinePath string
	var baselineOffset int64
	if !inArgs {
		if path, ok, err := locate(); err == nil && ok {
			if info, err := os.Stat(path); err == nil {
				baselinePath, baselineOffset = path, info.Size()
			}
		}
	}
	return func() (string, bool, error) {
		path, ok, err := locate()
		if err != nil || !ok {
			return "", false, err
		}
		var offset int64
		if path == baselinePath {
			offset = baselineOffset
		}
		prompt, ok, err := codexsession.FirstPrompt(path, offset)
		return prompt.Text, ok, err
	}
}

// proveCodexLaunch is the Claude proof over the rollout: the prompt counts as
// delivered once the rollout holds a matching user record, and is resent in
// the session while it does not.
func (p *Pty) proveCodexLaunch(ctx context.Context, pr *ptyRelay, firstUser func() (string, bool, error), text string) error {
	proof := claudeui.LaunchProof{
		FirstUser:     firstUser,
		UnknownMarker: codexui.UnknownCommandMarker,
		Pane:          pr.pane,
		Now:           time.Now,
		Sleep:         time.Sleep,
	}
	err := claudeui.CheckLaunchDelivered(ctx, proof, text, p.launcher().launchCaps())
	if errors.Is(err, errPersonInput) {
		return fmt.Errorf("%w: %q: a person typed before the rollout showed the prompt", agentrunner.ErrDeliveryUnconfirmed, text)
	}
	return err
}

// ptyLauncher starts and watches holders. It holds copies of the Pty settings
// it reads, so it has no back-pointer to the Pty.
type ptyLauncher struct {
	holder       []string
	claude       string
	codex        string
	env          []string
	procs        proctable.ProcessTable
	poll         time.Duration
	startTimeout time.Duration
	// capsOverride is Pty.LaunchTimings: set fields replace the default caps.
	capsOverride deliver.LaunchTimings
	// procCap is the cap for a launch now; zero means uncapped.
	procCap      func() int
	allowDialogs bool
}

// launcher snapshots the settings the launch group reads.
func (p *Pty) launcher() ptyLauncher {
	return ptyLauncher{
		holder:       p.Holder,
		claude:       p.Claude,
		codex:        p.Codex,
		env:          p.Env,
		procs:        p.Procs,
		poll:         p.pollInterval(),
		startTimeout: p.startTimeout(),
		capsOverride: p.LaunchTimings,
		procCap:      p.procCap,
		allowDialogs: p.AllowDialogs,
	}
}

func (p *Pty) procCap() int {
	return p.ProcCap.Limit(p.logger())
}

// launchCaps is the launch proof's caps with LaunchTimings' set fields applied.
func (l ptyLauncher) launchCaps() claudeui.LaunchProofCaps {
	caps := l.capsOverride.ProofCaps()
	caps.Poll = cmp.Or(l.capsOverride.Poll, l.poll)
	return caps
}

// retypeCaps is the launch retype window for a pane whose unknown command
// shows as marker.
func (l ptyLauncher) retypeCaps(marker string) *deliver.LaunchCaps {
	lc := l.capsOverride.Caps()
	lc.Marker = marker
	return &lc
}

// launch connects to the holder ss started, records meta.json and waits for
// claude to turn idle. With a prompt in the arguments the agent may be busy on
// it before it is ever seen idle, so busy counts too.
func (l ptyLauncher) launch(ss *ptySession, dir, cwd string, kind agentrunner.Kind, mark func(string)) error {
	h, err := harness.Lookup(kind)
	if err != nil {
		return err
	}
	ss.cwd = cwd
	began := time.Now()
	deadline := began.Add(l.startTimeout)
	for {
		client, err := holder.DialHolder(dir)
		if err == nil {
			ss.holder, ss.claudePID = client, client.ChildPID()
			break
		}
		if err := l.launchTick(ss, dir, deadline, "holder.sock never answered"); err != nil {
			return err
		}
	}
	if mark != nil {
		mark(agentrunner.MarkDialed)
	}
	procs := proctable.OrPS(l.procs)
	holderProc, ok, err := procs.Lookup(ss.holderPID)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("holder pid %d exited during launch", ss.holderPID)
	}
	meta := Meta{
		Runner:         ptyRunnerName,
		Harness:        kind,
		PID:            ss.claudePID,
		HolderPID:      ss.holderPID,
		HolderPIDStart: holderProc.Start,
		SessionID:      ss.session.SessionID,
		Label:          ss.session.Label,
		Epic:           ss.epic,
		Cwd:            cwd,
		// harness.claudeCommand put editorMode normal on every claude launch.
		EditorModeNormal: kind == harness.Claude,
	}
	if err := RecordLaunch(procs, dir, &meta); err != nil {
		return err
	}
	ss.holderStart, ss.claudeStart = meta.HolderPIDStart, meta.PIDStart
	// A holder without the watch op can't report ready; it falls back to the
	// pid file's idle.
	watchReady := ss.holder.Supports(holder.OpWatch)
	ready := make(chan struct{})
	if watchReady {
		watch, err := ss.holder.Watch()
		if err != nil {
			return l.holderCallErr(ss, dir, err)
		}
		defer watch.Close()
		go func() {
			for {
				m, err := watch.Next()
				if err != nil {
					return
				}
				if m.Type == holder.StreamStatus && m.Ready != "" {
					close(ready)
					return
				}
			}
		}()
	}
	// A hook may hold a prompt in the arguments, and the agent may report no
	// status while it does, so that launch gets as long as its turn may.
	statusWait := l.startTimeout
	if ss.argPrompt != "" {
		statusWait = max(statusWait, ss.turnStartTimeout)
	}
	deadline = began.Add(statusWait)
	var nextTrustKey time.Time
	settling := false
	for {
		resp, err := ss.holder.StatusReply()
		if err != nil {
			return l.holderCallErr(ss, dir, err)
		}
		claude := resp.Claude
		if !watchReady && claude != nil && claude.Status == harness.ClaudeIdle {
			return nil
		}
		if ss.argPrompt != "" && claude != nil && claude.Status == harness.ClaudeBusy {
			return nil
		}
		// Turn counts Codex's "working" reports. Its watched state does not
		// serve: a title spinner can read as working before a startup dialog.
		if ss.argPrompt != "" && kind == harness.Codex && resp.Turn > 0 {
			return nil
		}
		select {
		case <-ready:
			return nil
		default:
		}
		// A watcher with no pid file says when a dialog is up: its text can
		// stay on screen after it is answered, and a key then would reach the
		// prompt.
		dialogUp := resp.Watched == nil || resp.Watched.State == harness.Blocked && resp.Watched.Blocked == harness.BlockedDialog
		if claude == nil && dialogUp && !time.Now().Before(nextTrustKey) {
			// The trust dialog shows before claude writes its pid file, so
			// no holder rule can see it. Claude drops a key typed before it
			// reads input, so keys repeat while the dialog stays up.
			rows, scrolled, err := ss.holder.Screen(holder.StartupScrollback)
			if err != nil {
				return l.holderCallErr(ss, dir, err)
			}
			startup, err := ss.folder.Answer(h.StartupScreen(scrolled, rows))
			if err != nil {
				return fmt.Errorf("pty start: %w", err)
			}
			if startup.Dialog != harness.NoDialog {
				if startup.Settle > 0 && !settling {
					// Let a key-refusing dialog open before its first key.
					settling = true
					nextTrustKey = time.Now().Add(startup.Settle)
				} else {
					if err := ss.holder.SendKeys(startup.Key); err != nil {
						return l.holderCallErr(ss, dir, err)
					}
					nextTrustKey = time.Now().Add(max(holder.TrustKeyRepeat, startup.Settle))
				}
			}
		}
		select {
		case <-ss.exited:
			return l.holderExitedErr(dir)
		case <-time.After(l.poll):
		}
		if time.Now().After(deadline) {
			if claude == nil {
				return l.noPidFileErr(ss, statusWait)
			}
			return fmt.Errorf("pty start: claude never turned idle within %v", statusWait)
		}
	}
}

// holderExitedErr reports a holder gone before claude turned idle, with
// claude's exit code when the holder saved one.
func (l ptyLauncher) holderExitedErr(dir string) error {
	code, err := os.ReadFile(filepath.Join(dir, holder.ExitCodeFile))
	if err != nil {
		return errors.New("pty start: holder exited before claude turned idle")
	}
	return fmt.Errorf("pty start: claude exited (code %s) before it turned idle", strings.TrimSpace(string(code)))
}

// holderGoneWait is how long a failed holder call waits for the holder process
// to exit before the error is taken as not caused by an exit.
const holderGoneWait = 2 * time.Second

// holderCallErr classifies err from a holder call after the first dial. A
// holder that exited, or saved an exit code, is reported as an exit with err
// and the holder's stderr text kept; the exit code is written before the
// socket is removed, so a vanished socket after a normal exit has the file.
func (l ptyLauncher) holderCallErr(ss *ptySession, dir string, err error) error {
	var claudeExited *holder.ClaudeExitedError
	if err == nil || errors.As(err, &claudeExited) || errors.Is(err, holder.ErrHolderUnreachable) {
		return err
	}
	gone := false
	if _, statErr := os.Stat(filepath.Join(dir, holder.ExitCodeFile)); statErr == nil {
		gone = true
	} else {
		select {
		case <-ss.exited:
			gone = true
		case <-time.After(holderGoneWait):
		}
	}
	if !gone {
		return err
	}
	exitErr := l.holderExitedErr(dir)
	if text := holder.HolderErrText(dir); text != "" {
		return fmt.Errorf("%w (%v); holder stderr: %s", exitErr, err, text)
	}
	return fmt.Errorf("%w (%v)", exitErr, err)
}

// noPidFileErr reports a claude that never wrote its pid status file: either
// it is too old to write one, or it sits on a screen gx can't answer, which
// the error carries for the doctor hint.
func (l ptyLauncher) noPidFileErr(ss *ptySession, waited time.Duration) error {
	rows, scrolled, err := ss.holder.Screen(holder.StartupScrollback)
	if err != nil {
		return fmt.Errorf("%w: no pid status file within %v; screen: (unreadable: %v)",
			agentrunner.ErrMissingCapability, waited, err)
	}
	text := claudeui.ScreenText(scrolled, rows)
	if h, herr := harness.Lookup(harness.Codex); herr == nil && ss.folder.Holds(h.StartupScreen(scrolled, rows)) {
		return fmt.Errorf("%w: %s: no pid status file within %v; screen: %s",
			agentrunner.ErrMissingCapability, harness.FolderAccessBlock, waited, text)
	}
	return fmt.Errorf("%w: no pid status file within %v; screen: %s",
		agentrunner.ErrMissingCapability, waited, text)
}

// launchTick sleeps one poll, failing with what once the holder exited or
// deadline passed.
func (l ptyLauncher) launchTick(ss *ptySession, dir string, deadline time.Time, what string) error {
	select {
	case <-ss.exited:
		if text := holder.HolderErrText(dir); text != "" {
			return fmt.Errorf("pty start: holder exited: %s", text)
		}
		return fmt.Errorf("pty start: holder exited: %s", what)
	case <-time.After(l.poll):
	}
	if time.Now().After(deadline) {
		return fmt.Errorf("pty start: %s within %v", what, l.startTimeout)
	}
	return nil
}

// spawn starts the holder detached, running claude in its pty.
func (l ptyLauncher) spawn(opts agentrunner.StartOptions, dir, sessionID string) (*exec.Cmd, error) {
	holderArgv := l.holder
	if len(holderArgv) == 0 {
		exe, err := os.Executable()
		if err != nil {
			return nil, err
		}
		holderArgv = []string{exe, "agent-holder"}
	}
	kind := ptyKind(opts)
	launch, err := l.launchCommand(opts, dir, sessionID)
	if err != nil {
		return nil, err
	}
	var limit int
	if l.procCap != nil {
		limit = l.procCap()
	}
	args := slices.Concat(holderArgv[1:],
		// The holder takes the session id too, so its cmdline passes the
		// liveness check like the agent's.
		[]string{"--session-id", sessionID, "--harness", string(kind), "--dir", dir},
		proccap.Args(limit),
		[]string{"--", launch.Name},
		launch.Args)
	cmd := exec.Command(holderArgv[0], args...)
	cmd.Dir = opts.Cwd
	cmd.Env = launch.Env
	errFile, err := holder.CreateHolderErr(dir)
	if err != nil {
		return nil, err
	}
	// The child holds its own copy of the file once started.
	defer errFile.Close()
	cmd.Stderr = errFile
	if err := StartDetached(cmd); err != nil {
		return nil, err
	}
	return cmd, nil
}

// argPrompt is the prompt opts puts on the agent's command line, or "" for one
// that is typed. Only a fresh Claude or Codex session takes it there.
func argPrompt(opts agentrunner.StartOptions) string {
	kind := ptyKind(opts)
	if !opts.PromptInArgs || opts.ResumeSessionID != "" || (kind != harness.Claude && kind != harness.Codex) {
		return ""
	}
	return opts.Prompt
}

// launchCommand is the command that runs the agent for opts in its pty.
func (l ptyLauncher) launchCommand(opts agentrunner.StartOptions, dir, sessionID string) (harness.Command, error) {
	kind := ptyKind(opts)
	h, err := harness.Lookup(kind)
	if err != nil {
		return harness.Command{}, err
	}
	args := opts.Args
	if kind == harness.Claude {
		// Only claude takes the statusline settings; another harness's args
		// come from the caller whole.
		if args, err = ptyLaunchArgs(opts.Args, dir, l.allowDialogs, opts.OwnArgs); err != nil {
			return harness.Command{}, err
		}
		if prompt := argPrompt(opts); prompt != "" {
			// First, so no variadic flag takes it as one of its values.
			args = append([]string{prompt}, args...)
		}
	}
	env := slices.Concat(l.env, opts.Env)
	if kind == harness.Codex {
		// The SessionStart hook writes Codex's own session id here.
		env = append(env, harness.CodexSessionEnv(dir)...)
	}
	launchOpts := harness.LaunchOptions{SessionID: sessionID, Args: args, Env: env, Cwd: opts.Cwd, NoteFile: opts.NoteFile, OwnArgs: opts.OwnArgs}
	var launch harness.Command
	if opts.ResumeSessionID != "" {
		// --resume and --session-id fail together, so the agent gets only
		// --resume. The holder still takes --session-id.
		launch, _ = h.Resume(opts.ResumeSessionID, launchOpts)
	} else {
		launch = h.Launch(launchOpts)
	}
	if prompt := argPrompt(opts); prompt != "" && kind == harness.Codex {
		// Last, after every flag the harness adds.
		launch.Args = append(launch.Args, prompt)
	}
	// The harness builds the env from the server's, so removal comes after it.
	// The holder gets this env and hands its own on to the agent.
	launch.Env = withoutEnv(launch.Env, opts.UnsetEnv)
	switch kind {
	case harness.Claude:
		if l.claude != "" {
			launch.Name = l.claude
		}
	case harness.Codex:
		if l.codex != "" {
			launch.Name = l.codex
		}
	}
	return launch, nil
}
