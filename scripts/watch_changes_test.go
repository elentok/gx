package scripts_test

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// watchProbe answers each poll by its call number, so the changes do not depend
// on timing.
const watchProbe = `#!/usr/bin/env bash
echo x >>"$PROBE_CALLS"
case $(grep -c x "$PROBE_CALLS") in
1 | 2) echo a ;;
3 | 4) echo b ;;
5 | 6) printf 'c\nd\n' ;;
*) echo "$1" ;;
esac
`

func watchCmd(t *testing.T, args ...string) *exec.Cmd {
	t.Helper()
	bin := t.TempDir()
	writeExe(t, filepath.Join(bin, "probe"), watchProbe)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, "bash", append([]string{"watch-changes.sh"}, args...)...)
	cmd.Env = []string{"PATH=" + bin + ":/usr/bin:/bin", "PROBE_CALLS=" + filepath.Join(bin, "calls")}
	cmd.Stderr = os.Stderr
	return cmd
}

func TestWatchChanges_OneStampedLinePerChange(t *testing.T) {
	t.Parallel()
	cmd := watchCmd(t, "-i", "0.01", "--", "probe", "last word")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	before := time.Now().UnixMilli()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })

	var lines []string
	scanner := bufio.NewScanner(stdout)
	for scanner.Scan() {
		stamp, text, ok := strings.Cut(scanner.Text(), "\t")
		ms, err := strconv.ParseInt(stamp, 10, 64)
		if !ok || err != nil || ms < before || ms > time.Now().UnixMilli() {
			t.Errorf("line %q: want an epoch-millisecond stamp, a tab and the output", scanner.Text())
		}
		lines = append(lines, text)
		if text == "last word" {
			// A background shell can leave SIGINT ignored in the watcher.
			if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Errorf("watch exited with %v after changes %q, want a clean exit", err, lines)
	}
	if want := []string{"b", `c\nd`, "last word"}; !slices.Equal(lines, want) {
		t.Errorf("lines = %q, want %q", lines, want)
	}
}

func TestWatchChanges_EndsAfterTheDuration(t *testing.T) {
	t.Parallel()
	out, err := watchCmd(t, "-i", "0.01", "-d", "0.1", "--", "true").Output()
	if err != nil || len(out) != 0 {
		t.Errorf("watch of an unchanging command = %q, %v; want no lines and a clean exit", out, err)
	}
}

func TestWatchChanges_Usage(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{}, {"-i", "soon", "--", "true"}, {"-d", "-1", "--", "true"}, {"-i"}} {
		cmd := watchCmd(t, args...)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		if err := cmd.Run(); err == nil || !strings.Contains(stderr.String(), "usage:") {
			t.Errorf("watch %q = %v, %q; want a usage error", args, err, stderr.String())
		}
	}
}
