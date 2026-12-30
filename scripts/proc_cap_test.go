package scripts_test

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// runProcCap runs scripts/proc-cap with a ps stub that reports 10 processes, so
// the cap is 10 plus the headroom. headroom "" leaves GX_PROC_HEADROOM unset.
func runProcCap(t *testing.T, headroom string, args ...string) (string, int) {
	t.Helper()
	return runWithProcCap(t, "seq 10", headroom, nil, args...)
}

func runWithProcCap(t *testing.T, ps, headroom string, setup []string, args ...string) (string, int) {
	t.Helper()
	script, err := filepath.Abs("proc-cap")
	if err != nil {
		t.Fatal(err)
	}
	stubs := t.TempDir()
	if err := os.WriteFile(filepath.Join(stubs, "ps"), []byte("#!/usr/bin/env bash\n"+ps+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(script, args...)
	if len(setup) > 0 {
		cmd = exec.Command("bash", append(setup, append([]string{script}, args...)...)...)
	}
	cmd.Env = []string{"PATH=" + stubs + ":" + os.Getenv("PATH"), "HOME=" + t.TempDir()}
	if headroom != "" {
		cmd.Env = append(cmd.Env, "GX_PROC_HEADROOM="+headroom)
	}
	out, err := cmd.CombinedOutput()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out)), code
}

func TestProcCap_BlockedProcessListRequiresInheritedHardCap(t *testing.T) {
	skipIfHardLimitBelow(t, 810)
	for _, tc := range []struct {
		name, marker, want string
		code               int
	}{
		{"matching cap", "810", "810", 0},
		{"no marker", "", "no gx launch cap is in force", 2},
		{"wrong cap", "811", "no gx launch cap is in force", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setup := []string{"-c", `ulimit -u 810 && GX_INHERITED_PROC_CAP=$1 exec "${@:2}"`, "bash", tc.marker}
			out, code := runWithProcCap(t, "exit 1", "", setup, "bash", "-c", "ulimit -S -u")
			if code != tc.code || !strings.Contains(out, tc.want) {
				t.Fatalf("proc-cap exit %d, output %q, want %d and %q", code, out, tc.code, tc.want)
			}
		})
	}
}

func skipIfHardLimitBelow(t *testing.T, want int) {
	t.Helper()
	out, err := exec.Command("sh", "-c", "ulimit -H -u").Output()
	if err != nil {
		t.Fatal(err)
	}
	s := strings.TrimSpace(string(out))
	if s == "unlimited" {
		return
	}
	hard, err := strconv.Atoi(s)
	if err != nil {
		t.Fatal(err)
	}
	if hard < want {
		t.Skipf("hard process limit %d is below the %d this case expects", hard, want)
	}
}

func TestProcCap_DefaultHeadroomIs800(t *testing.T) {
	skipIfHardLimitBelow(t, 810)
	out, code := runProcCap(t, "", "sh", "-c", "ulimit -S -u")
	if code != 0 || out != "810" {
		t.Fatalf("soft limit = %q (exit %d), want 810", out, code)
	}
}

func TestProcCap_HeadroomCanBeOverridden(t *testing.T) {
	out, code := runProcCap(t, "5", "sh", "-c", "ulimit -S -u")
	if code != 0 || out != "15" {
		t.Fatalf("soft limit = %q (exit %d), want 15", out, code)
	}
}

func TestProcCap_GivesTheCommandATempStateDir(t *testing.T) {
	out, code := runProcCap(t, "", "sh", "-c", `echo "$XDG_STATE_HOME"; test -d "$XDG_STATE_HOME" && : >"$XDG_STATE_HOME/left"; exit 3`)
	if code != 3 {
		t.Fatalf("exit = %d, want 3\n%s", code, out)
	}
	if out == "" {
		t.Fatal("XDG_STATE_HOME is empty")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("state dir %q is still there: %v", out, err)
	}
}

// startReading runs a bash child under proc-cap, and returns once it has echoed
// a first line, so that its traps are set.
func startReading(t *testing.T, child string) (*exec.Cmd, io.Writer, *bufio.Scanner) {
	t.Helper()
	script, err := filepath.Abs("proc-cap")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, script, "bash", "-c", child)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	// Closing stdin ends a child that never got the signal.
	stopClose := context.AfterFunc(ctx, func() { _ = stdin.Close() })
	t.Cleanup(func() {
		stopClose()
		_ = stdin.Close()
	})
	if _, err := io.WriteString(stdin, "ready\n"); err != nil {
		t.Fatal(err)
	}
	lines := bufio.NewScanner(stdout)
	if !lines.Scan() || lines.Text() != "ready" {
		t.Fatalf("first line = %q, want ready (%v)", lines.Text(), lines.Err())
	}
	return cmd, stdin, lines
}

func TestProcCap_PassesSignalsOnAndKeepsStdin(t *testing.T) {
	version := exec.Command("bash", "-c", `echo "${BASH_VERSINFO[0]}"`)
	version.Env = os.Environ()
	major, err := version.Output()
	if err != nil {
		t.Fatal(err)
	}
	for name, sig := range map[string]syscall.Signal{"INT": syscall.SIGINT, "TERM": syscall.SIGTERM} {
		t.Run(name, func(t *testing.T) {
			if signal.Ignored(sig) {
				t.Skipf("the test runner inherited SIG%s ignored", name)
			}
			childSignal := name
			if strings.TrimSpace(string(major)) == "3" {
				// Bash 3.2 cannot restore INT in background children.
				childSignal = "TERM"
			}
			cmd, _, lines := startReading(t, `trap 'echo "$XDG_STATE_HOME"; exit 7' `+childSignal+`; read line; echo "$line"; read line`)
			if err := cmd.Process.Signal(sig); err != nil {
				t.Fatal(err)
			}
			if !lines.Scan() {
				t.Fatalf("child did not get SIG%s: %v", name, lines.Err())
			}
			state := lines.Text()
			var exit *exec.ExitError
			if err := cmd.Wait(); !errors.As(err, &exit) || exit.ExitCode() != 7 {
				t.Fatalf("wait = %v, want exit 7", err)
			}
			if _, err := os.Stat(state); state == "" || !os.IsNotExist(err) {
				t.Fatalf("state dir %q is still there: %v", state, err)
			}
		})
	}
}

// The child gets a group-wide QUIT by itself, and a second one breaks its
// goroutine dump.
func TestProcCap_DoesNotPassQuitOn(t *testing.T) {
	if signal.Ignored(syscall.SIGQUIT) {
		t.Skip("the test runner inherited SIGQUIT ignored")
	}
	// TERM too: it is what bash 3.2 forwards instead of QUIT.
	cmd, stdin, scanner := startReading(t, `trap 'echo signalled; exit 7' QUIT TERM; read line; echo "$line"; read line; echo "$line"`)
	lines := make(chan string)
	go func() {
		defer close(lines)
		for scanner.Scan() {
			lines <- scanner.Text()
		}
	}()
	if err := cmd.Process.Signal(syscall.SIGQUIT); err != nil {
		t.Fatal(err)
	}
	// Only silence shows that nothing was forwarded, so it needs a window.
	select {
	case got := <-lines:
		t.Fatalf("after SIGQUIT the child printed %q, want it still reading", got)
	case <-time.After(300 * time.Millisecond):
	}
	if _, err := io.WriteString(stdin, "more\n"); err != nil {
		t.Fatal(err)
	}
	if got := <-lines; got != "more" {
		t.Errorf("second line = %q, want more", got)
	}
	for range lines {
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Errorf("wait = %v", err)
	}
}

func TestProcCap_HelpNamesTheDefault(t *testing.T) {
	out, code := runProcCap(t, "", "--help")
	if code != 0 || !strings.Contains(out, "800") {
		t.Fatalf("help (exit %d) does not name 800:\n%s", code, out)
	}
}
