package holder_test

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner/screen"
	gxharness "github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/syshealth"
)

// echoChild prints a ready line, then echoes every line it reads.
const echoChild = `printf 'ready\n'; while read -r l; do printf 'got:%s\n' "$l"; done`

// startHolder runs a holder over child in-process and dials it.
func startHolder(t *testing.T, child string) (dir string, c *holder.HolderClient, done <-chan error) {
	t.Helper()
	return startHolderWith(t, holder.HolderOptions{}, child)
}

// startHolderWith is startHolder with holder options and extra args after the
// script, as a launch's flags follow claude's command.
func startHolderWith(t *testing.T, opts holder.HolderOptions, child string, args ...string) (dir string, c *holder.HolderClient, done <-chan error) {
	t.Helper()
	dir = shortTempDir(t)
	errc := make(chan error, 1)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		errc <- holder.RunHarnessHolder(dir, gxharness.Claude, opts, append([]string{"sh", "-c", child, "sh"}, args...))
	}()
	waitFor(t, "holder.sock answers", func() bool {
		var err error
		c, err = holder.DialHolder(dir)
		return err == nil
	})
	t.Cleanup(func() {
		_ = c.Stop()
		<-finished
	})
	return dir, c, errc
}

// pidChild writes a starting pid status file, then sets each status line it
// reads, adding a waitingFor only while waiting, as claude does.
const pidChild = `d="$HOME/.claude/sessions"; mkdir -p "$d"; f="$d/$$.json"; t=$(date +%s)000
printf '{"pid":%s,"startedAt":%s}' $$ "$t" > "$f"; printf 'ready\n'
while read -r s; do
  w=""; [ "$s" = waiting ] && w=',"waitingFor":"input needed"'
  printf '{"pid":%s,"startedAt":%s,"status":"%s"%s}' $$ "$t" "$s" "$w" > "$f.tmp" && mv "$f.tmp" "$f"
  printf 'set:%s\n' "$s"
done`

func TestHolderSocket_StatusCountsTurns(t *testing.T) {
	t.Setenv("HOME", shortTempDir(t))
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	_, c, _ := startHolder(t, pidChild)

	waitForStatus(t, c, gxharness.PidStatus{Status: gxharness.ClaudeStarting}, 0)
	steps := []gxharness.PidStatus{
		{Status: gxharness.ClaudeBusy},
		{Status: gxharness.ClaudeWaiting, WaitingFor: "input needed"},
		{Status: gxharness.ClaudeBusy},
		{Status: gxharness.ClaudeIdle},
	}
	for i, want := range steps {
		if err := c.SendKeys(want.Status + "\r"); err != nil {
			t.Fatal(err)
		}
		waitForStatus(t, c, want, i+1)
	}
}

func waitForStatus(t *testing.T, c *holder.HolderClient, want gxharness.PidStatus, turn int) {
	t.Helper()
	waitFor(t, fmt.Sprintf("status %+v at turn %d", want, turn), func() bool {
		got, n, err := c.Status()
		return err == nil && got != nil && *got == want && n == turn
	})
}

func TestRunHolder_LongAgentDirServesOnAShortSocket(t *testing.T) {
	dir := filepath.Join(shortTempDir(t), strings.Repeat("d", 120))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	sock := holder.SocketPath(dir)
	if len(sock) > 100 {
		t.Fatalf("SocketPath = %q (%d bytes), want at most 100", sock, len(sock))
	}
	finished := make(chan error, 1)
	go func() {
		finished <- holder.RunHarnessHolder(dir, gxharness.Claude, holder.HolderOptions{}, []string{"sh", "-c", echoChild, "sh"})
	}()
	var c *holder.HolderClient
	waitFor(t, "long-dir holder answers", func() bool {
		var err error
		c, err = holder.DialHolder(dir)
		return err == nil
	})
	if err := c.Stop(); err != nil {
		t.Fatal(err)
	}
	if err := <-finished; err != nil {
		t.Fatalf("holder: %v", err)
	}
	if _, err := os.Lstat(sock); !os.IsNotExist(err) {
		t.Errorf("alias socket left behind: %v", err)
	}
}

func TestSocketPath(t *testing.T) {
	short := "/tmp/gxh123/e-01"
	if got, want := holder.SocketPath(short), short+"/holder.sock"; got != want {
		t.Errorf("short dir: got %q, want %q", got, want)
	}
	long := "/" + strings.Repeat("x", 150)
	got := holder.SocketPath(long)
	if got == long+"/holder.sock" || len(got) > 100 {
		t.Errorf("long dir: got %q (%d bytes)", got, len(got))
	}
	if again := holder.SocketPath(long); again != got {
		t.Errorf("not deterministic: %q vs %q", got, again)
	}
	if other := holder.SocketPath(long + "y"); other == got {
		t.Errorf("distinct dirs share socket %q", got)
	}
}

func TestHolderSocket_PingNamesPidsAndStartTimes(t *testing.T) {
	_, c, _ := startHolder(t, echoChild)

	if c.HolderPID() != os.Getpid() {
		t.Errorf("holder pid = %d; want %d", c.HolderPID(), os.Getpid())
	}
	if c.ChildPID() <= 0 || c.ChildPID() == c.HolderPID() {
		t.Fatalf("child pid = %d; want a pid apart from the holder's", c.ChildPID())
	}
	for _, tc := range []struct {
		name string
		pid  int
		got  func() (int64, bool)
	}{
		{"holder", c.HolderPID(), c.HolderStart},
		{"child", c.ChildPID(), c.ChildStart},
	} {
		want, err := syshealth.ProcessStart(tc.pid)
		if err != nil {
			t.Fatalf("%s start from syshealth: %v", tc.name, err)
		}
		got, ok := tc.got()
		if !ok {
			t.Errorf("%s start not known", tc.name)
		} else if got < want-1 || got > want+1 {
			t.Errorf("%s start = %d; want %d within 1s", tc.name, got, want)
		}
	}
}

func TestDialHolder_OldHolderStartTimesNotKnown(t *testing.T) {
	dir := shortTempDir(t)
	ln, err := net.Listen("unix", filepath.Join(dir, holder.HolderSocketFile))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		// Read the request first: replying and closing at once makes the
		// client's write hit a closed socket.
		_, _ = bufio.NewReader(conn).ReadBytes('\n')
		_, _ = conn.Write([]byte(`{"version":1,"ops":["deny-reason"],"pid":4242}` + "\n"))
	}()

	c, err := holder.DialHolder(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c.ChildPID() != 4242 {
		t.Errorf("child pid = %d; want 4242", c.ChildPID())
	}
	if c.HolderPID() != 0 {
		t.Errorf("holder pid = %d; want 0 (not known)", c.HolderPID())
	}
	if _, ok := c.HolderStart(); ok {
		t.Error("holder start reported known for an old holder")
	}
	if _, ok := c.ChildStart(); ok {
		t.Error("child start reported known for an old holder")
	}
}

func TestHolderSocket_CoreOps(t *testing.T) {
	dir, c, done := startHolder(t, echoChild)

	if c.Version() != holder.HolderProtocolVersion {
		t.Errorf("version = %d; want %d", c.Version(), holder.HolderProtocolVersion)
	}
	if !c.Supports(holder.OpDenyReason) {
		t.Error("ping does not list deny-reason")
	}
	waitForScreen(t, c, "ready")
	if err := c.SendKeys("hi\r"); err != nil {
		t.Fatal(err)
	}
	waitForScreen(t, c, "got:hi")

	if err := c.Stop(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("holder: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, holder.ExitCodeFile)); err != nil {
		t.Errorf("no exit code after stop: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, holder.HolderSocketFile)); !os.IsNotExist(err) {
		t.Errorf("holder.sock left behind: %v", err)
	}
}

func TestHolderSocket_NoOptionalOps(t *testing.T) {
	holder.SetHolderOptionalOps(t, nil)
	_, c, _ := startHolder(t, echoChild)

	if c.Supports(holder.OpDenyReason) {
		t.Error("holder with no optional ops reports one supported")
	}
	if err := c.DenyWithReason("no"); err == nil {
		t.Error("holder without deny-reason served it")
	}
	waitForScreen(t, c, "ready")
}

// denyChild sits at a permission prompt; on the first key typed it runs tail.
const denyChild = `d="$HOME/.claude/sessions"; mkdir -p "$d"; f="$d/$$.json"; t=$(date +%s)000
st() { printf '{"pid":%s,"startedAt":%s,"status":"%s"%s}' $$ "$t" "$1" "$2" > "$f.tmp" && mv "$f.tmp" "$f"; }
st waiting ',"waitingFor":"permission prompt"'
stty -icanon min 1; printf 'ready\n'; dd bs=1 count=1 2>/dev/null >/dev/null; stty icanon
`

// Esc idles the prompt; the next line is the reason claude starts on.
const denyGoesIdle = `st idle; read -r l; st busy; printf 'got:%s\n' "$l"; cat >/dev/null`

const denyStaysWaiting = `cat >/dev/null`

func startDenyHolder(t *testing.T, tail string) *holder.HolderClient {
	t.Helper()
	return startDenyHolderWith(t, tail, func(t *testing.T) { t.Setenv("HOME", shortTempDir(t)) })
}

// startDenyHolderWith lets setup choose the HOME the holder runs with.
func startDenyHolderWith(t *testing.T, tail string, setup func(*testing.T)) *holder.HolderClient {
	t.Helper()
	setup(t)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	_, c, _ := startHolder(t, denyChild+tail)
	waitForScreen(t, c, "ready")
	waitForStatus(t, c, gxharness.PidStatus{Status: gxharness.ClaudeWaiting, WaitingFor: "permission prompt"}, 1)
	return c
}

func TestHolderSocket_StatusCarriesOSCState(t *testing.T) {
	c := startDenyHolder(t, `printf '\033]7501;state=working:app=claude\a'; cat >/dev/null`)
	if !c.Supports(holder.OpTurnOSC) {
		t.Fatal("ping does not list the turn-osc marker")
	}
	// denyChild runs the tail after one key.
	if err := c.SendKeys("x"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "status carries the OSC state", func() bool {
		got, err := c.ProgramState()
		return err == nil && got == "working"
	})
	if _, turn, _ := c.Status(); turn < 2 {
		t.Errorf("turn = %d; want the pid status change and the OSC working both counted", turn)
	}
}

// A holder that never sets the rate-limit fields is what an older holder
// looks like on the wire: status still answers, as not limited.
func TestHolderSocket_StatusWithoutRateLimitFieldsIsNotLimited(t *testing.T) {
	_, c, _ := startHolder(t, echoChild)
	waitForScreen(t, c, "ready")
	if _, _, limited, err := c.RateLimitMessage(); err != nil || limited {
		t.Errorf("RateLimitMessage = %v, %v; want not limited", limited, err)
	}
}

func TestHolderSocket_OlderHolderLacksTurnMarker(t *testing.T) {
	holder.SetHolderOptionalOps(t, nil)
	_, c, _ := startHolder(t, echoChild)
	if c.Supports(holder.OpTurnOSC) {
		t.Error("an older holder lists turn-osc")
	}
	waitForScreen(t, c, "ready")
	if _, _, err := c.Status(); err != nil {
		t.Errorf("status on an older holder: %v", err)
	}
}

func TestHolderSocket_DenyReason(t *testing.T) {
	c := startDenyHolder(t, denyGoesIdle)

	stop := make(chan struct{})
	sawIdle := make(chan bool, 1)
	go func() {
		idle := false
		defer func() { sawIdle <- idle }()
		for {
			select {
			case <-stop:
				return
			case <-time.After(5 * time.Millisecond):
			}
			if s, _, err := c.Status(); err == nil && s.Status == gxharness.ClaudeIdle {
				idle = true
			}
		}
	}()
	err := c.DenyWithReason("use rg")
	close(stop)
	if err != nil {
		t.Fatal(err)
	}
	if <-sawIdle {
		t.Error("status showed idle during the op")
	}
	waitForScreen(t, c, "got:use rg")
	if s, _, _ := c.Status(); s == nil || s.Status != gxharness.ClaudeBusy {
		t.Errorf("status after the op = %+v; want busy", s)
	}
}

func TestHolderSocket_DenyReasonIdleTimeout(t *testing.T) {
	holder.SetHolderDenyTimeout(t, 300*time.Millisecond)
	c := startDenyHolder(t, denyStaysWaiting)

	if err := c.DenyWithReason("use rg"); err == nil {
		t.Fatal("deny-reason succeeded with no idle")
	}
}

// vimConfigHome turns vim mode on in the HOME startDenyHolder points at.
func vimConfigHome(t *testing.T) {
	t.Helper()
	home := shortTempDir(t)
	t.Setenv("HOME", home)
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte(`{"editorMode":"vim"}`), 0o600); err != nil {
		t.Fatal(err)
	}
}

// denyVimNormal shows the input box with no INSERT marker once idle, and
// shows the marker after a single `i`.
const denyVimNormal = `stty -icanon -echo min 1; printf '\n❯ \n'; st idle; dd bs=1 count=1 2>/dev/null >/dev/null; printf -- '-- INSERT --\n'; stty icanon; read -r l; st busy; printf 'got:%s\n' "$l"; cat >/dev/null`

func TestHolderSocket_DenyReason_VimNormalGetsIBeforeTheReason(t *testing.T) {
	c := startDenyHolderWith(t, denyVimNormal, vimConfigHome)
	if err := c.DenyWithReason("use rg"); err != nil {
		t.Fatal(err)
	}
	waitForScreen(t, c, "got:use rg")
}

func TestHolderSocket_DenyReason_VimGiveUpFailsTheDenyWithoutTyping(t *testing.T) {
	c := startDenyHolderWith(t, `printf '\n❯ \n'; st idle; read -r l; printf 'got:%s\n' "$l"; cat >/dev/null`, vimConfigHome)
	if err := c.DenyWithReason("use rg"); err == nil {
		t.Fatal("deny-reason succeeded with no INSERT marker")
	}
	screen, _, _ := c.Screen(0)
	if strings.Contains(strings.Join(screen, "\n"), "got:use rg") {
		t.Errorf("reason was typed into NORMAL mode: %q", screen)
	}
}

// With the launch override in effect the person's vim files do not make the
// holder press `i`: the child would read it as the start of the reason.
func TestHolderSocket_DenyReason_OverrideSendsNoStrayI(t *testing.T) {
	vimConfigHome(t)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	opts := holder.HolderOptions{SessionID: "deny-override-no-i"}
	dir, c, _ := startHolderWith(t, opts, denyChild+denyGoesIdle, "--settings", `{"editorMode":"normal"}`)
	waitForScreen(t, c, "ready")
	waitForStatus(t, c, gxharness.PidStatus{Status: gxharness.ClaudeWaiting, WaitingFor: "permission prompt"}, 1)
	if err := c.DenyWithReason("use rg"); err != nil {
		t.Fatal(err)
	}
	waitForScreen(t, c, "got:use rg")
	data, err := os.ReadFile(filepath.Join(dir, holder.HolderLogFile))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "vim probe: unknown") {
		t.Errorf("holder log = %s; want no unknown result", data)
	}
}

// idleThenExit goes idle, then exits on the next line.
const idleThenExit = `st idle; read -r l; exit 3`

func TestHolderSocket_StatusFailsOnceClaudeExits(t *testing.T) {
	// Hold the holder before its wind-down, while holder.sock still answers.
	release := make(chan struct{})
	holder.SetHolderAfterExit(t, func() { <-release })
	c := startDenyHolder(t, idleThenExit)
	defer close(release)
	if err := c.SendKeys("x"); err != nil {
		t.Fatal(err)
	}
	waitForStatus(t, c, gxharness.PidStatus{Status: gxharness.ClaudeIdle}, 2)

	if err := c.SendKeys("quit\r"); err != nil {
		t.Fatal(err)
	}
	var err error
	waitFor(t, "status fails", func() bool {
		var s *gxharness.PidStatus
		s, _, err = c.Status()
		if err == nil && s.Status != gxharness.ClaudeIdle {
			t.Fatalf("status = %+v; want idle until it fails", s)
		}
		return err != nil
	})
	var exited *holder.ClaudeExitedError
	if !errors.As(err, &exited) || exited.Code != 3 {
		t.Errorf("status error = %v; want ClaudeExitedError with code 3", err)
	}
}

// pasteChild turns bracketed paste on, then shows each line it reads with
// control bytes visible.
const pasteChild = `printf '\033[?2004hready\n'; while IFS= read -r l; do printf '%s\n' "$l" | cat -v; done`

func TestHolderSocket_PasteIsBracketed(t *testing.T) {
	_, c, _ := startHolder(t, pasteChild)
	if !c.Supports(holder.OpPaste) {
		t.Fatal("ping does not list paste")
	}
	waitForScreen(t, c, "ready")
	if err := c.Paste("hi"); err != nil {
		t.Fatal(err)
	}
	if err := c.SendKeys("\r"); err != nil {
		t.Fatal(err)
	}
	waitForScreen(t, c, "^[[200~hi^[[201~")
}

// countChild turns bracketed paste on and counts the bytes of the first n it
// reads in raw mode, so a tty line limit can't cut a long input.
const countChild = `stty raw -echo; printf '\033[?2004hready\r\n'; n=$(head -c %d | wc -c | tr -d ' '); stty sane; printf 'count:%%s\n' "$n"; cat >/dev/null`

func TestHolderClient_TypeTextPastesLongText(t *testing.T) {
	long := strings.Repeat("x", 1500)
	pasted := len(long) + len("\x1b[200~\x1b[201~")
	_, c, _ := startHolder(t, fmt.Sprintf(countChild, pasted))
	waitForScreen(t, c, "ready")
	if err := c.TypeText(long); err != nil {
		t.Fatal(err)
	}
	waitForScreen(t, c, fmt.Sprintf("count:%d", pasted))
}

func TestHolderClient_TypeTextSendsShortTextAsKeys(t *testing.T) {
	_, c, _ := startHolder(t, pasteChild)
	waitForScreen(t, c, "ready")
	if err := c.TypeText("hi\r"); err != nil {
		t.Fatal(err)
	}
	waitForScreen(t, c, "hi")
	rows, _, err := c.Screen(10)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(rows, "\n"), "200~") {
		t.Errorf("short text went as a paste: %q", rows)
	}
}

// rawChild turns bracketed paste on, reads n bytes raw and shows the start of
// them, control bytes visible and line breaks as N.
const rawChild = `stty raw -echo; printf '\033[?2004hready\r\n'; got=$(head -c %d | head -c 30 | cat -v | tr '\n' N); stty sane; printf 'got:%%s\n' "$got"; cat >/dev/null`

func TestHolderClient_TypeTextTypesTheCommandOfALongPaste(t *testing.T) {
	args := strings.Repeat("x", 600)
	const start, end = "\x1b[200~", "\x1b[201~"
	tests := []struct {
		name, text string
		codex      bool
		person     bool
		sent       int // bytes past text's own
		want       string
	}{
		{"space after the command", "/cmd " + args, false, false, len(start + end), "got:/cmd ^[[200~xxx"},
		{"line break after the command", "/cmd\n" + args, false, false, len(start + end), "got:/cmd^[[200~Nxxx"},
		{"a person's text", "/plug:cmd " + args, false, true, len(start + end), "got:/plug:cmd ^[[200~xxx"},
		{"a path", "/Users/x/file " + args, false, false, len(start + end), "got:^[[200~/Users/x/file xxx"},
		{"not claude", "/cmd " + args, true, false, len(start + end), "got:^[[200~/cmd xxx"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			child := fmt.Sprintf(rawChild, len(tt.text)+tt.sent)
			var c *holder.HolderClient
			if tt.codex {
				// A harness with no pid status file, as Codex.
				var finished chan struct{}
				c, finished = startTestHolder(t, shortTempDir(t), settableHarness{w: &settableWatcher{}}, []string{"sh", "-c", child})
				t.Cleanup(func() {
					_ = c.Stop()
					<-finished
				})
			} else {
				_, c, _ = startHolder(t, child)
			}
			waitForScreen(t, c, "ready")
			typeText := c.TypeTextBy
			if tt.person {
				typeText = c.TypePersonTextBy
			}
			if err := typeText(tt.text, false); err != nil {
				t.Fatal(err)
			}
			waitForScreen(t, c, tt.want)
			want := int64(0)
			if tt.person {
				want = 1
			}
			if n, _, err := c.PersonInputs(); err != nil || n != want {
				t.Errorf("PersonInputs = %d, %v; want %d", n, err, want)
			}
		})
	}
}

func TestHolderClient_TypeTextWithoutPasteOpSendsKeys(t *testing.T) {
	holder.SetHolderOptionalOps(t, nil)
	_, c, _ := startHolder(t, echoChild)
	waitForScreen(t, c, "ready")
	long := strings.Repeat("y", 600)
	if err := c.TypeText(long + "\r"); err != nil {
		t.Fatal(err)
	}
	waitForScreen(t, c, "got:yyyy")
}

// dimChild prints "dimmed" with the SGR dim attribute on, then idles.
const dimChild = `printf '\033[2mdimmed\033[0m\n'; cat >/dev/null`

func TestHolderSocket_StyledScreen(t *testing.T) {
	_, c, _ := startHolder(t, dimChild)
	if !c.Supports(holder.OpScreenStyled) {
		t.Fatal("ping does not list screen-styled")
	}
	waitForScreen(t, c, "dimmed")

	rows, err := c.StyledScreen()
	if err != nil {
		t.Fatal(err)
	}
	styled := strings.Join(rows, "\n")
	if !strings.Contains(styled, "\x1b[") || !strings.Contains(styled, "2") || !strings.Contains(styled, "dimmed") {
		t.Errorf("styled screen has no SGR dim span: %q", styled)
	}
	plain, _, err := c.Screen(0)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(plain, "\n"), "\x1b") {
		t.Errorf("plain screen carries escape codes: %q", plain)
	}
}

func waitForScreen(t *testing.T, c *holder.HolderClient, want string) {
	t.Helper()
	waitFor(t, "the screen shows "+want, func() bool {
		rows, _, err := c.Screen(10)
		return err == nil && strings.Contains(strings.Join(rows, "\n"), want)
	})
}

type timeoutErr struct{}

func (timeoutErr) Error() string   { return "i/o timeout" }
func (timeoutErr) Timeout() bool   { return true }
func (timeoutErr) Temporary() bool { return true }

func TestHolderClient_DialTimingOutTwiceThenAnswering_Succeeds(t *testing.T) {
	_, c, _ := startHolder(t, echoChild)
	fails := 2
	holder.SetHolderDial(t, func(network, addr string, d time.Duration) (net.Conn, error) {
		if fails > 0 {
			fails--
			return nil, &net.OpError{Op: "dial", Err: timeoutErr{}}
		}
		return net.DialTimeout(network, addr, d)
	})
	if _, _, err := c.Status(); err != nil {
		t.Fatalf("Status after two slow dials = %v; want nil", err)
	}
	if fails != 0 {
		t.Fatalf("dial failures left = %d; want the call to have retried through them", fails)
	}
}

func TestHolderClient_DialNeverAnswering_ReturnsUnreachable(t *testing.T) {
	_, c, _ := startHolder(t, echoChild)
	holder.SetHolderDial(t, func(string, string, time.Duration) (net.Conn, error) {
		return nil, &net.OpError{Op: "dial", Err: timeoutErr{}}
	})
	if _, _, err := c.Status(); !errors.Is(err, holder.ErrHolderUnreachable) {
		t.Fatalf("Status = %v; want ErrHolderUnreachable", err)
	}
}

func TestHolderClient_UnreachableStatusDialsEnv_FailsFirstStatusCallsThenWorks(t *testing.T) {
	_, c, _ := startHolder(t, echoChild)
	holder.ResetUnreachableStatusDials(t)
	t.Setenv(holder.UnreachableStatusDialsEnv, "2")
	if _, _, err := c.Status(); err != nil {
		t.Fatalf("Status before arming = %v; want nil (launch-time calls are not dropped)", err)
	}
	holder.ArmUnreachableStatusDials()
	for i := range 2 {
		if _, _, err := c.Status(); !errors.Is(err, holder.ErrHolderUnreachable) {
			t.Fatalf("Status %d = %v; want ErrHolderUnreachable", i, err)
		}
	}
	if _, _, err := c.Status(); err != nil {
		t.Fatalf("Status after the knob ran out = %v; want nil", err)
	}
}

func TestHolderClient_DialRefused_FailsWithoutRetry(t *testing.T) {
	_, c, _ := startHolder(t, echoChild)
	calls := 0
	holder.SetHolderDial(t, func(string, string, time.Duration) (net.Conn, error) {
		calls++
		return nil, errors.New("connection refused")
	})
	err := c.Stop()
	if err == nil || errors.Is(err, holder.ErrHolderUnreachable) || calls != 1 {
		t.Fatalf("Stop = %v after %d dials; want a plain error after one", err, calls)
	}
}

// shortTempDir keeps holder.sock under the unix socket path limit, which a
// t.TempDir path can exceed on macOS.
func shortTempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "gxh")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

// denySlowIdle goes idle only after a pause, so the deny-reason step lasts
// long enough to act in the middle of it. The second line is what the held
// attach input reads as.
const denySlowIdle = `sleep 0.3; st idle; read -r l; st busy; printf 'got:%s\n' "$l"; read -r m; printf 'then:%s\n' "$m"; cat >/dev/null`

func TestHolderSocket_DenyReasonLocksKeysAndHoldsAttachInput(t *testing.T) {
	c := startDenyHolder(t, denySlowIdle)
	a, err := c.Attach()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close() })

	denied := make(chan error, 1)
	go func() { denied <- c.DenyWithReason("use rg") }()
	// An empty keys op writes nothing, so it probes the lock without typing.
	waitFor(t, "keys refused during the step", func() bool {
		return errors.Is(c.SendKeys(""), holder.ErrHolderDenyBusy)
	})
	if err := a.Paste("held"); err != nil {
		t.Fatal(err)
	}
	if err := a.SendKey(screen.Key{Code: '\r'}); err != nil {
		t.Fatal(err)
	}
	if err := c.SendKeys("q"); !errors.Is(err, holder.ErrHolderDenyBusy) {
		t.Fatalf("keys during the step = %v; want ErrHolderDenyBusy", err)
	}
	if err := <-denied; err != nil {
		t.Fatal(err)
	}
	// The reason reaches the child first, then the held input in order.
	waitForScreen(t, c, "got:use rg")
	waitForScreen(t, c, "then:held")
	if err := c.SendKeys(""); err != nil {
		t.Fatalf("keys after the step = %v; want accepted", err)
	}
}

func TestHolderSocket_SecondDenyReasonDuringStepIsBusy(t *testing.T) {
	c := startDenyHolder(t, denySlowIdle)
	denied := make(chan error, 1)
	go func() { denied <- c.DenyWithReason("use rg") }()
	waitFor(t, "keys refused during the step", func() bool {
		return errors.Is(c.SendKeys(""), holder.ErrHolderDenyBusy)
	})
	if err := c.DenyWithReason("other"); !errors.Is(err, holder.ErrHolderDenyBusy) {
		t.Fatalf("second deny-reason = %v; want ErrHolderDenyBusy", err)
	}
	if err := <-denied; err != nil {
		t.Fatal(err)
	}
	waitForScreen(t, c, "got:use rg")
}
