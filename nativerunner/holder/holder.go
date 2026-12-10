package holder

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/agentrunner/screen"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/syshealth"
)

// Files the holder keeps in a pty agent directory.
const (
	RawLogFile = "raw.log"
	// HolderLogFile is the holder's own log (JSON lines): the vim probe's
	// decisions while it types a deny reason.
	HolderLogFile = "holder.log"
	ScreenFile    = "screen.txt"
	// LastScreenFile is the last screen as styled ANSI rows.
	LastScreenFile = "last-screen.ansi"
	ExitCodeFile   = "exit-code"
)

// TrustKeyRepeat spaces trust dialog keys so claude redraws the cursor
// before the next key is chosen from the screen.
const TrustKeyRepeat = 500 * time.Millisecond

// StartupScrollback is how many scrolled-off rows a startup screen rule
// reads besides the visible screen.
const StartupScrollback = 50

// AgentSessionEnv carries the gx session id into the child's env.
const AgentSessionEnv = "GX_AGENT_SESSION"

// The pty is wide so claude's TUI wraps as little as possible.
const (
	HolderCols = 200
	HolderRows = 50
)

// holderFlushTimeout bounds the wait for the last pty output after the child
// exits: a grandchild that inherited the tty can keep it open forever.
const holderFlushTimeout = time.Second

// holderAfterExit runs once the child has exited, before the final read; tests
// hold the holder there.
var holderAfterExit = func() {}

// RunHolder runs a claude holder; see RunHarnessHolder.
func RunHolder(dir string, argv []string) error {
	return RunHarnessHolder(dir, harness.Claude, HolderOptions{}, argv)
}

// HolderOptions are a holder's optional parts.
type HolderOptions struct {
	// GXSession, when set, goes into the child's env as AgentSessionEnv.
	GXSession string
	// SessionID is the agent's session id, the key of the vim probe's memory
	// of the launch.
	SessionID string
	// Cols and Rows size the pty; zero means HolderCols and HolderRows.
	Cols, Rows int
	// Trust answers the harness's trust dialog while the child starts.
	Trust bool
	// AnswerDaemon answers Codex's incompatible-feature-settings dialog, which
	// gx's own launch flags cause; set for Codex holders by RunHarnessHolder.
	AnswerDaemon bool
	// ProcCap is the process limit the child's tree runs under; zero is none.
	ProcCap int
	// HoldInput makes gx own the input from launch until the first batch ends.
	HoldInput bool
	// CodexAppServer runs the Codex TUI against a private App Server.
	CodexAppServer bool
	// Env (KEY=VALUE) is appended to the child's env.
	Env []string
	// readHook is the server's, for test holders; see EnableResizeBeforeRead.
	readHook func(*frameHub) error
}

func (o HolderOptions) size() (cols, rows int) {
	cols, rows = o.Cols, o.Rows
	if cols <= 0 {
		cols = HolderCols
	}
	if rows <= 0 {
		rows = HolderRows
	}
	return cols, rows
}

// RunHarnessHolder runs argv in a pty, appends its output to raw.log in dir
// and feeds it to a screen, while kind's harness watches the child. Once the
// child exits it saves the last screen and the exit code to dir and returns.
// The caller starts the holder in its own session, so it outlives whoever
// launched it.
func RunHarnessHolder(dir string, kind agentrunner.Kind, opts HolderOptions, argv []string) error {
	if len(argv) == 0 {
		return errors.New("agent-holder: no command to run")
	}
	h, err := harness.Lookup(kind)
	if err != nil {
		return err
	}
	opts.AnswerDaemon = kind == harness.Codex
	return runHolder(dir, h, opts, argv)
}

func runHolder(dir string, h harness.Harness, opts HolderOptions, argv []string) error {
	rawLog, err := os.OpenFile(filepath.Join(dir, RawLogFile), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer rawLog.Close()
	logFile, err := os.OpenFile(filepath.Join(dir, HolderLogFile), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer logFile.Close()
	// The probe reads the holder's own env, which is the child's.
	harness.NoteLaunchedArgs(opts.SessionID, argv[1:], nil)

	// Set before the child starts so the agent and its tests inherit it. A
	// failure launches uncapped: the cap is a safety net, not a gate.
	procCap := applyProcCap(opts.ProcCap, slog.New(slog.NewJSONHandler(logFile, nil)))

	cols, rows := opts.size()
	ptmx, tty, err := pty.Open()
	if err != nil {
		return err
	}
	defer ptmx.Close()
	// Fd makes reads blocking, so Close never waits on the reader, which a
	// grandchild still holding the tty keeps blocked.
	_ = ptmx.Fd()
	// The screen answers the child's terminal queries and encodes attach
	// input, so the child gets a real terminal's replies.
	scr := screen.NewScreenWithReplies(cols, rows, ptmx)
	defer scr.Close()
	if err := pty.Setsize(ptmx, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)}); err != nil {
		_ = tty.Close()
		return err
	}
	sock := SocketPath(dir)
	if err := prepareSocketDir(sock); err != nil {
		_ = tty.Close()
		return err
	}
	// A crashed holder's socket at a long path's alias would stop the bind.
	if sock != filepath.Join(dir, HolderSocketFile) {
		_ = os.Remove(sock)
	}
	ln, err := net.Listen("unix", sock)
	if err != nil {
		_ = tty.Close()
		if errors.Is(err, syscall.EINVAL) {
			// bind reports an over-long path as a bare EINVAL.
			return fmt.Errorf("%w (unix socket path is %d bytes; the OS caps it near 100)", err, len(sock))
		}
		return err
	}
	// Closing the listener removes holder.sock, so no stale socket outlives
	// the holder.
	defer ln.Close()
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = tty, tty, tty
	cmd.Env = append(terminalEnv(os.Environ()), opts.Env...)
	cmd.Env = append(cmd.Env, procCap)
	// One dir, two readers (see SetAskDir below). The child reads it from its
	// env so the ask hook can leave its marker in dir/ask-holds.
	cmd.Env = append(cmd.Env, harness.AskHoldDirEnv+"="+dir)
	if opts.GXSession != "" {
		cmd.Env = append(cmd.Env, AgentSessionEnv+"="+opts.GXSession)
	}
	var appDone <-chan struct{}
	stopApp := func() {}
	if opts.CodexAppServer {
		stop, done, err := startCodexAppServer(dir, cmd, logFile)
		if err != nil {
			_ = tty.Close()
			_, _ = fmt.Fprintln(logFile, err)
			_ = os.WriteFile(filepath.Join(dir, ExitCodeFile), []byte("1\n"), 0o600)
			return err
		}
		defer stop()
		stopApp = stop
		appDone = done
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	spawned := time.Now()
	if err := cmd.Start(); err != nil {
		_ = tty.Close()
		return err
	}
	// A gxfixture holder dies with the test binary that owns it (the child is
	// its own session leader, so its group is its pid).
	syshealth.WatchOwnerFromEnv(func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		stopApp()
		os.Exit(1)
	})
	// A failed read leaves the start unset; ping still answers.
	holderStart, _ := syshealth.ProcessStart(os.Getpid())
	childStart, _ := syshealth.ProcessStart(cmd.Process.Pid)
	exited := make(chan struct{})
	watcher, err := h.Watch(cmd.Process.Pid, spawned, scr, exited)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		_ = tty.Close()
		return err
	}
	// One dir, two readers (see AskHoldDirEnv above). The watcher runs in
	// this process, whose own env does not carry the dir (only cmd.Env
	// does), so it is told directly to look for the hook's marker.
	if w, ok := watcher.(harness.AskDirSetter); ok {
		w.SetAskDir(dir)
	}
	pid, _ := watcher.(harness.PidStatusWatcher)
	composer := newComposerSeen(h)
	srv := &holderServer{
		composer:    composer,
		scr:         scr,
		ptmx:        ptmx,
		proc:        cmd.Process,
		holderStart: holderStart,
		childStart:  childStart,
		pid:         pid,
		watcher:     watcher,
		name:        newDisplayName(h, watcher),
		session:     opts.SessionID,
		log:         slog.New(slog.NewJSONHandler(logFile, nil)),
		frames: newFrameHub(scr, cols, rows, func(cols, rows int) error {
			// The screen first, so it already has the new size when the child
			// redraws for it.
			scr.Resize(cols, rows)
			return pty.Setsize(ptmx, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
		}),
		readHook: opts.readHook,
		ops:      holderOptionalOps,
		exited:   exited,
		finished: make(chan struct{}),
	}
	var appWatchDone chan struct{}
	if appDone != nil {
		appWatchDone = make(chan struct{})
		go func() {
			defer close(appWatchDone)
			select {
			case <-exited:
			case <-appDone:
				_ = os.WriteFile(filepath.Join(dir, CodexAppLostFile), nil, 0o600)
				srv.stop()
			}
		}()
	}
	watcher.OnChange(srv.changes.notify)
	if opts.HoldInput {
		srv.frames.holdLaunch()
	}
	// Runs before ln.Close, so watch streams get their exit before the
	// socket goes.
	defer srv.finish()
	go srv.serve(ln)
	if opts.Trust || opts.AnswerDaemon {
		go answerStartupDialogs(h, scr, ptmx, watcher, exited, opts.Trust)
	}
	output := make(outputSignal, 1)
	go srv.frames.run(output, srv.finished)
	copied := make(chan struct{})
	go func() {
		defer close(copied)
		_, _ = io.Copy(io.MultiWriter(rawLog, scr, output, srv.name, composer, &programStatus{ptmx: ptmx, watcher: watcher}, &srv.changes), ptmx)
	}()

	exitCode, waitErr := waitChild(cmd.Process.Pid)
	srv.exitCode = exitCode
	close(srv.exited)
	if appWatchDone != nil {
		<-appWatchDone
		// The TUI can exit before the watcher sees the lost socket.
		select {
		case <-appDone:
			_ = os.WriteFile(filepath.Join(dir, CodexAppLostFile), nil, 0o600)
		default:
		}
	}
	stopApp()
	holderAfterExit()
	// The holder keeps its own tty fd open until now: on macOS the child's
	// last output is dropped once every tty fd is closed, so it is read out
	// of the pty before the holder lets go.
	deadline := time.Now().Add(holderFlushTimeout)
	for unread(tty) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	_ = tty.Close()
	select {
	case <-copied:
	case <-time.After(holderFlushTimeout):
	}

	if waitErr != nil {
		return waitErr
	}
	if err := os.WriteFile(filepath.Join(dir, ScreenFile), []byte(strings.Join(scr.Rows(), "\n")+"\n"), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, LastScreenFile), []byte(strings.Join(scr.StyledRows(), "\n")+"\n"), 0o644); err != nil {
		return err
	}
	// ExitCode is -1 for a child killed by a signal.
	code := strconv.Itoa(srv.exitCode)
	return os.WriteFile(filepath.Join(dir, ExitCodeFile), []byte(code+"\n"), 0o644)
}

// waitChild waits for the child pid to exit and returns its exit code, -1 for
// a child killed by a signal. It resumes the child each time it stops: the
// child leads its own session with no shell to fg it, so a ctrl+z would
// leave it stopped for good.
func waitChild(pid int) (int, error) {
	for {
		var ws syscall.WaitStatus
		_, err := syscall.Wait4(pid, &ws, syscall.WUNTRACED, nil)
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if err != nil {
			return -1, err
		}
		// On BSD, Go reports a SIGSTOP stop as Continued, not Stopped.
		// Without WCONTINUED, Wait4 never reports a real continue.
		if ws.Stopped() || ws.Continued() {
			_ = syscall.Kill(-pid, syscall.SIGCONT)
			continue
		}
		return ws.ExitStatus(), nil
	}
}

// terminalEnv is env with the TERM and COLORTERM of the holder's screen, the
// child's terminal, in place of whatever the server had: launchd gives it no
// TERM at all, and without one the child prints no colors.
func terminalEnv(env []string) []string {
	env = slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
		return strings.HasPrefix(kv, "TERM=") || strings.HasPrefix(kv, "COLORTERM=")
	})
	return append(env, "TERM=xterm-256color", "COLORTERM=truecolor")
}

// answerStartupDialogs types the startup dialogs' keys until the child is past
// starting up. As in Pty.Start, keys repeat while the dialog stays up, since
// claude drops a key typed before it reads input. Without trust only the
// daemon dialog is answered: gx's own launch flags cause it, so it is never the
// person's to decide, and its digit goes in once, since a repeat would land in
// the prompt after the dialog closed.
func answerStartupDialogs(h harness.Harness, scr *screen.Screen, keys io.Writer, watcher harness.Watcher, exited <-chan struct{}, trust bool) {
	var next time.Time
	daemonAnswered := false
	settling := false
	// gx starts no holder with --trust for a restricted launch, so the zero
	// value, which leaves that dialog alone, is the only one needed here.
	var folder harness.FolderAccess
	for {
		st := watcher.Status()
		if st.State != harness.Starting && st.Blocked != harness.BlockedDialog {
			return
		}
		if !daemonAnswered && !time.Now().Before(next) {
			// The zero FolderAccess never errors.
			startup, _ := folder.Answer(h.StartupScreen(scr.ScrollbackTail(StartupScrollback), scr.Rows()))
			if startup.Dialog == harness.DaemonDialog || trust && startup.Dialog != harness.NoDialog {
				if startup.Settle > 0 && !settling {
					// Let a key-refusing dialog open before its first key.
					settling = true
					next = time.Now().Add(startup.Settle)
				} else {
					if _, err := io.WriteString(keys, startup.Key); err != nil {
						return
					}
					next = time.Now().Add(max(TrustKeyRepeat, startup.Settle))
					daemonAnswered = startup.Dialog == harness.DaemonDialog
				}
			}
		}
		select {
		case <-exited:
			return
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// programStatus makes the holder the child's terminal for OSC 7501, whatever
// the harness: it answers each probe on the pty and hands each report to the
// watcher.
type programStatus struct {
	parser  harness.ProgramStatusParser
	ptmx    io.Writer
	watcher harness.Watcher
}

func (s *programStatus) Write(p []byte) (int, error) {
	probes, reports := s.parser.Feed(p)
	for range probes {
		_, _ = io.WriteString(s.ptmx, harness.ProgramStatusProbe)
	}
	for _, r := range reports {
		s.watcher.Program(r)
	}
	return len(p), nil
}

// composerSeen is the per-session Composer seen flag: set when the harness's
// scanner sees the composer in the raw output, never cleared. The scan stops
// once it is set.
type composerSeen struct {
	scanner harness.ComposerScanner
	flag    atomic.Bool
}

func newComposerSeen(h harness.Harness) *composerSeen {
	c := &composerSeen{}
	if s, ok := h.(harness.ComposerScanning); ok {
		c.scanner = s.NewComposerScanner()
	}
	return c
}

func (c *composerSeen) Write(p []byte) (int, error) {
	if c.scanner != nil && !c.flag.Load() && c.scanner.Feed(p) {
		c.flag.Store(true)
	}
	return len(p), nil
}

func (c *composerSeen) seen() bool { return c.flag.Load() }

// ready is the watcher's ready signal, else the Composer seen flag. Neither
// counts while the session is Blocked or the usage limit menu is up.
func (h *holderServer) ready() harness.ReadySignal {
	if r := h.watcher.Ready(); r != "" {
		return r
	}
	menuOpen := h.pid != nil && h.pid.MenuOpen()
	if h.composer.seen() && h.watcher.Status().State != harness.Blocked && !menuOpen {
		return harness.ReadyComposer
	}
	return ""
}

// displayNameTail is how much earlier output displayName keeps, so a title
// split across two reads is still seen whole.
const displayNameTail = 1024

func newDisplayName(h harness.Harness, watcher harness.Watcher) *displayName {
	d := &displayName{read: h.DisplayName}
	if tw, ok := watcher.(harness.TitleWatcher); ok {
		d.onTitle = tw.Title
	}
	return d
}

// displayName keeps the harness's Display name of the child's output.
type displayName struct {
	read func(raw []byte) (string, bool)
	// onTitle, when set, takes each new raw title, for a watcher that reads it.
	onTitle func(title string)
	mu      sync.Mutex
	tail    []byte
	name    string
	title   string
}

func (d *displayName) Write(p []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	buf := append(d.tail, p...)
	if name, ok := d.read(buf); ok {
		d.name = name
	}
	if title, ok := screen.Title(buf); ok && d.onTitle != nil && title != d.title {
		d.title = title
		d.onTitle(title)
	}
	d.tail = bytes.Clone(buf[max(len(buf)-displayNameTail, 0):])
	return len(p), nil
}

func (d *displayName) get() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.name
}

// unread reports whether the child wrote output the holder has not read yet.
func unread(tty *os.File) bool {
	n, err := unix.IoctlGetInt(int(tty.Fd()), unix.TIOCOUTQ)
	return err == nil && n > 0
}
