package servertest

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/judgemcp"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest/holderstop"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/agentfake/codex"
	"github.com/elentok/gx/testutil/agentfake/tuiclaude"
)

// holderArg is the first argument that runs the test binary as a holder. An
// argument, not an env var: the holder's child inherits its env.
const holderArg = "servertest-agent-holder"

// TestPidEnv is the pid of the test process a test holder exits with, so a
// test killed before its cleanup leaves no holder running. Start puts it in
// the server's env.
const TestPidEnv = "GX_SERVERTEST_PID"

// HolderStartDelayEnv is a duration (such as "1s") the test holder sleeps for
// before it runs, so a test can end while its holder is still starting.
const HolderStartDelayEnv = "GX_SERVERTEST_HOLDER_START_DELAY"

// WithTestHolder hosts interactive sessions in the test binary itself, whose
// TestMain must call RunSessionProcesses. Pair it with the fake harness
// (agentfake.HarnessKind) so no session runs claude.
func WithTestHolder() func(*server.Config) {
	return func(c *server.Config) {
		requireSessionProcesses()
		c.Holder = []string{os.Args[0], holderArg}
	}
}

// WithEnv adds KEY=VALUE entries to the server's env, which its session holders
// and their agents inherit. An entry wins over the harness default for its key.
func WithEnv(entries ...string) func(*server.Config) {
	return func(c *server.Config) { c.Env = append(c.Env, entries...) }
}

// WithChatHarness makes the session chat read transcripts of kind's sessions
// instead of claude's.
func WithChatHarness(kind string) func(*server.Config) {
	return func(c *server.Config) { c.ChatHarness = kind }
}

// WithDefaultHarness sets the Default harness new sessions start on.
func WithDefaultHarness(kind string) func(*server.Config) {
	return func(c *server.Config) { c.AgentsDefaultHarness = kind }
}

// WithRemoteControlHarness lets fix-agent sessions of kind take the
// remote-control setting, as claude's do.
func WithRemoteControlHarness(kind string) func(*server.Config) {
	return func(c *server.Config) { c.RemoteControlHarness = kind }
}

// WithChatPollInterval shortens how often a working session's transcript size
// is checked.
func WithChatPollInterval(d time.Duration) func(*server.Config) {
	return func(c *server.Config) { c.ChatPollInterval = d }
}

// WithStallThreshold shortens how long a Working session's transcript may stay
// untouched before the session counts as stalled.
func WithStallThreshold(d time.Duration) func(*server.Config) {
	return func(c *server.Config) { c.StallThreshold = d }
}

// WithAutoAdvanceDelay turns auto-advance on with a countdown of d.
func WithAutoAdvanceDelay(d time.Duration) func(*server.Config) {
	return func(c *server.Config) { c.AutoAdvanceDelay = d }
}

// sessionProcessesRan is set by RunSessionProcesses. A test binary that spawns
// itself as a holder without it runs its whole suite again in every child, and
// each child spawns more: a fork storm that took a laptop down.
var sessionProcessesRan atomic.Bool

// requireSessionProcesses panics, before anything is spawned, when the test
// binary's TestMain never called RunSessionProcesses.
func requireSessionProcesses() {
	if !sessionProcessesRan.Load() {
		panic("servertest: this package's TestMain must call servertest.RunSessionProcesses(); without it the test binary re-runs itself as every holder and forks without end")
	}
}

// RunSessionProcesses registers the fake harness and, when the test binary
// was started as a session's holder or as the fake harness's program, runs
// that and exits. Call it first in TestMain.
func RunSessionProcesses() {
	sessionProcessesRan.Store(true)
	agentfake.RegisterHarness()
	// First: a fake Judge starts this binary as its MCP server, and that child
	// inherits the program markers checked below.
	if len(os.Args) > 1 && os.Args[1] == judgeMCPArg {
		runJudgeMCP(os.Args[2:])
	}
	if len(os.Args) > 1 && os.Args[1] == holderArg {
		if pid, err := strconv.Atoi(os.Getenv(TestPidEnv)); err == nil {
			go exitWithTest(pid)
		}
		if d, err := time.ParseDuration(os.Getenv(HolderStartDelayEnv)); err == nil {
			time.Sleep(d)
		}
		if err := runTestHolder(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	// After the holder check: the holder's env carries the program's marker.
	if os.Getenv(agentfake.ProgramEnv) == "1" {
		agentfake.Program()
	}
	if os.Getenv(agentfake.TUIEnv) == "1" {
		tuiclaude.TUIClaude()
	}
	if os.Getenv(agentfake.CodexEnv) == "1" {
		codex.TUICodex()
	}
}

// judgeMCPArg is the `gx judge-mcp` subcommand a Judge's launch runs.
const judgeMCPArg = "judge-mcp"

// runJudgeMCP serves a Judge's gx tools as `gx judge-mcp` does, and exits.
func runJudgeMCP(args []string) {
	cmd := judgemcp.New(judgemcp.Deps{Env: cmdbase.Env{
		Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr,
		Env: os.Environ(), Getenv: os.Getenv,
	}})
	cmd.SetArgs(args)
	if err := cmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

// exitWithTest ends the holder once the test process pid is gone. The
// holder's child goes with it, its pty hung up.
func exitWithTest(pid int) {
	for range time.Tick(200 * time.Millisecond) {
		if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			os.Exit(1)
		}
	}
}

// runTestHolder parses `gx agent-holder`'s flags.
func runTestHolder(args []string) error {
	fs := flag.NewFlagSet(holderArg, flag.ContinueOnError)
	var dir, kind string
	var opts holder.HolderOptions
	fs.StringVar(&opts.SessionID, "session-id", "", "")
	fs.StringVar(&kind, "harness", "", "")
	fs.StringVar(&opts.GXSession, "gx-session", "", "")
	fs.IntVar(&opts.Cols, "cols", 0, "")
	fs.IntVar(&opts.Rows, "rows", 0, "")
	fs.StringVar(&dir, "dir", "", "")
	fs.BoolVar(&opts.Trust, "trust", false, "")
	fs.IntVar(&opts.ProcCap, "proc-cap", 0, "")
	fs.BoolVar(&opts.HoldInput, "hold-input", false, "")
	if err := fs.Parse(args); err != nil {
		return err
	}
	holder.EnableResizeBeforeRead(&opts, dir)
	return holder.RunHarnessHolder(dir, agentrunner.Kind(kind), opts, fs.Args())
}

// stopSessionHolders stops every test holder under dir and waits for them to go.
func stopSessionHolders(dir string) { holderstop.Stop(dir, holderArg) }
