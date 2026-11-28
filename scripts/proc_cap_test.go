package scripts_test

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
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
	script, err := filepath.Abs("proc-cap")
	if err != nil {
		t.Fatal(err)
	}
	stubs := t.TempDir()
	ps := "#!/usr/bin/env bash\nseq 10\n"
	if err := os.WriteFile(filepath.Join(stubs, "ps"), []byte(ps), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(script, args...)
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

func TestProcCap_PassesSignalsOnAndKeepsStdin(t *testing.T) {
	script, err := filepath.Abs("proc-cap")
	if err != nil {
		t.Fatal(err)
	}
	for name, sig := range map[string]syscall.Signal{"INT": syscall.SIGINT, "TERM": syscall.SIGTERM, "QUIT": syscall.SIGQUIT} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			child := `trap 'echo "$XDG_STATE_HOME"; exit 7' ` + name + `; read line; echo "$line"; read line`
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
			defer stdin.Close()
			if _, err := io.WriteString(stdin, "ready\n"); err != nil {
				t.Fatal(err)
			}
			lines := bufio.NewScanner(stdout)
			if !lines.Scan() || lines.Text() != "ready" {
				t.Fatalf("first line = %q, want ready (%v)", lines.Text(), lines.Err())
			}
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

func TestProcCap_HelpNamesTheDefault(t *testing.T) {
	out, code := runProcCap(t, "", "--help")
	if code != 0 || !strings.Contains(out, "800") {
		t.Fatalf("help (exit %d) does not name 800:\n%s", code, out)
	}
}
