package limits

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
)

const (
	// hangTimeout stops a hanging fake. It leaves the fake time to write its pid
	// file on a busy machine.
	hangTimeout = time.Second
	// answerTimeout is never reached by a fake that answers.
	answerTimeout = 20 * time.Second
)

// fakeProvider is a shell script standing in for claude or codex, with the env
// to run it in. It records what it was given in its own dir.
type fakeProvider struct {
	dir string
	env []string
}

func newFakeProvider(t *testing.T, program, body string) fakeProvider {
	t.Helper()
	dir := t.TempDir()
	f := fakeProvider{dir: dir, env: []string{
		"PATH=" + dir + ":/usr/bin:/bin",
		"HOME=" + filepath.Join(dir, "home"),
		"CLAUDE_CONFIG_DIR=" + filepath.Join(dir, "claude-config"),
		"CODEX_HOME=" + filepath.Join(dir, "codex-home"),
		"FAKE_DIR=" + dir,
	}}
	// The script names its own dir too, so two fakes can share one env.
	script := `#!/bin/sh
FAKE_DIR='` + dir + `'
echo run >> "$FAKE_DIR/count"
for a in "$@"; do printf '[%s]\n' "$a"; done > "$FAKE_DIR/argv"
env > "$FAKE_DIR/env"
` + body + "\n"
	if err := os.WriteFile(filepath.Join(dir, program), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// The pid file is absent for a fake that does not hang.
		if pgid, ok := f.pgid(); ok {
			_ = syscall.Kill(-pgid, syscall.SIGKILL)
		}
	})
	return f
}

// read returns a file the fake wrote, or "" when it wrote none.
func (f fakeProvider) read(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(f.dir, name))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

// pgid is the group of a fake that recorded one: the fake leads its group.
func (f fakeProvider) pgid() (int, bool) {
	b, err := os.ReadFile(filepath.Join(f.dir, "pid"))
	if err != nil {
		return 0, false
	}
	pgid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	return pgid, err == nil && pgid > 1
}

func (f fakeProvider) assertGroupGone(t *testing.T) {
	t.Helper()
	pgid, ok := f.pgid()
	if !ok {
		t.Fatal("the fake wrote no pid file")
	}
	testutil.WaitFor(t, 5*time.Second, fmt.Sprintf("process group %d to be empty", pgid), func() bool {
		return syscall.Kill(-pgid, 0) == syscall.ESRCH
	})
}

// assertRunOnceWithEnv checks that one program ran, with the env passed in and
// no credential among its arguments or environment.
func (f fakeProvider) assertRunOnceWithEnv(t *testing.T) {
	t.Helper()
	if got := f.read(t, "count"); got != "run\n" {
		t.Errorf("count file = %q, want one run", got)
	}
	var got []string
	for line := range strings.Lines(f.read(t, "env")) {
		line = strings.TrimSuffix(line, "\n")
		// The shell adds these itself.
		name, _, _ := strings.Cut(line, "=")
		if !slices.Contains([]string{"PWD", "OLDPWD", "SHLVL", "_"}, name) {
			got = append(got, line)
		}
	}
	want := slices.Clone(f.env)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("env = %q, want %q", got, want)
	}
	given := strings.ToLower(f.read(t, "argv") + strings.Join(got, "\n"))
	for _, word := range []string{"credential", "keychain", "token"} {
		if strings.Contains(given, word) {
			t.Errorf("arguments or environment name a %s: %q", word, given)
		}
	}
}

func assertReading(t *testing.T, got readingResult, want wire.LimitsReport) {
	t.Helper()
	if got.state != wire.UsageRefreshStateOK || !reflect.DeepEqual(got.report, want) {
		t.Fatalf("result = state %q, report %+v / %+v, err %v", got.state, got.report.FiveHour, got.report.SevenDay, got.err)
	}
}

func assertFailedReading(t *testing.T, got readingResult) {
	t.Helper()
	if got.state != wire.UsageRefreshStateFailed || got.err == nil {
		t.Fatalf("result = state %q, err %v, want a failed reading", got.state, got.err)
	}
}

// envLookup finds a program over env's PATH, as the server's default does.
func envLookup(env []string) programLookup {
	return func(file string) (string, error) { return brief.LookPath(env, file) }
}

func claudeReading(env []string, dir string, timeout time.Duration) readingResult {
	return runClaudeReading(context.Background(), envLookup(env), env, dir, timeout)
}

func codexReading(env []string, dir string, timeout time.Duration) readingResult {
	return runCodexReading(context.Background(), envLookup(env), env, dir, timeout)
}

func assertSkipped(t *testing.T, run func([]string, string, time.Duration) readingResult, program string) {
	t.Helper()
	f := newFakeProvider(t, program, "")
	// The fake stays in its dir, which this PATH does not name.
	env := append(slices.Clone(f.env), "PATH="+t.TempDir())
	got := run(env, t.TempDir(), answerTimeout)
	if got.state != wire.UsageRefreshStateSkipped || got.err != nil {
		t.Errorf("result = state %q, err %v, want a skip", got.state, got.err)
	}
	if count := f.read(t, "count"); count != "" {
		t.Errorf("count file = %q, want no run", count)
	}
}

// assertStopped runs a hanging fake and checks that the stop leaves nothing.
func assertStopped(t *testing.T, run func([]string, string, time.Duration) readingResult, f fakeProvider) {
	t.Helper()
	start := time.Now()
	got := run(f.env, t.TempDir(), hangTimeout)
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("returned after %s", took)
	}
	assertFailedReading(t, got)
	f.assertGroupGone(t)
}

// Large: a reading could leave a hung claude's process group alive or pass it extra args or env; only a real child process
// shows it.
func TestRunClaudeReading(t *testing.T) {
	const stream = `{"type":"system","subtype":"init"}
{"type":"assistant","message":{},"usage_report":{"rate_limits":{"limits":[{"kind":"session","percent":41,"resets_at":"2026-12-01T20:20:00+00:00"},{"kind":"weekly_all","percent":5,"resets_at":"2026-12-05T12:00:00+00:00"}]}}}`
	prints := func(out string) string {
		return `cat > "$FAKE_DIR/stdin"
cat <<'EOF'
` + out + `
EOF`
	}

	t.Run("a usage report gives the windows", func(t *testing.T) {
		f := newFakeProvider(t, "claude", prints(stream))
		got := claudeReading(f.env, t.TempDir(), answerTimeout)

		assertReading(t, got, wire.LimitsReport{
			FiveHour: readingWindow(41, 1796156400),
			SevenDay: readingWindow(5, 1796472000),
		})
		f.assertRunOnceWithEnv(t)
		const argv = "[-p]\n[/usage]\n[--output-format]\n[stream-json]\n[--verbose]\n[--safe-mode]\n" +
			"[--no-session-persistence]\n[--strict-mcp-config]\n[--tools]\n[]\n"
		if got := f.read(t, "argv"); got != argv {
			t.Errorf("argv = %q, want %q", got, argv)
		}
		if got := f.read(t, "stdin"); got != "" {
			t.Errorf("stdin = %q, want empty", got)
		}
	})

	for name, body := range map[string]string{
		"no usage_report":  prints(`{"type":"assistant","message":{}}`),
		"null rate limits": prints(`{"type":"assistant","usage_report":{"rate_limits":null}}`),
		"no output":        "exit 0",
	} {
		t.Run(name+" is a failed reading", func(t *testing.T) {
			f := newFakeProvider(t, "claude", body)
			assertFailedReading(t, claudeReading(f.env, t.TempDir(), answerTimeout))
			f.assertRunOnceWithEnv(t)
		})
	}

	t.Run("a hung run is stopped with its group", func(t *testing.T) {
		// The sleep holds stdout; the usage report already printed must not count.
		f := newFakeProvider(t, "claude", prints(stream)+`
sleep 60 &
echo $$ > "$FAKE_DIR/pid"
wait`)
		assertStopped(t, claudeReading, f)
	})

	t.Run("no claude on PATH is a skip", func(t *testing.T) {
		assertSkipped(t, claudeReading, "claude")
	})
}

// Large: the exchange with codex app-server could stall until the timeout or leave its process group alive; only a real child
// process on real pipes shows it.
func TestRunCodexReading(t *testing.T) {
	// answers reads the exchange and ends the fake with then. The initialize
	// result and a notification come before anything else.
	answers := func(then string) string {
		return `echo $$ > "$FAKE_DIR/pid"
read -r init
echo '{"id":1,"result":{}}'
read -r initialized
read -r request
printf '%s\n' "$init" "$initialized" "$request" > "$FAKE_DIR/requests"
echo '{"method":"account/updated","params":{}}'
` + then
	}
	// A fake that answers stays alive, so only the runner can end it.
	replies := func(reply string) string {
		return answers("echo '" + reply + "'\nexec sleep 60")
	}

	t.Run("the id 2 reply gives the windows", func(t *testing.T) {
		f := newFakeProvider(t, "codex", replies(`{"id":2,"result":{"rateLimits":{"primary":{"usedPercent":12,"windowDurationMins":300,"resetsAt":1796156400},"secondary":{"usedPercent":7,"windowDurationMins":10080,"resetsAt":1796472000}}}}`))
		got := codexReading(f.env, t.TempDir(), answerTimeout)

		assertReading(t, got, wire.LimitsReport{
			FiveHour: readingWindow(12, 1796156400),
			SevenDay: readingWindow(7, 1796472000),
		})
		f.assertGroupGone(t)
		f.assertRunOnceWithEnv(t)
		if got := f.read(t, "argv"); got != "[app-server]\n" {
			t.Errorf("argv = %q", got)
		}
		const requests = `{"id":1,"method":"initialize","params":{"clientInfo":{"name":"gx","version":"0"}}}
{"method":"initialized"}
{"id":2,"method":"account/rateLimits/read"}
`
		if got := f.read(t, "requests"); got != requests {
			t.Errorf("requests = %q, want %q", got, requests)
		}
	})

	for name, body := range map[string]string{
		"an error reply":                replies(`{"id":2,"error":{"code":-32600,"message":"not logged in"}}`),
		"a closed stdout with no reply": answers("exec 1>&-\nexec sleep 60"),
	} {
		t.Run(name+" is a failed reading", func(t *testing.T) {
			f := newFakeProvider(t, "codex", body)
			start := time.Now()
			assertFailedReading(t, codexReading(f.env, t.TempDir(), answerTimeout))
			if took := time.Since(start); took >= answerTimeout {
				t.Errorf("waited for the timeout: %s", took)
			}
			f.assertGroupGone(t)
		})
	}

	t.Run("a hung run is stopped with its group", func(t *testing.T) {
		f := newFakeProvider(t, "codex", `sleep 60 &
echo $$ > "$FAKE_DIR/pid"
wait`)
		assertStopped(t, codexReading, f)
	})

	t.Run("no codex on PATH is a skip", func(t *testing.T) {
		assertSkipped(t, codexReading, "codex")
	})
}
