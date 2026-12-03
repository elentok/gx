package claudelogin

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/elentok/gx/server/procgroup"
)

// SignInState is where one sign-in is.
type SignInState string

const (
	SignInStarting  SignInState = "starting"
	SignInLink      SignInState = "link"
	SignInChecking  SignInState = "checking"
	SignInBadCode   SignInState = "bad-code"
	SignInSuccess   SignInState = "success"
	SignInFailed    SignInState = "failed"
	SignInExpired   SignInState = "expired"
	SignInLocked    SignInState = "locked"
	SignInCancelled SignInState = "cancelled"
)

func (s SignInState) open() bool {
	switch s {
	case SignInStarting, SignInLink, SignInChecking, SignInBadCode:
		return true
	}
	return false
}

// SignIn is one run of `claude auth login`.
type SignIn struct {
	// ID is unique across restarts.
	ID    string      `json:"id"`
	State SignInState `json:"state"`
	Link  string      `json:"link,omitempty"`
	// Problem is what Claude said about the code, in SignInBadCode.
	Problem string `json:"problem,omitempty"`
	// Reason is why the sign-in failed.
	Reason string `json:"reason,omitempty"`
	Email  string `json:"email,omitempty"`
	Plan   string `json:"plan,omitempty"`
	// TicketWaiting says a Claude ticket waited for the login when it succeeded.
	TicketWaiting bool `json:"ticketWaiting,omitempty"`
}

var (
	// ErrNoSignIn means no sign-in is open to take the call.
	ErrNoSignIn = errors.New("no Claude sign-in is open")
	// ErrSignInChecking means a code is already being checked.
	ErrSignInChecking = errors.New("a Claude sign-in code is already being checked")
	// ErrSignInKeychainLocked means a code could not be saved.
	ErrSignInKeychainLocked = errors.New("the keychain is locked")
)

// signInArgs and signInEnv keep claude from opening a browser on this machine;
// the settings also cover a BROWSER that the user's own settings set.
var (
	signInArgs = []string{"--settings", `{"env":{"BROWSER":"/usr/bin/true"}}`, "auth", "login"}
	signInEnv  = []string{"BROWSER=/usr/bin/true", "CLAUDE_CODE_FULL_SIGN_IN_LINK=1"}
)

// What `claude auth login` prints.
const (
	signInVisit   = "If the browser didn't open, visit:"
	signInPrompt  = "Paste code here if prompted >"
	signInRefused = "Couldn't log in:"
	signInDone    = "Login successful."
)

// signIns holds the open or last ended sign-in.
type signIns struct {
	// telling orders the changes and their callbacks, so a callback reads the
	// value it is told about. mu guards the fields, and callbacks run outside it.
	telling  sync.Mutex
	mu       sync.Mutex
	run      *signInRun // nil before the first sign-in
	onChange []func()
	file     recordFile
	// recorded is the ID of the sign-in the record file names.
	recorded string
}

// signInRun is one process. signIns.mu guards the fields.
type signInRun struct {
	SignIn
	stdin io.Writer
	pid   int
	// exited is set once the process is reaped: nothing is left to cancel.
	exited bool
	reaped chan struct{}
	// keepRecord leaves the record for the next server start.
	keepRecord bool
	// refusal, lastLine and done are what the output said about the end.
	refusal, lastLine string
	done              bool
}

func (s *signIns) open() bool { return s.run != nil && s.run.State.open() }

// change runs edit under mu, and tells of a new sign-in value.
func (s *signIns) change(edit func()) {
	s.telling.Lock()
	defer s.telling.Unlock()
	s.mu.Lock()
	before := s.value()
	edit()
	after, fns := s.value(), slices.Clone(s.onChange)
	s.mu.Unlock()
	if after == before {
		return
	}
	for _, fn := range fns {
		fn()
	}
}

func (s *signIns) value() SignIn {
	if s.run == nil {
		return SignIn{}
	}
	return s.run.SignIn
}

// Read is the open sign-in, or the last ended one; false before the first.
func (l *Login) Read() (SignIn, bool) {
	l.signIn.mu.Lock()
	defer l.signIn.mu.Unlock()
	return l.signIn.value(), l.signIn.run != nil
}

// SignInOpen reports whether a sign-in is running.
func (l *Login) SignInOpen() bool {
	l.signIn.mu.Lock()
	defer l.signIn.mu.Unlock()
	return l.signIn.open()
}

// OnSignInChange registers fn to run after each change of the sign-in. fn may
// call Read and SignInOpen, but not Start, SubmitCode or Cancel.
func (l *Login) OnSignInChange(fn func()) {
	l.signIn.mu.Lock()
	defer l.signIn.mu.Unlock()
	l.signIn.onChange = append(l.signIn.onChange, fn)
}

// Start starts a sign-in, or returns the open one. With a locked keychain it
// starts no process, and the sign-in it returns is locked.
func (l *Login) Start() (got SignIn, err error) {
	if run, open := l.Read(); open && run.State.open() {
		return run, nil
	}
	locked, err := l.CheckKeychain(l.ctx)
	if err != nil {
		l.log.Warn("Claude sign-in", "err", err)
		err = nil
	}
	s := &l.signIn
	s.change(func() {
		switch {
		case s.open():
		case l.ctx.Err() != nil:
			err = errors.New("the server is stopping")
			return
		case locked:
			s.run = &signInRun{SignIn: SignIn{ID: rand.Text(), State: SignInLocked}, exited: true}
		default:
			var run *signInRun
			if run, err = l.startProcess(); err != nil {
				return
			}
			s.run = run
		}
		got = s.run.SignIn
	})
	return got, err
}

// startProcess starts `claude auth login`. The caller holds signIn.mu.
func (l *Login) startProcess() (*signInRun, error) {
	claude, err := l.lookPath("claude")
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(l.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	run := &signInRun{
		SignIn: SignIn{ID: rand.Text(), State: SignInStarting},
		reaped: make(chan struct{}),
	}
	cmd := exec.Command(claude, signInArgs...)
	cmd.Env, cmd.Dir, cmd.WaitDelay = append(slices.Clone(l.env), signInEnv...), dir, outputDelay
	procgroup.Configure(cmd)
	stdout, stderr := l.signInLines(run), l.signInLines(run)
	cmd.Stdout, cmd.Stderr = stdout, stderr
	if run.stdin, err = cmd.StdinPipe(); err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("claude auth login: %w", err)
	}
	run.pid = cmd.Process.Pid
	if l.signIn.file.write(run.ID, run.pid) {
		l.signIn.recorded = run.ID
	}
	l.signIn.limit(run, l.clock, l.opts)
	// Not in l.checks: Run stops this process itself, before it waits on them.
	go func() {
		// The exit code below says how it ended.
		_ = cmd.Wait()
		stdout.flush()
		stderr.flush()
		l.finishSignIn(run, cmd.ProcessState.ExitCode())
	}()
	return run, nil
}

// limit ends run when it shows no link, or runs, too long. The waits begin
// before it returns, so both count from the start.
func (s *signIns) limit(run *signInRun, clock *Clock, opts Options) {
	noLink, dropNoLink := clock.After(opts.SignInLinkTimeout)
	expired, dropExpired := clock.After(opts.SignInTimeout)
	go func() {
		defer dropNoLink()
		defer dropExpired()
		for {
			select {
			case <-noLink:
				noLink = nil
				s.end(SignInFailed, "Claude showed no sign-in link.", func(r *signInRun) bool {
					return r == run && r.State == SignInStarting
				})
			case <-expired:
				s.end(SignInExpired, "", func(r *signInRun) bool { return r == run })
				return
			case <-run.reaped:
				return
			}
		}
	}()
}

// end moves the open sign-in to state, if match accepts it, and kills its
// process. It returns the sign-in it ended, or nil.
func (s *signIns) end(state SignInState, reason string, match func(*signInRun) bool) (ended *signInRun) {
	s.change(func() {
		if !s.open() || s.run.exited || !match(s.run) {
			return
		}
		ended = s.run
		ended.State, ended.Problem, ended.Reason = state, "", reason
		if state == SignInLocked {
			ended.Link = ""
		}
	})
	if ended != nil {
		procgroup.Stop(ended.pid, outputDelay)
	}
	return ended
}

func anySignIn(*signInRun) bool { return true }

// endIfLocked ends the open sign-in when its code could not be saved.
func (s *signIns) endIfLocked(kc keychain) {
	if kc == keychainShut {
		s.end(SignInLocked, "", anySignIn)
	}
}

// shutdown returns once no sign-in process is left. An open one keeps its
// record, so the next server start says what happened to it.
func (s *signIns) shutdown() {
	var run *signInRun
	s.change(func() {
		if s.run == nil || s.run.exited {
			return
		}
		run = s.run
		if run.State.open() {
			run.State, run.Problem, run.Reason = SignInFailed, "", restartReason
			run.keepRecord = true
		}
	})
	if run == nil {
		return
	}
	// Also for a sign-in that ended already: its stop may still be under way.
	procgroup.Stop(run.pid, outputDelay)
	<-run.reaped
}

// lineWriter hands each whole line of one pipe to line. An unfinished one, such
// as the code prompt, waits for its end or for flush.
type lineWriter struct {
	buf  []byte
	line func(text string, whole bool)
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		text, rest, found := bytes.Cut(w.buf, []byte("\n"))
		if !found {
			return len(p), nil
		}
		w.line(string(text), true)
		w.buf = rest
	}
}

func (w *lineWriter) flush() {
	if len(w.buf) > 0 {
		w.line(string(w.buf), false)
		w.buf = nil
	}
}

// signInLines reads one pipe of run.
func (l *Login) signInLines(run *signInRun) *lineWriter {
	linkNext := false
	return &lineWriter{line: func(text string, whole bool) {
		text = strings.TrimSpace(text)
		// The prompt has no newline, so what follows a code is on its line.
		for strings.HasPrefix(text, signInPrompt) {
			text = strings.TrimSpace(strings.TrimPrefix(text, signInPrompt))
		}
		if text == "" {
			return
		}
		isLink := linkNext
		linkNext = text == signInVisit
		l.signIn.change(func() {
			switch {
			case !run.State.open():
			case isLink:
				// Kept out of lastLine: the link is never a reason.
				if run.State == SignInStarting {
					run.State, run.Link = SignInLink, text
				}
			default:
				run.readLine(text, whole)
			}
		})
	}}
}

// readLine takes one printed line that is not the link.
func (run *signInRun) readLine(text string, whole bool) {
	run.lastLine = text
	switch {
	case strings.HasPrefix(text, signInRefused):
		run.refusal = text
	case strings.HasPrefix(text, signInDone):
		run.done = true
	case whole && (run.State == SignInChecking || run.State == SignInBadCode):
		run.State, run.Problem = SignInBadCode, text
	}
}

// SubmitCode sends the code the user got from the sign-in link.
func (l *Login) SubmitCode(code string) (err error) {
	s := &l.signIn
	var stdin io.Writer
	s.change(func() {
		switch {
		case l.Status().State == StateLocked:
			err = ErrSignInKeychainLocked
		case !s.open() || s.run.State == SignInStarting:
			err = ErrNoSignIn
		case s.run.State == SignInChecking:
			err = ErrSignInChecking
		default:
			s.run.State, s.run.Problem = SignInChecking, ""
			stdin = s.run.stdin
		}
	})
	if err != nil {
		return err
	}
	// Outside the locks: a process that reads nothing must not block Cancel.
	if _, err := io.WriteString(stdin, code+"\n"); err != nil {
		return fmt.Errorf("sending the code to claude auth login: %w", err)
	}
	return nil
}

// Cancel kills the open sign-in and returns once its process is gone. The login
// stays as it was.
func (l *Login) Cancel() error {
	run := l.signIn.end(SignInCancelled, "", anySignIn)
	if run == nil {
		return ErrNoSignIn
	}
	<-run.reaped
	return nil
}

// finishSignIn ends run after its process exited with code.
func (l *Login) finishSignIn(run *signInRun, code int) {
	success := false
	l.signIn.change(func() {
		run.exited = true
		if l.signIn.recorded == run.ID && !run.keepRecord {
			l.signIn.file.remove()
		}
		close(run.reaped)
		switch {
		case !run.State.open():
		case code == 0 && run.done:
			success = true
			run.State, run.Problem = SignInChecking, ""
		default:
			run.State, run.Problem, run.Reason = SignInFailed, "", firstOf(run.refusal, run.lastLine)
		}
	})
	if !success {
		return
	}
	waiting := l.ticketsWaiting != nil && l.ticketsWaiting()
	st := l.checkNewLogin()
	l.signIn.change(func() {
		run.State, run.Email, run.Plan, run.TicketWaiting = SignInSuccess, st.Email, st.Plan, waiting
	})
}

// checkNewLogin checks the login and starts a test request, and returns the
// status the check read.
func (l *Login) checkNewLogin() Status {
	l.mu.Lock()
	older := l.inflight
	l.mu.Unlock()
	// A check already running may have read the login from before the sign-in.
	if older != nil {
		_ = wait(l.ctx, older.done)
	}
	if p := l.join(true); p != nil {
		_ = wait(l.ctx, p.done)
	}
	return l.Status()
}
