// Package fixturetest is the test harness for gxfixture's scenario tests: it
// prepares the fixture, gx and fake agent binaries, starts a scenario as a
// subprocess and gives the test its output and web client.
package fixturetest

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/procwatch"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/syshealth"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/bindir"
	"github.com/elentok/gx/testutil/gxfixture/output"
)

// The binaries Run prepares: gx, the fixture program, fakeclaude, fakecodex, the fake gh and the fake security.
var GxBin, FixtureBin, FakeBin, FakeCodexBin, FakeGHBin, FakeSecurityBin string

// RunMatches reports whether the -run filter lets any of the named tests run:
// true when there is no filter. A package's shared fixture starts only when it
// does. Call it from Run's setup, where flags are parsed.
func RunMatches(tests ...string) bool {
	f := flag.Lookup("test.run")
	return f == nil || runFilterMatches(f.Value.String(), tests)
}

// runFilterMatches matches the filter's top-level element (before the first
// "/") as a regexp against each name. A filter that is not a usable regexp is
// unsure, and an unsure match starts the fixture: a wasted start costs less
// than a test that finds no view.
func runFilterMatches(filter string, tests []string) bool {
	top, _, _ := strings.Cut(filter, "/")
	if top == "" {
		return true
	}
	re, err := regexp.Compile(top)
	if err != nil {
		return true
	}
	return slices.ContainsFunc(tests, re.MatchString)
}

// Run is a test package's TestMain: it prepares the binaries, runs setup (which
// starts the package's shared fixtures, outside every test's time limit) and
// then the tests. setup may be nil; its teardown runs after the tests.
func Run(m *testing.M, setup func() (teardown func(), err error)) int {
	cleanup, err := prepareBinaries()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer cleanup()
	defer shared.stopAll((*Running).Kill) // fixtures started by Shared
	flag.Parse()                          // test.run is unset until flags are parsed
	capParallel(maxParallelTests)
	if setup != nil {
		teardown, err := setup()
		if teardown != nil {
			defer teardown()
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	return m.Run()
}

// prepareBinaries uses the runner's per-run directory when supplied. A
// standalone go test builds and cleans up its own copy.
func prepareBinaries() (func(), error) {
	dir := os.Getenv("GX_TEST_FIXTURE_BIN_DIR")
	cleanup := func() {}
	shared := dir != ""
	if shared {
		if err := bindir.CheckBinDir(dir, "gx", "gxfixture", "claude", "codex", "gh", "security"); err != nil {
			return nil, err
		}
	} else {
		var err error
		dir, err = makeTempDir()
		if err != nil {
			return nil, err
		}
		cleanup = func() { _ = os.RemoveAll(dir) }
	}

	GxBin, FixtureBin, FakeBin = filepath.Join(dir, "gx"), filepath.Join(dir, "gxfixture"), filepath.Join(dir, "claude")
	FakeCodexBin, FakeGHBin = filepath.Join(dir, "codex"), filepath.Join(dir, "gh")
	FakeSecurityBin = filepath.Join(dir, "security")
	// The output names match the layout produced by scripts/test.sh.
	if shared {
		return cleanup, nil
	}
	for out, pkg := range map[string]string{
		FakeGHBin:       "github.com/elentok/gx/testutil/ghfake/cmd/gh",
		FakeSecurityBin: "github.com/elentok/gx/testutil/claudefake/cmd/security",
		GxBin:           "github.com/elentok/gx",
		FixtureBin:      "github.com/elentok/gx/testutil/gxfixture",
		FakeBin:         "github.com/elentok/gx/testutil/agentfake/cmd/fakeclaude",
		FakeCodexBin:    "github.com/elentok/gx/testutil/agentfake/cmd/fakecodex",
	} {
		if b, err := exec.Command("go", "build", "-tags", "gxfixture", "-o", out, pkg).CombinedOutput(); err != nil {
			cleanup()
			return nil, fmt.Errorf("go build %s: %w\n%s", pkg, err, b)
		}
	}
	return cleanup, nil
}

// maxParallelTests caps how many tests run at once in a fixture package. Each
// running fixture keeps a server and agents alive, so the default (GOMAXPROCS)
// exhausted the process limit under load. The launch slots only throttle
// startup, not fixtures that are already running.
const maxParallelTests = 4

// capParallel lowers -test.parallel to max; a lower value the caller passed
// is kept. Call it after flag.Parse and before m.Run.
func capParallel(max int) {
	f := flag.Lookup("test.parallel")
	if f == nil {
		return
	}
	if n, err := strconv.Atoi(f.Value.String()); err == nil && n <= max {
		return
	}
	_ = f.Value.Set(strconv.Itoa(max))
}

// Running is a started fixture.
type Running struct {
	cmd     *exec.Cmd
	stderr  *syncBuffer
	stopped bool
	began   time.Time     // when the test began starting this fixture
	started time.Duration // how long the start took, slot wait included
	output.Output
}

// TestBudget is the time one fixture test spends on starting the fixture, waiting
// for a launch slot and polling afterwards. It stays under the 60s hang limit
// that .gx/config.json gives `gx brief go-test` (see hangLimit), so the slot wait
// or the startup gives up, or a short poll runs, and prints its own diagnostic
// instead of a HUNG kill.
const TestBudget = 50 * time.Second

// hangLimit copies the "hang" limit of .gx/config.json;
// TestHangLimitMatchesRepoChecks keeps them equal and TestBudgetIsUnderHangLimit
// keeps TestBudget below it.
const hangLimit = 60 * time.Second

// StartUsed is how long the fixture start took, launch-slot wait included.
func (r *Running) StartUsed() time.Duration { return r.started }

// BudgetLeft is what is left of TestBudget, measured from when the test began
// starting the fixture. It is never negative. A fixture from LaunchProc (started
// by TestMain) has no such time, so each call gets the whole TestBudget.
func (r *Running) BudgetLeft() time.Duration {
	if r.began.IsZero() {
		return TestBudget
	}
	return max(0, TestBudget-time.Since(r.began))
}

// Start starts the scenario.
func Start(t *testing.T, scenario string) *Running {
	t.Helper()
	return StartWith(t, scenario, nil)
}

// StartWith starts the scenario with extra gxfixture flags. env (KEY=VALUE)
// goes after the test's own env in the fixture's.
func StartWith(t *testing.T, scenario string, env []string, flags ...string) *Running {
	t.Helper()
	return Launch(t, t.Cleanup, scenario, env, flags...)
}

// Launch is startWith with the kill cleanup handed to register, for a fixture
// that outlives one test.
func Launch(t *testing.T, register func(func()), scenario string, env []string, flags ...string) *Running {
	t.Helper()
	// Registered before LaunchProc registers the kill, so it runs after it
	// (cleanups are last-in first-out) and sees the complete stderr.
	var r *Running
	register(func() {
		if r != nil {
			r.logStderrIfFailed(t)
		}
	})
	began := time.Now()
	r, err := launchBy(began.Add(TestBudget), register, scenario, env, flags...)
	if err != nil {
		t.Fatal(err)
	}
	r.began, r.started = began, time.Since(began)
	return r
}

// startTimeout is how long a fixture may take to print its output line; it must
// stay under the runner's per-test limit so the failure names the stuck step.
const startTimeout = 40 * time.Second

// LaunchProc is launch without a test, so TestMain can start a shared fixture
// outside every test's time limit.
func LaunchProc(register func(func()), scenario string, env []string, flags ...string) (*Running, error) {
	return launchBy(time.Time{}, register, scenario, env, flags...)
}

// launchBy starts a fixture whose slot wait and startup both end by deadline.
// A zero deadline means the slot wait is unbounded.
func launchBy(deadline time.Time, register func(func()), scenario string, env []string, flags ...string) (*Running, error) {
	// Startup is the fork-heavy phase; a parallel test run starting every
	// fixture at once exhausted the user's process limit.
	release, err := acquireLaunchSlot(filepath.Join(os.TempDir(), "gx-fixture-launch"), maxParallelLaunches, deadline)
	if err != nil {
		return nil, err
	}
	defer release()
	r, err := launchProc(startupWait(time.Now(), deadline), register, scenario, env, flags...)
	return r, explainStartErr(err)
}

// startupWait is how long a fixture starting at now may take to print its output
// line: startTimeout, cut to what is left before a non-zero deadline.
func startupWait(now, deadline time.Time) time.Duration {
	if deadline.IsZero() {
		return startTimeout
	}
	return max(0, min(startTimeout, deadline.Sub(now)))
}

// maxParallelLaunches caps the fixtures starting at once, shared across every
// test binary on the machine (flock slot files), not just one process.
const maxParallelLaunches = 4

// launchPoll is how long acquireLaunchSlot sleeps when every slot is taken.
const launchPoll = 20 * time.Millisecond

// acquireLaunchSlot takes one of slots flock files in dir, waiting while all
// are held until a non-zero deadline passes. The kernel drops the lock when the
// process dies, so a crashed binary leaks nothing. The returned release is safe
// to call more than once.
func acquireLaunchSlot(dir string, slots int, deadline time.Time) (release func(), err error) {
	began := time.Now()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	files := make([]*os.File, slots)
	for i := range files {
		if files[i], err = os.OpenFile(filepath.Join(dir, fmt.Sprintf("slot-%d", i)), os.O_CREATE|os.O_RDWR, 0o644); err != nil {
			for _, f := range files[:i] {
				f.Close()
			}
			return nil, err
		}
	}
	for {
		for i, f := range files {
			if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
				continue
			}
			for j, other := range files {
				if j != i {
					other.Close()
				}
			}
			var once sync.Once
			return func() { once.Do(func() { f.Close() }) }, nil
		}
		if !deadline.IsZero() && !time.Now().Before(deadline) {
			for _, f := range files {
				f.Close()
			}
			return nil, fmt.Errorf("all %d launch slots stayed busy for %s", slots, time.Since(began).Round(time.Millisecond))
		}
		time.Sleep(launchPoll)
	}
}

// explainStartErr names the process limit when fork/exec hit it, so a mass
// failure reads as one cause instead of many unrelated test failures.
func explainStartErr(err error) error {
	if errors.Is(err, syscall.EAGAIN) {
		return fmt.Errorf("process limit hit (EAGAIN): the machine ran out of processes; lower test parallelism or close other work: %w", err)
	}
	return err
}

func launchProc(wait time.Duration, register func(func()), scenario string, env []string, flags ...string) (*Running, error) {
	args := append([]string{"--gx", GxBin, "--fakeclaude", FakeBin, "--fakegh", FakeGHBin,
		"--fakesecurity", FakeSecurityBin, "--prebuilt-fakecodex", FakeCodexBin}, flags...)
	cmd := exec.Command(FixtureBin, append(args, scenario)...)
	// all: a dump of the crashing goroutine alone can miss the stuck one.
	cmd.Env = append(append(os.Environ(), env...), "GOTRACEBACK=all")
	// Its own group, so Kill reaches the server and everything else the fixture
	// started in it.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	r := &Running{cmd: cmd, stderr: &syncBuffer{}}
	cmd.Stderr = r.stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	register(r.Kill)
	// A fixture that never prints its line would hang the test until the
	// runner's per-test limit kills it with no diagnosis. SIGQUIT makes it dump
	// its goroutines to its stderr buffer, so the next occurrence names the stuck step.
	timer := time.AfterFunc(wait, func() { _ = cmd.Process.Signal(syscall.SIGQUIT) })
	line, err := bufio.NewReader(stdout).ReadBytes('\n')
	timedOut := !timer.Stop()
	if timedOut || err != nil {
		r.Kill() // the process must be reaped before its stderr is complete
	}
	switch {
	case timedOut:
		return r, fmt.Errorf("fixture printed no output line within %s; stuck at:\n%s", wait.Round(time.Millisecond), r.stuckOutput())
	case err != nil:
		return r, fmt.Errorf("no output line: %v\nstderr tail:\n%s", err, r.StderrTail(stderrTailLines))
	}
	if err := json.Unmarshal(line, &r.Output); err != nil {
		r.Kill()
		return r, fmt.Errorf("output is not JSON: %v\n%s\nstderr tail:\n%s", err, line, r.StderrTail(stderrTailLines))
	}
	return r, nil
}

// stderrTailLines is how many of a fixture's last stderr lines an error carries.
const stderrTailLines = 40

// syncBuffer is a bytes buffer the child writes and the test reads at once.
type syncBuffer struct {
	mu  sync.Mutex
	buf strings.Builder
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// Stderr is everything the fixture has written to stderr so far.
func (r *Running) Stderr() string { return r.stderr.String() }

// StderrTail is the last n lines of the fixture's stderr.
func (r *Running) StderrTail(n int) string {
	lines := strings.Split(strings.TrimRight(r.Stderr(), "\n"), "\n")
	return strings.Join(lines[max(0, len(lines)-n):], "\n")
}

// stderrReporter is the part of a test logStderrIfFailed needs.
type stderrReporter interface {
	Failed() bool
	Logf(format string, args ...any)
}

// logStderrIfFailed logs the fixture's stderr when the test failed, and nothing otherwise.
func (r *Running) logStderrIfFailed(t stderrReporter) {
	if !t.Failed() {
		return
	}
	if s := r.Stderr(); s != "" {
		t.Logf("fixture stderr:\n%s", s)
	}
}

// AttachStderr logs the fixture's stderr in t's failure. Call it in a test that
// uses a fixture a TestMain started, which has no test of its own.
func (r *Running) AttachStderr(t *testing.T) {
	t.Helper()
	t.Cleanup(func() { r.logStderrIfFailed(t) })
}

// Kill is the cleanup for a fixture its test did not stop.
func (r *Running) Kill() {
	if r.stopped {
		return
	}
	r.stopped = true
	// SIGTERM lets the fixture stop its server and holders; a kill orphans them.
	_ = r.cmd.Process.Signal(syscall.SIGTERM)
	done := make(chan struct{})
	go func() { _ = r.cmd.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		_ = r.cmd.Process.Kill()
		<-done
	}
	// Whatever the fixture left in its group (a hung server) goes too.
	_ = syscall.Kill(-r.cmd.Process.Pid, syscall.SIGKILL)
}

// Stop sends SIGTERM and waits for the fixture to exit.
func (r *Running) Stop(t *testing.T) {
	t.Helper()
	if err := r.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	r.WaitExit(t)
}

// exitTimeout is how long a fixture that was told to stop may take to exit.
const exitTimeout = 30 * time.Second

// exitDumpWait bounds each wait of a stuck exit: for the dump, then for the reap.
const exitDumpWait = 5 * time.Second

var errDidNotStop = errors.New("fixture did not stop")

// WaitExit waits for a fixture that was told to stop to exit cleanly.
func (r *Running) WaitExit(t *testing.T) {
	t.Helper()
	switch err := r.waitExit(exitTimeout); {
	case errors.Is(err, errDidNotStop):
		t.Fatal(err)
	case err != nil:
		t.Error(err)
	}
}

func (r *Running) waitExit(limit time.Duration) error {
	r.stopped = true
	done := make(chan error, 1)
	go func() { done <- r.cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("fixture exit: %w", err)
		}
		return nil
	case <-time.After(limit):
	}
	_ = r.cmd.Process.Signal(syscall.SIGQUIT)
	exited := false
	select {
	case <-done:
		exited = true
	case <-time.After(exitDumpWait):
	}
	_ = syscall.Kill(-r.cmd.Process.Pid, syscall.SIGKILL)
	if !exited {
		// The stderr buffer is complete only after Wait returns. Bounded,
		// because a child outside the group can hold the pipe open.
		select {
		case <-done:
		case <-time.After(exitDumpWait):
		}
	}
	return fmt.Errorf("%w within %s; stuck at:\n%s", errDidNotStop, limit, r.stuckOutput())
}

func (r *Running) Gx(t *testing.T, args ...string) string {
	t.Helper()
	out, err := r.TryGx(t, args...)
	if err != nil {
		t.Fatalf("gx %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

// TryGx is Gx for a command that may be refused.
func (r *Running) TryGx(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(GxBin, args...)
	cmd.Env = r.Env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (r *Running) TicketStatus(t *testing.T, address string) string {
	t.Helper()
	return statusOf(r.Snapshot(t), address)
}

func statusOf(snap wire.Snapshot, address string) string {
	for _, tk := range snap.Tickets {
		if tk.Address == address {
			return tk.Status
		}
	}
	return ""
}

// WaitStatus treats a failed read as "not yet", so it also waits out a restart.
func (r *Running) WaitStatus(t *testing.T, addr, want string) {
	t.Helper()
	var status string
	var read bool
	var readErr error
	if testutil.Poll(min(90*time.Second, r.BudgetLeft()), time.Second, func() bool {
		snap, err := r.TrySnapshot()
		if err != nil {
			readErr = err
			return false
		}
		status, read = statusOf(snap, addr), true
		return status == want
	}) {
		return
	}
	history, err := r.TryGx(t, "server", "tickets", "history", addr)
	t.Logf("history (error %v):\n%s", err, history)
	if !read {
		t.Fatalf("ticket %s: no snapshot read succeeded, want %s: %v", addr, want, readErr)
	}
	t.Fatalf("ticket %s is %q, want %s", addr, status, want)
}

// WaitAgentGone waits for an exit-after-ask fake agent to leave, so an answer
// meets a ticket whose agent is gone.
func (r *Running) WaitAgentGone(t *testing.T) {
	t.Helper()
	if !testutil.Poll(min(30*time.Second, r.BudgetLeft()), 50*time.Millisecond, func() bool { return agentfake.FileExists(r.HoldFile + agentfake.ExitedSuffix) }) {
		t.Fatal("the asking agent never exited")
	}
}

// WebClient trusts the root the fixture's server wrote to its state dir. It
// carries the fixture's login cookie when signedIn.
func (r *Running) WebClient(t *testing.T, signedIn bool) *http.Client {
	t.Helper()
	pemBytes, err := os.ReadFile(filepath.Join(r.StateDir, "web-tls", "root.pem"))
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pemBytes) {
		t.Fatal("web-tls/root.pem has no certificate")
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	if signedIn {
		u, err := url.Parse(r.WebURL)
		if err != nil {
			t.Fatal(err)
		}
		jar.SetCookies(u, []*http.Cookie{{Name: r.CookieName, Value: r.Cookie, Path: "/", Secure: true}})
	}
	return &http.Client{Jar: jar, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}}}
}

func (r *Running) Get(t *testing.T, url string, signedIn bool) int {
	t.Helper()
	resp, err := r.WebClient(t, signedIn).Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode
}

// Web is a client of the fixture's web server, signed in with the fixture's cookie.
type Web struct {
	client *http.Client
	origin string
}

func (r *Running) Web(t *testing.T) *Web {
	t.Helper()
	c := r.WebClient(t, true)
	u, _ := url.Parse(r.WebURL)
	return &Web{client: c, origin: u.Scheme + "://" + u.Host}
}

// Get reads a JSON route into into and fails on any status but 200.
func (w *Web) Get(t *testing.T, path string, into any) {
	t.Helper()
	resp, err := w.client.Get(w.origin + path)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: %d: %s", path, resp.StatusCode, raw)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
}

// Post sends a write as the web page does and fails on a refusal.
func (w *Web) Post(t *testing.T, path string, body any) {
	t.Helper()
	if data, ok := w.Try(t, path, body); !ok {
		t.Fatalf("POST %s refused: %s", path, data)
	}
}

// Try posts once and reports whether the server took the write; data is the response.
func (w *Web) Try(t *testing.T, path string, body any) (data string, ok bool) {
	t.Helper()
	status, raw := w.post(t, path, body)
	var out struct {
		Refused bool `json:"refused"`
	}
	err := json.Unmarshal(raw, &out)
	return fmt.Sprintf("%d: %s", status, raw), err == nil && status == http.StatusOK && !out.Refused
}

// PostInto sends a write like Try and decodes the response body into into. It fails on a non-200 status or a body that does not decode.
func (w *Web) PostInto(t *testing.T, path string, body, into any) {
	t.Helper()
	status, raw := w.post(t, path, body)
	if status != http.StatusOK {
		t.Fatalf("POST %s: %d: %s", path, status, raw)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		t.Fatalf("POST %s: decode %s: %v", path, raw, err)
	}
}

func (w *Web) post(t *testing.T, path string, body any) (status int, raw []byte) {
	t.Helper()
	raw, _ = json.Marshal(body)
	req, err := http.NewRequest(http.MethodPost, w.origin+path, strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", w.origin)
	resp, err := w.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ = io.ReadAll(resp.Body)
	return resp.StatusCode, raw
}

// WaitSnapshot polls the snapshot over web until ok, and returns that snapshot.
func (r *Running) WaitSnapshot(t *testing.T, web *Web, what string, ok func(wire.Snapshot) bool) wire.Snapshot {
	t.Helper()
	var snap wire.Snapshot
	if !testutil.Poll(r.BudgetLeft(), 100*time.Millisecond, func() bool {
		snap = wire.Snapshot{}
		web.Get(t, "/v1/snapshot", &snap)
		return ok(snap)
	}) {
		t.Fatalf("never saw %s; claude_login = %+v, sessions = %+v", what, snap.ClaudeLogin, snap.Sessions)
	}
	return snap
}

// WaitPermission waits for the approve ticket's agent to block on a prompt the web can approve.
func (r *Running) WaitPermission(t *testing.T, address string) wire.TicketDetail {
	t.Helper()
	return r.waitCard(t, address, "approvable permission prompt", func(c *wire.PermissionCard) bool { return c.RequestID != "" })
}

// WaitPermissionBlock waits for the ticket to show a permission card, which a
// Codex prompt shows with nothing to approve.
func (r *Running) WaitPermissionBlock(t *testing.T, address string) wire.TicketDetail {
	t.Helper()
	return r.waitCard(t, address, "permission card", func(*wire.PermissionCard) bool { return true })
}

func (r *Running) waitCard(t *testing.T, address, what string, ok func(*wire.PermissionCard) bool) wire.TicketDetail {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for {
		d := r.Detail(t, address)
		if d.Permission != nil && ok(d.Permission) {
			return d
		}
		if time.Now().After(deadline) {
			t.Fatalf("no %s on %s; detail = %+v", what, address, d)
		}
		time.Sleep(500 * time.Millisecond)
	}
}

// Root is the fixture's temp directory: home, repo, data and bin sit under it.
func (r *Running) Root() string { return filepath.Dir(filepath.Dir(r.StateDir)) }

// Repo is the fixture's demo repository.
func (r *Running) Repo() string { return filepath.Join(r.Root(), "repo") }

// Home is the fixture's HOME.
func (r *Running) Home() string { return filepath.Join(r.Root(), "home") }

// Sessions are the sessions `gx agents list` shows.
func (r *Running) Sessions(t *testing.T) (list []wire.SessionInfo) {
	t.Helper()
	if err := json.Unmarshal([]byte(r.Gx(t, "agents", "list", "--json")), &list); err != nil {
		t.Fatal(err)
	}
	return list
}

// Chat is the chat of one session, as `gx agents chat` shows it.
func (r *Running) Chat(t *testing.T, id string) (chat wire.SessionChatResponse) {
	t.Helper()
	if err := json.Unmarshal([]byte(r.Gx(t, "agents", "chat", id, "--json")), &chat); err != nil {
		t.Fatal(err)
	}
	return chat
}

// ProcessCounts counts the live agent-holder processes of the fixture's saved
// sessions and the live agents: the descendants of those holders (the agent
// command line does not name its session id, but it runs under its holder).
func (r *Running) ProcessCounts(t *testing.T) (holders, agents int) {
	t.Helper()
	list := r.Sessions(t)
	rows := testutil.PsRows(t, r.Env)
	procs := make([]syshealth.Process, len(rows))
	for i, row := range rows {
		procs[i] = syshealth.Process{PID: row.PID, PPID: row.PPID}
	}
	forest := procwatch.NewForest(procs)
	for _, row := range rows {
		if !strings.Contains(row.Command, "agent-holder") {
			continue
		}
		if slices.ContainsFunc(list, func(s wire.SessionInfo) bool { return strings.Contains(row.Command, s.ID) }) {
			holders++
			agents += len(forest.Descendants(row.PID))
		}
	}
	return holders, agents
}

// KillSessionProcesses SIGKILLs every holder and agent process naming one of
// the session ids, and their descendants (the agent does not name its id but
// inherits the holder's socket, which then still accepts), leaving the sessions
// as a crashed holder would. It does not need the server, which is why the
// caller passes the ids. It returns once no such process is left.
func (r *Running) KillSessionProcesses(t *testing.T, ids []string) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		children := map[int][]int{}
		var doomed []int
		for _, row := range testutil.PsRows(t, r.Env) {
			children[row.PPID] = append(children[row.PPID], row.PID)
			if slices.ContainsFunc(ids, func(id string) bool { return strings.Contains(row.Command, id) }) {
				doomed = append(doomed, row.PID)
			}
		}
		for i := 0; i < len(doomed); i++ {
			doomed = append(doomed, children[doomed[i]]...)
		}
		killed := 0
		for _, pid := range doomed {
			if syscall.Kill(pid, syscall.SIGKILL) == nil {
				killed++
			}
		}
		if len(doomed) == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d session processes survived SIGKILL", killed)
		}
	}
}

// Sleepers counts the live processes of the fake agents' forked trees on the
// host. Compare it with a count taken before the storm: another fixture's
// tree would add to it.
func (r *Running) Sleepers(t *testing.T) int {
	t.Helper()
	n := 0
	for _, line := range testutil.PsLines(t, os.Environ()) {
		if strings.TrimSpace(line) == agentfake.SleeperCommand {
			n++
		}
	}
	return n
}

// SetDisk replaces a fake-disk control file through a rename, as a flow does.
func (r *Running) SetDisk(t *testing.T, name, value string) {
	t.Helper()
	tmp := filepath.Join(r.DiskDir, name+".tmp")
	if err := os.WriteFile(tmp, []byte(value+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, filepath.Join(r.DiskDir, name)); err != nil {
		t.Fatal(err)
	}
}
