package main

import (
	"errors"
	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/gxfixture/browsersession"
	"github.com/elentok/gx/testutil/gxfixture/devbuildseed"
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/serverenv"
	"github.com/elentok/gx/testutil/vitefake"
	"io"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/syshealth"
	"github.com/elentok/gx/testutil/claudeenv"
)

func TestShellEnv_ExportsTheCLIEnvAndTheFixtureVariablesQuoted(t *testing.T) {
	o := output.Output{
		WebURL: "https://127.0.0.1:1/a b", CookieName: "__Host-gx_login_1", Cookie: "c", StateDir: "/tmp/s", Socket: "/tmp/s.sock", HoldFile: "/tmp/h",
		Gx: "/bin/gx", DiskDir: "/tmp/disk", HealthDir: "/tmp/health", Env: []string{"HOME=/tmp/it's/home", "XDG_DATA_HOME=/tmp/d"},
	}
	want := "export HOME='/tmp/it'\\''s/home'\n" +
		"export XDG_DATA_HOME='/tmp/d'\n" +
		"export GXF_WEB_URL='https://127.0.0.1:1/a b'\n" +
		"export GXF_GX='/bin/gx'\n" +
		"export GXF_DISK_DIR='/tmp/disk'\n" +
		"export GXF_HEALTH_DIR='/tmp/health'\n" +
		"export GXF_HOLD_FILE='/tmp/h'\n" +
		"export GXF_STATE_DIR='/tmp/s'\n" +
		"export GXF_SOCKET='/tmp/s.sock'\n"
	if got := o.ShellEnv(); got != want {
		t.Errorf("ShellEnv() =\n%s\nwant\n%s", got, want)
	}
}

func TestShellEnv_HoldsNoLoginSecrets(t *testing.T) {
	got := output.Output{CookieName: "name-v", Cookie: "cookie-v", Password: "password-v", TOTPSecret: "totp-v"}.ShellEnv()
	for _, secret := range []string{"GXF_WEB_COOKIE", "GXF_WEB_PASSWORD", "GXF_WEB_TOTP_SECRET", "name-v", "cookie-v", "password-v", "totp-v"} {
		if strings.Contains(got, secret) {
			t.Errorf("ShellEnv() holds %q:\n%s", secret, got)
		}
	}
}

func TestBuildPages_NamesHomeDraftsAndSessionsAndShellEnvExportsThem(t *testing.T) {
	design := func(id, name, key string) wire.SessionInfo {
		return wire.SessionInfo{ID: id, Name: name, AutoName: true, Flow: "design", FlowKey: key}
	}
	pages := output.BuildPages("https://h", []string{"d1"}, []string{"c1", "c2"}, []wire.SessionInfo{
		{ID: "s1", Name: "Idle chat: v2"},
		{ID: "s2", Name: "idle chat  v2"},
		{ID: "s3", Name: "terminal title", AutoName: true},
		{ID: "s4"},
		{ID: "s5", Name: "1"},
		design("s6", "x", "demo:composer-idle"),
		design("s7", "y", "demo:composer-idle"),
		{ID: "s8", Flow: "triage", FlowKey: "demo"},
	})
	want := map[string]string{
		"home": "https://h", "draft_1": "https://h#/drafts/d1",
		"chat_draft_1": "https://h#/chat-drafts/c1", "chat_draft_2": "https://h#/chat-drafts/c2",
		"session_idle_chat__v2": "https://h#/agents/s1", "session_idle_chat__v2_2": "https://h#/agents/s2",
		// The numbered name is taken, so the session named "1" gets a suffix.
		"session_1_2":               "https://h#/agents/s5",
		"design_demo_composer_idle": "https://h#/d/demo:composer-idle",
	}
	for i := 1; i <= 8; i++ {
		want["session_"+strconv.Itoa(i)] = "https://h#/agents/s" + strconv.Itoa(i)
	}
	if !maps.Equal(pages, want) {
		t.Errorf("pages = %v, want %v", pages, want)
	}
	env := output.Output{WebURL: "https://h", Pages: pages}.ShellEnv()
	for _, line := range []string{"export GXF_PAGE_HOME='https://h'\n", "export GXF_PAGE_CHAT_DRAFT_2='https://h#/chat-drafts/c2'\n", "export GXF_PAGE_SESSION_1='https://h#/agents/s1'\n", "export GXF_PAGE_DESIGN_DEMO_COMPOSER_IDLE='https://h#/d/demo:composer-idle'\n", "export GXF_PAGE_SESSION_IDLE_CHAT__V2='https://h#/agents/s1'\n"} {
		if !strings.Contains(env, line) {
			t.Errorf("ShellEnv() lacks %q:\n%s", line, env)
		}
	}
	if got := output.BuildPages("https://h", nil, nil, nil); len(got) != 1 || got["home"] != "https://h" {
		t.Errorf("empty pages = %v, want only home", got)
	}
}

func TestIsolatedEnv_NamesTheOwnerSoTheServerAndHoldersStopWithIt(t *testing.T) {
	t.Setenv(syshealth.OwnerPIDEnv, "1")
	env, cliEnv := isolatedEnv("/tmp/r", "/tmp/r/bin")
	want := syshealth.OwnerPIDEnv + "=" + strconv.Itoa(os.Getpid())
	if !slices.Contains(env, want) {
		t.Errorf("server env lacks %s", want)
	}
	if slices.ContainsFunc(cliEnv, func(kv string) bool { return strings.HasPrefix(kv, syshealth.OwnerPIDEnv+"=") }) {
		t.Error("cliEnv carries the owner pid; a CLI run must not be tied to it")
	}
}

func TestIsolatedEnv_NamesTheServerEnvFileInBothEnvs(t *testing.T) {
	t.Setenv(serverenv.Var, "/the/callers")
	env, cliEnv := isolatedEnv("/tmp/r", "/tmp/r/bin")
	want := serverenv.Var + "=/tmp/r/server-env.json"
	for name, list := range map[string][]string{"server env": env, "cliEnv": cliEnv} {
		if !slices.Contains(list, want) {
			t.Errorf("%s lacks %s", name, want)
		}
	}
}

// The fixture env changes HOME, which is where playwright-cli would else look
// for the browser that `open` signed in.
func TestIsolatedEnv_KeepsTheBrowserSessionList(t *testing.T) {
	account, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	real := browsersession.DefaultDir(runtime.GOOS, account.HomeDir, os.Getenv("XDG_CACHE_HOME"))
	for _, tc := range []struct{ name, caller, want string }{
		{"the real home's folder", "", real},
		{"the caller's folder", "/callers/list", "/callers/list"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			t.Setenv(browsersession.DirEnv, tc.caller)
			env, cliEnv := isolatedEnv("/tmp/r", "/tmp/r/bin")
			// The last entry wins over the caller's own in the server env.
			for name, list := range map[string][]string{"server env": env, "cliEnv": cliEnv} {
				if got := harness.LookupEnv(list, browsersession.DirEnv); got != tc.want {
					t.Errorf("%s: %s = %q, want %q", name, browsersession.DirEnv, got, tc.want)
				}
			}
		})
	}
}

// A Codex agent of the fixture must look for its login under the fixture's HOME.
func TestIsolatedEnv_DropsTheCallersCodexHome(t *testing.T) {
	t.Setenv("CODEX_HOME", "/the/real/codex")
	env, cliEnv := isolatedEnv("/tmp/r", "/tmp/r/bin")
	for _, kv := range slices.Concat(env, cliEnv) {
		if strings.HasPrefix(kv, "CODEX_HOME=") {
			t.Errorf("fixture env carries %s", kv)
		}
	}
}

func TestIsolatedEnv_TurnsTheLimitsTimerOff(t *testing.T) {
	t.Setenv("GX_LIMITS_READ_INTERVAL", "1h")
	env, _ := isolatedEnv("/tmp/r", "/tmp/r/bin")
	var got []string
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "GX_LIMITS_READ_INTERVAL="); ok {
			got = append(got, v)
		}
	}
	if len(got) != 1 {
		t.Fatalf("server env GX_LIMITS_READ_INTERVAL = %v, want one entry", got)
	}
	// The server parses it as a Go duration, and only a negative one is off.
	if d, err := time.ParseDuration(got[0]); err != nil || d >= 0 {
		t.Errorf("GX_LIMITS_READ_INTERVAL = %q (%v), want a negative duration", got[0], err)
	}
}

func TestIsolatedEnv_TurnsNotificationsOffEvenWhenTheCallerSetsThemOn(t *testing.T) {
	t.Setenv("GX_NOTIFY", "on")
	env, cliEnv := isolatedEnv("/tmp/r", "/tmp/r/bin")
	var got []string
	for _, kv := range env {
		if strings.HasPrefix(kv, "GX_NOTIFY=") {
			got = append(got, kv)
		}
	}
	if want := []string{"GX_NOTIFY=off"}; !slices.Equal(got, want) {
		t.Errorf("server env GX_NOTIFY = %v, want %v", got, want)
	}
	for _, kv := range cliEnv {
		if strings.HasPrefix(kv, "GX_NOTIFY=") {
			t.Errorf("cliEnv carries %s; it should name only what reaches the server", kv)
		}
	}
}

func TestFixture_NeverTouchesTheRealHomeOrState(t *testing.T) {
	t.Parallel()
	decoy := t.TempDir()
	env := []string{"HOME=" + decoy, "CLAUDE_CONFIG_DIR=" + filepath.Join(decoy, "claude")}
	for _, k := range []string{"XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CONFIG_HOME"} {
		env = append(env, k+"="+filepath.Join(decoy, k))
	}
	// The fixture would ask go for its caches, and go writes telemetry under HOME.
	env = append(env, claudeenv.GoCacheEnv()...)
	r := startWith(t, "ready", env)
	r.Gx(t, "server", "snapshot", "--json")
	r.Stop(t)
	entries, err := os.ReadDir(decoy)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		t.Errorf("the real HOME gained %s", e.Name())
	}
}

func TestStart_AutoAdvanceDelayFlagIsAccepted(t *testing.T) {
	t.Parallel()
	r := startWith(t, "design", nil, "--auto-advance-delay", "50ms")
	r.Stop(t)
}

func TestStart_MockDirServesTheDirectoryAndReportsMockURL(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "mock.html"), []byte("<p>mock</p>"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := startWith(t, "empty", nil, "--mock-dir", dir)
	if !strings.HasPrefix(r.MockURL, "http://127.0.0.1:") {
		t.Fatalf("mock_url = %q, want a loopback URL", r.MockURL)
	}
	resp, err := http.Get(r.MockURL + "mock.html")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "<p>mock</p>" {
		t.Errorf("GET mock.html = %q", body)
	}
	r.Stop(t)
	if resp, err := http.Get(r.MockURL + "mock.html"); err == nil {
		resp.Body.Close()
		t.Errorf("mock server still answers after SIGTERM")
	}
}

func TestStart_NoMockDirLeavesMockURLOut(t *testing.T) {
	t.Parallel()
	r := startWith(t, "empty", nil)
	defer r.Stop(t)
	if r.MockURL != "" {
		t.Errorf("mock_url = %q, want empty without --mock-dir", r.MockURL)
	}
}

func TestStart_BrowserSessionIsTheWorktreeDirectoryName(t *testing.T) {
	// A test run inside Codex inherits its own session folder.
	t.Setenv(browsersession.DirEnv, "")
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	r := start(t, "empty")
	if want := filepath.Base(cwd); r.BrowserSession != want {
		t.Errorf("browser_session = %q, want %q", r.BrowserSession, want)
	}
}

func TestStart_WorktreeIsTheOwningWorkingDirectory(t *testing.T) {
	t.Parallel()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	r := start(t, "empty")
	if r.Worktree != cwd {
		t.Errorf("worktree = %q, want %q", r.Worktree, cwd)
	}
}

func TestStart_FakeSecurityIsFirstOnPath(t *testing.T) {
	t.Parallel()
	r := start(t, "empty")
	root := filepath.Dir(filepath.Dir(r.StateDir))
	bin := filepath.Join(root, "bin")
	env, _ := isolatedEnv(root, bin)
	got, err := brief.LookPath(env, "security")
	if err != nil {
		t.Fatal(err)
	}
	// Only the path is checked: running a wrong one would reach the real keychain.
	if want := filepath.Join(bin, "security"); got != want {
		t.Errorf("security resolves to %q, want %q", got, want)
	}
}

func TestShellEnv_ExportsWorktreeWhenSet(t *testing.T) {
	got := output.Output{Worktree: "/w/wt-1"}.ShellEnv()
	if want := "export GXF_WORKTREE='/w/wt-1'\n"; !strings.Contains(got, want) {
		t.Errorf("ShellEnv() = %s, want it to contain %s", got, want)
	}
}

func TestShellEnv_ExportsPID(t *testing.T) {
	got := output.Output{PID: 4242}.ShellEnv()
	if want := "export GXF_PID='4242'\n"; !strings.Contains(got, want) {
		t.Errorf("ShellEnv() = %s, want it to contain %s", got, want)
	}
}

func TestShellEnv_ExportsRepoWhenSet(t *testing.T) {
	got := output.Output{Repo: "/r/repo"}.ShellEnv()
	if want := "export GXF_REPO='/r/repo'\n"; !strings.Contains(got, want) {
		t.Errorf("ShellEnv() = %s, want it to contain %s", got, want)
	}
}

func TestShellEnv_ExportsBrowserSessionWhenSet(t *testing.T) {
	got := output.Output{BrowserSession: "wt-1"}.ShellEnv()
	if want := "export GXF_BROWSER_SESSION='wt-1'\n"; !strings.Contains(got, want) {
		t.Errorf("ShellEnv() = %s, want it to contain %s", got, want)
	}
}

func TestStart_LogFileIsTheServerLogAndExists(t *testing.T) {
	r := start(t, "empty")
	if r.LogFile == "" {
		t.Fatal("log_file is empty")
	}
	if _, err := os.Stat(r.LogFile); err != nil {
		t.Errorf("log_file %q: %v", r.LogFile, err)
	}
}

func TestShellEnv_ExportsLogFileWhenSet(t *testing.T) {
	got := output.Output{LogFile: "/tmp/r/server.out"}.ShellEnv()
	if want := "export GXF_LOG_FILE='/tmp/r/server.out'\n"; !strings.Contains(got, want) {
		t.Errorf("ShellEnv() = %s, want it to contain %s", got, want)
	}
}

func TestShellEnv_ExportsMockURLWhenSet(t *testing.T) {
	got := output.Output{MockURL: "http://127.0.0.1:2/"}.ShellEnv()
	if want := "export GXF_MOCK_URL='http://127.0.0.1:2/'\n"; !strings.Contains(got, want) {
		t.Errorf("ShellEnv() = %s, want it to contain %s", got, want)
	}
}

func TestIsolatedEnv_NamesTheRealPlaywrightCacheForTheServerAndTheCLI(t *testing.T) {
	t.Setenv("PLAYWRIGHT_BROWSERS_PATH", "/real/pw")
	env, cliEnv := isolatedEnv("/tmp/r", "/tmp/r/bin")
	const want = "PLAYWRIGHT_BROWSERS_PATH=/real/pw"
	if !slices.Contains(cliEnv, want) || !slices.Contains(env, want) {
		t.Errorf("env/cliEnv = %v / %v, want both to carry %s", env, cliEnv, want)
	}
}

func TestIsolatedEnv_DefaultsPlaywrightCacheToTheRealHomeNotTheTempOne(t *testing.T) {
	t.Setenv("PLAYWRIGHT_BROWSERS_PATH", "")
	_, cliEnv := isolatedEnv("/tmp/r", "/tmp/r/bin")
	var got string
	for _, kv := range cliEnv {
		if v, ok := strings.CutPrefix(kv, "PLAYWRIGHT_BROWSERS_PATH="); ok {
			got = v
		}
	}
	if got == "" || strings.HasPrefix(got, "/tmp/r/") || !strings.HasSuffix(got, "ms-playwright") {
		t.Errorf("PLAYWRIGHT_BROWSERS_PATH = %q, want the real home's ms-playwright cache", got)
	}
}

func TestStart_StallThresholdFlagIsAccepted(t *testing.T) {
	t.Parallel()
	r := startWith(t, "design", nil, "--stall-threshold", "2s")
	r.Stop(t)
}

func TestStart_BadStallThresholdIsRefused(t *testing.T) {
	t.Parallel()
	out, err := exec.Command(fixturetest.FixtureBin, "--gx", fixturetest.GxBin, "--fakeclaude", fixturetest.FakeBin, "--stall-threshold", "soon", "design").CombinedOutput()
	if err == nil || !strings.Contains(string(out), "--stall-threshold") {
		t.Fatalf("err = %v, output = %q, want a refusal naming --stall-threshold", err, out)
	}
}

func TestSetupDevBuildEnv_LeavesOnlyTheFakeMakeAndGo(t *testing.T) {
	root := t.TempDir()
	f := newFixture(root, "", filepath.Join(root, "bin"), false)
	if _, err := setupDevBuild(f, "ready"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"PATH=" + envPath(f.env),
		"GX_RESTART_BINARY=" + restartBinary(root),
		vitefake.ControlEnv + "=" + f.devControl,
	} {
		if !slices.Contains(f.cliEnv, want) {
			t.Errorf("cliEnv = %v, want %s", f.cliEnv, want)
		}
	}
	dirs := filepath.SplitList(envPath(f.env))
	if want := devbuildseed.Bin(devbuildseed.Dir(root)); dirs[0] != want {
		t.Fatalf("PATH starts with %s, want %s", dirs[0], want)
	}
	for _, dir := range dirs[1:] {
		for _, name := range []string{"make", "go"} {
			if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
				t.Errorf("a real %s is on PATH in %s", name, dir)
			}
		}
	}
	for _, argv := range [][]string{{"git", "--version"}, {"sh", "-c", "true"}} {
		path, err := brief.LookPath(f.env, argv[0])
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(path, argv[1:]...)
		cmd.Env = f.env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("%s: %v: %s", path, err, out)
		}
	}
}

func TestIsolatedEnv_KeepsGoOutOfTheTempHomeForTheCLIToo(t *testing.T) {
	_, cliEnv := isolatedEnv("/tmp/r", "/tmp/r/bin")
	if !slices.Contains(cliEnv, "GOFLAGS=-modcacherw") {
		t.Errorf("cliEnv = %v, want GOFLAGS=-modcacherw", cliEnv)
	}
	for _, kv := range cliEnv {
		if strings.HasPrefix(kv, "GOMODCACHE=/tmp/r/") {
			t.Errorf("cliEnv has %s, want the real module cache", kv)
		}
	}
}

// Large: the exit code and the reach of the fixture's server show only when the
// built gxfixture is replaced by the fixture's gx.
func TestGxVerb_RunsAgainstTheFixturesServer(t *testing.T) {
	r := start(t, "ready")
	run := func(args ...string) (string, int) {
		t.Helper()
		env := append(os.Environ(), "CODEX_SANDBOX=")
		cmd := fixturetest.FixtureCommand(env, append([]string{"gx", strconv.Itoa(r.PID)}, args...)...)
		out, err := cmd.CombinedOutput()
		var exit *exec.ExitError
		if err != nil && !errors.As(err, &exit) {
			t.Fatal(err)
		}
		return string(out), cmd.ProcessState.ExitCode()
	}

	if out, code := run("server", "status"); code != 0 || !strings.Contains(out, r.WebURL) {
		t.Errorf("server status: exit %d, want 0 and %s:\n%s", code, r.WebURL, out)
	}
	if out, code := run("no-such-command"); code == 0 || !strings.Contains(out, "unknown command") || strings.Contains(out, "gxfixture:") {
		t.Errorf("no-such-command: exit %d, want gx's own error:\n%s", code, out)
	}
	if out, code := run("server", "logs", "--level", "warn", "--json"); code != 0 {
		t.Errorf("server logs: exit %d, want 0:\n%s", code, out)
	}
}
