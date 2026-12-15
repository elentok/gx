package servertest

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/commandlist"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/migrations"
	"github.com/elentok/gx/notifykind"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/settings"
	"github.com/elentok/gx/subscription"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/serverenv"
)

// Start runs a server until the test ends. Tickets already written to
// TicketStore are indexed at startup; since the harness creates TicketStore
// itself, use StartWithStore to seed it first.
func Start(t *testing.T, opts ...func(*server.Config)) *Harness {
	t.Helper()
	return StartWithStore(t, t.TempDir(), opts...)
}

// StartWithStore is Start over a caller-seeded ticket store.
// Options tweak the server config before it starts.
func StartWithStore(t *testing.T, store string, opts ...func(*server.Config)) *Harness {
	t.Helper()
	return startWith(t, store, opts...)
}

// shortTempRoot is the temp root of a harness's state dir, short enough for the
// holder sockets below it.
const shortTempRoot = "/tmp"

// PollInterval is the poll the harness gives every test server.
const PollInterval = 200 * time.Millisecond

func startWith(t *testing.T, store string, opts ...func(*server.Config)) *Harness {
	t.Helper()
	// Unix socket paths are capped near 100 bytes; t.TempDir() can exceed that,
	// and so can macOS's default temp root once a holder socket sits under it.
	stateDir, err := os.MkdirTemp(shortTempRoot, "gxs")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(stateDir) })
	// Runs after the server stops (cleanups run last-in first-out).
	t.Cleanup(func() {
		if t.Failed() {
			reportServerLog(t, server.LogPath(filepath.Join(stateDir, "state")), os.Getenv)
		}
	})

	dirs := serverenv.In(t, stateDir)
	h := &Harness{
		tb:          t,
		StateDir:    filepath.Join(stateDir, "state"),
		SessionsDir: dirs.SessionsDir,
		TicketStore: store,

		ConversationsDir: dirs.ConversationsDir,
	}
	// Runs before the temp dir goes, so no session holder outlives the test.
	t.Cleanup(func() { stopSessionHolders(h.SessionsDir) })

	h.cfg = server.Config{StateDir: h.StateDir, SessionsDir: h.SessionsDir, ConversationsDir: h.ConversationsDir, Build: "test-build", TicketStore: h.TicketStore}
	// The production defaults: an implement launch with no model is refused.
	h.cfg.AgentsClaude, h.cfg.AgentsCodex = config.DefaultAgentsConfig().Claude, config.DefaultAgentsConfig().Codex
	h.cfg.NotifyChannels = settings.FromConfig(config.Default()).NotifyChannels
	h.cfg.WebPushContact = "me@example.com"
	// Desktop checks the two session kinds, as a migrated config does, so a
	// test counting session banners sees no server notice. WithChannel widens it.
	h.cfg.NotifyChannels.Desktop.Kinds = []string{notifykind.SessionAlert, notifykind.DesignQuestion}
	// Push checks the three kinds it sent before, for the same reason.
	h.cfg.NotifyChannels.Push.Kinds = []string{notifykind.SessionAlert, notifykind.DesignQuestion, notifykind.PausedTicket}
	// An empty registry, so a harness server never runs the real steps over a
	// seeded store. A test that wants migrations sets Config.Migrations.
	h.cfg.Migrations = &migrations.Registry{}
	h.cfg.RecentlyFinished = config.DefaultRecentlyFinished
	// The runner's wait N defaults to 5s, which every launch's slash
	// command prompt would sit out: the fake agent starts no turn.
	h.cfg.RunnerWait = 100 * time.Millisecond
	// No server test reads the real harness binaries for model lists.
	noModels := func(context.Context, string, []string) ([]commandlist.Model, error) {
		return []commandlist.Model{}, nil
	}
	h.cfg.Models = commandlist.NewModelCache(commandlist.ModelCacheDeps{Claude: noModels, Codex: noModels})
	// The merge locks go under the stateDir, not the real home's state dir.
	h.cfg.Env = dirs.Env
	// Never the server's own default, `<test binary> agent-holder`: a test
	// binary ignores that argument and re-runs its whole suite, forever. A
	// test that launches a pty session passes WithTestHolder.
	h.cfg.Holder = []string{"/nonexistent/servertest-no-holder"}
	// The holders end with this test process, unless a test passes another pid.
	h.cfg.Env = append(h.cfg.Env, TestPidEnv+"="+strconv.Itoa(os.Getpid()))
	// The fake program's side channels, per test rather than shared on the machine.
	h.cfg.Env = append(h.cfg.Env, agentfake.ProgramDirEnv+"="+agentfake.NewProgramDir(t))
	// Every merge pauses on ralphloop's 3s finish debounce; the fake agents
	// settle at once, so a hundredth keeps the order without the wait. The floor
	// keeps the finish debounce longer than a loaded machine's lag between the
	// run starting and its prompt turning the fake busy: a shorter one reads the
	// not-yet-busy fake as finished and reaps a stalled run.
	h.cfg.Sleep = func(d time.Duration) {
		scaled := d / 100
		if d >= time.Second {
			scaled = max(scaled, 300*time.Millisecond)
		}
		time.Sleep(scaled)
	}
	// Fake agents idle without a report and never leave idle after a nudge, so
	// the stall nudge is off unless a test sets its delay.
	h.cfg.StalledNudgeDelay = -1
	// Fake agents idle on run-end lines in unrelated tests; auto-advance is off
	// unless a test sets its countdown.
	h.cfg.AutoAdvanceDelay = -1
	// A reading runs claude and codex, which on a developer's machine read the
	// real login; the timer is off unless a test turns it on (WithLimitsReads).
	h.cfg.LimitsReadInterval = -1
	// LookPath answers a claude that cannot run; WithClaudeLogin turns the checks on.
	h.cfg.ClaudeLogin.Off = true
	// Tests write a transcript right after the server first looked for it, so
	// a remembered miss would hide it. Negative turns the miss cache off.
	h.cfg.TranscriptMissTTL = -1
	// Short polls so a test that waits for a tick gets it in milliseconds. Setting
	// PollInterval also turns off keepFresh's 15s backstop, so tests no longer
	// depend on store watch events arriving.
	h.cfg.PollInterval = PollInterval
	h.cfg.BudgetPollInterval = 100 * time.Millisecond
	h.cfg.ChatPollInterval = 100 * time.Millisecond
	h.cfg.GuardPoll = 200 * time.Millisecond
	for _, o := range opts {
		o(&h.cfg)
	}
	if h.cfg.Runner == nil {
		h.pty = &ptyHooks{tb: t, env: h.cfg.Env}
	}
	if h.cfg.Notifier == nil {
		h.Banners = &Banners{}
		h.cfg.Notifier = h.Banners
	}
	if h.cfg.Player == nil {
		h.Sounds = &Sounds{}
		h.cfg.Player = h.Sounds
	}
	if h.cfg.SessionPush == nil {
		h.Pushes = &Pushes{}
		h.cfg.SessionPush = h.Pushes
	}
	if h.cfg.SessionBannerDelay == 0 {
		h.cfg.SessionBannerDelay = SessionBannerDelay
	}
	// The real check reads ~/.claude.json, which would leak an extra-usage
	// notice into the chat on a machine that has it on.
	if h.cfg.ExtraUsageCheck == nil {
		h.cfg.ExtraUsageCheck = func() subscription.State { return subscription.StateDisabled }
	}
	// The real source reads the test machine's disk, and a default-threshold
	// reload could then send a warn notice into the chat.
	h.Disks = &FakeDisks{}
	if h.cfg.FreeSpace == nil {
		h.cfg.FreeSpace = h.Disks.Read
	}
	// Every program is on PATH unless a test marks it missing: the suites run
	// a fake in place of claude, and the machine may have no claude at all.
	h.Programs = &Programs{}
	if h.cfg.LookPath == nil {
		h.cfg.LookPath = h.Programs.LookPath
	}
	// The real source reads the test machine's CPU and memory.
	h.System = NewFakeSystem()
	if h.cfg.SystemHealth == nil {
		h.cfg.SystemHealth = h.System.Read
	}
	// The real source reads the test machine's process table.
	h.Processes = NewFakeProcesses()
	if h.cfg.ProcessSource == nil {
		h.cfg.ProcessSource = h.Processes
	}
	// The real runner would empty the developer's Go cache on a low-disk machine.
	if h.cfg.CleanupRunner == nil {
		h.cfg.CleanupRunner = func(context.Context, []string, string) ([]byte, error) { return nil, nil }
	}
	// The real sweep would delete the developer's stale temp dirs.
	if h.cfg.TempSweepDir == "" {
		h.cfg.TempSweepDir = t.TempDir()
	}
	// A real process scan would see the `go test` running this very test and wait.
	if h.cfg.CacheGateScan == nil {
		h.cfg.CacheGateScan = func() (bool, error) { return false, nil }
	}
	if h.cfg.GoCacheDir == nil {
		goCache := t.TempDir()
		h.cfg.GoCacheDir = func() (string, error) { return goCache, nil }
	}
	h.serve(t)
	return h
}

// Env is key as the server sees it in its Config.Env.
func (h *Harness) Env(key string) string { return harness.LookupEnv(h.cfg.Env, key) }

// Restart stops the server and starts a new one on the same state dir, as a
// crash-and-relaunch would. Web sign-in survives a restart: the login is kept
// in the state dir, so WebDo keeps working with the same cookie.
func (h *Harness) Restart(t *testing.T) {
	t.Helper()
	h.RestartAfter(t, func() {})
}

// RestartAfter is Restart with stopped run while no server is up.
func (h *Harness) RestartAfter(t *testing.T, stopped func()) {
	t.Helper()
	if err := h.Stop(); err != nil {
		t.Fatal(err)
	}
	stopped()
	h.serve(t)
}

// DropAgentsAtCleanup adds runners whose agents cleanup drops before it waits
// for runs to settle, for runners the config only reaches by name.
func (h *Harness) DropAgentsAtCleanup(rs ...agentrunner.Runner) {
	h.extraRunners = append(h.extraRunners, rs...)
}

// runners is every runner cleanup drops the agents of. RunnerFor is asked with
// empty names, which the test doubles that set it ignore.
func (h *Harness) runners() []agentrunner.Runner {
	rs := append([]agentrunner.Runner{h.cfg.Runner}, h.extraRunners...)
	if h.cfg.RunnerFor != nil {
		rs = append(rs, h.cfg.RunnerFor("", ""))
	}
	return rs
}

func (h *Harness) serve(t *testing.T) {
	t.Helper()
	if h.pty != nil {
		h.buildPty()
	}
	// A hold sleeps until its reset (an hour for a rate limit), which even
	// scaled down outlasts WaitSettled below. Cleanup cuts the sleep short.
	stopping := make(chan struct{})
	if sleep := h.cfg.Sleep; sleep != nil {
		h.cfg.Sleep = func(d time.Duration) {
			woke := make(chan struct{})
			go func() { sleep(d); close(woke) }()
			select {
			case <-woke:
			case <-stopping:
			}
		}
	}
	srv, err := server.New(h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	h.Server = srv
	trustWebRoot(h.StateDir)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx) }()
	var once sync.Once
	h.Stop = func() error {
		var err error
		once.Do(func() { cancel(); err = <-done })
		return err
	}
	t.Cleanup(func() {
		close(stopping)
		if err := h.Stop(); err != nil {
			t.Errorf("server: %v", err)
		}
		// Runs outlive Stop and still write to the ticket store; let them end
		// before t.TempDir's cleanup removes it. Their wait on an agent never
		// ends on its own, so drop the agents first.
		for _, r := range h.runners() {
			if sa, ok := r.(interface{ StopAll() }); ok {
				sa.StopAll()
			}
		}
		if h.pty != nil {
			h.stopAgents()
		}
		if !srv.WaitSettled(10 * time.Second) {
			t.Logf("servertest: a run was still settling 10s after stop")
		}
	})

	h.Client = apiclient.New(server.SocketPath(h.StateDir))
}
