package serverctl

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/elentok/gx/agentrunner/deliver"
	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/limits"
	skillscmd "github.com/elentok/gx/cmd/skills"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/config/agentenv"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/migratefail"
	"github.com/elentok/gx/projectlock"
	"github.com/elentok/gx/runnerbuild"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/server/disk"
	"github.com/elentok/gx/server/health"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/settings"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/syshealth"
	"github.com/elentok/gx/tickets/ticketspec"
	"github.com/elentok/gx/version"
	"github.com/spf13/cobra"
)

// Deps is the hooks of `gx server` and its lifecycle verbs on top of the shared env.
type Deps struct {
	cmdbase.Env
	// Skills holds the `gx skills` hooks `gx server start` refreshes the bundle
	// with; its Env is unset, New fills it.
	Skills skillscmd.Deps
	// CheckCommand is the server's check of a gx command against gx's tree.
	CheckCommand func(words, flags []string) []ticketspec.CommandProblem
	// spawn replaces how `gx server start` launches the server; nil is the
	// real launch. Tests set it so no process is started.
	spawn spawnFunc
}

func (d Deps) dirs() config.Dirs { return d.Env.Dirs() }

func (d Deps) skillsDeps() skillscmd.Deps {
	s := d.Skills
	s.Env = d.Env
	return s
}

func getVersion() string { return version.Get() }

// New builds `gx server` with the lifecycle verbs and adds extra as further
// subcommands (root passes the API verbs).
func New(d Deps, extra ...*cobra.Command) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "server",
		Short: "orchestrator daemon commands",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return runServer(c.Context(), d)
		},
	}
	var statusJSON bool
	status := &cobra.Command{
		Use:   "status",
		Short: "show whether the server is running, with its pid and build",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return runServerStatus(c.Context(), d.dirs(), statusJSON, c.OutOrStdout())
		},
	}
	status.Flags().BoolVar(&statusJSON, "json", false, "emit structured JSON instead of human-readable text")
	var restartContinue bool
	restartCmd := &cobra.Command{
		Use:   "restart",
		Short: "stop the server, install the skill bundle and start it again (use after upgrading gx)",
		Long: `Stop the server and start it again. The start installs gx's skill bundle
first, like "gx server start". The new server migrates the ticket stores. The
stop does not wait for running tickets.`,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if restartContinue {
				return runServerRestartContinue(c.Context(), d, c.OutOrStdout())
			}
			return runServerRestart(c.Context(), d, c.OutOrStdout())
		},
	}
	restartCmd.Flags().BoolVar(&restartContinue, "continue", false, "log to restart.log (used by the web UI)")
	_ = restartCmd.Flags().MarkHidden("continue")
	cmd.AddCommand(status, &cobra.Command{
		Use:   "install",
		Short: "register a launchd agent that starts the server at login and after a crash (macOS)",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return runServerInstall(d.dirs(), c.OutOrStdout())
		},
	}, &cobra.Command{
		Use:   "uninstall",
		Short: "remove the launchd agent so the server no longer starts at login (macOS)",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return runServerUninstall(d.dirs(), c.OutOrStdout())
		},
	}, &cobra.Command{
		Use:   "start",
		Short: "install the skill bundle, then start the server detached from this terminal (no-op if already running)",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return runServerStartCmd(c.Context(), d, c.OutOrStdout())
		},
	}, restartCmd, &cobra.Command{
		Use:   "stop",
		Short: "stop the running server (SIGTERM) and wait for it to exit",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return runServerStop(c.Context(), d.dirs(), c.OutOrStdout())
		},
	})
	var logOpts serverLogsOpts
	logs := &cobra.Command{
		Use:   "logs",
		Short: "print the server log (server.log)",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			stateDir, err := d.dirs().StateDir()
			if err != nil {
				return err
			}
			ctx := c.Context()
			if ctx == nil {
				ctx = context.Background()
			}
			ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
			defer stop()
			return runServerLogs(ctx, server.LogPath(stateDir), logOpts, c.OutOrStdout())
		},
	}
	logs.Flags().BoolVarP(&logOpts.Follow, "follow", "f", false, "keep printing new lines as they are written")
	logs.Flags().StringVar(&logOpts.Level, "level", "", "minimum level to show: debug, info, warn or error")
	logs.Flags().BoolVar(&logOpts.JSON, "json", false, "print raw JSON lines instead of pretty output")
	cmd.AddCommand(logs)
	cmd.AddCommand(extra...)
	return cmd
}

// runServer runs the foreground server until interrupted.
func runServer(ctx context.Context, d Deps) error {
	defer projectlock.SetWaitHook(nil)()
	// A gxfixture server stops with the test binary that owns it.
	syshealth.WatchOwnerFromEnv(func() { _ = syscall.Kill(os.Getpid(), syscall.SIGTERM) })
	dirs := d.dirs()
	stateDir, err := dirs.StateDir()
	if err != nil {
		return err
	}
	cfg, err := dirs.Load()
	if err != nil {
		return err
	}
	agentVars, _ := agentenv.Build(os.Environ(), cfg.Agents.Env, nil)
	choice, err := preflightAgentRunner(cfg.AgentRunner, cfg.AgentRunnerDeprecated, cfg.Agents.DefaultHarness, agentVars, LiveProbe, server.LogPath(stateDir))
	if err != nil {
		return err
	}
	// The runners are built before the server, so the live headroom is read
	// through srvRef once the server exists; before that the config's value.
	var srvRef atomic.Pointer[server.Server]
	runnerOpts := runnerbuild.Options{ProcHeadroom: func() int {
		if s := srvRef.Load(); s != nil {
			return s.Settings().Load().Watchdog.UlimitHeadroom
		}
		return cfg.Watchdog.UlimitHeadroom
	}}
	ptyOverride := &runnerbuild.PtyOverride{}
	// Test hook: gxfixture widens how long a launch prompt may sit on an unknown
	// command, so a skill registry that fills late can still deliver it.
	if v := os.Getenv("GX_LAUNCH_UNKNOWN_GRACE"); v != "" {
		grace, err := time.ParseDuration(v)
		if err != nil {
			return fmt.Errorf("GX_LAUNCH_UNKNOWN_GRACE: %w", err)
		}
		ptyOverride.LaunchTimings = deliver.LaunchTimings{Window: grace, Grace: 3 * grace}
		// Test hook: a shorter retype interval fits a retype inside a short window.
		if v := os.Getenv("GX_LAUNCH_RETYPE_EVERY"); v != "" {
			every, err := time.ParseDuration(v)
			if err != nil {
				return fmt.Errorf("GX_LAUNCH_RETYPE_EVERY: %w", err)
			}
			ptyOverride.LaunchTimings.RetypeEvery = every
		}
	}
	runner, runnerFor := runnerbuild.New(choice, dirs.Environ(), stateDir, cfg.RunnerWait, runnerOpts, ptyOverride)
	configPath, err := dirs.FilePath()
	if err != nil {
		return err
	}
	var logLevel slog.Level
	if v := os.Getenv("GX_SERVER_LOG_LEVEL"); v != "" {
		if err := logLevel.UnmarshalText([]byte(v)); err != nil {
			return fmt.Errorf("GX_SERVER_LOG_LEVEL: %w", err)
		}
	}
	// Test hook: gxfixture shortens the run-end countdown so flows do not wait it out.
	var autoAdvanceDelay time.Duration
	if v := os.Getenv("GX_AUTO_ADVANCE_DELAY"); v != "" {
		if autoAdvanceDelay, err = time.ParseDuration(v); err != nil {
			return fmt.Errorf("GX_AUTO_ADVANCE_DELAY: %w", err)
		}
	}
	// Test hook: gxfixture shortens how long a command list is cached.
	var commandListAge time.Duration
	if v := os.Getenv("GX_COMMAND_LIST_AGE"); v != "" {
		if commandListAge, err = time.ParseDuration(v); err != nil {
			return fmt.Errorf("GX_COMMAND_LIST_AGE: %w", err)
		}
	}
	// Test hook: gxfixture shortens the stalled-session threshold for the stalled failure flow.
	var stallThreshold time.Duration
	if v := os.Getenv("GX_STALL_THRESHOLD"); v != "" {
		if stallThreshold, err = time.ParseDuration(v); err != nil {
			return fmt.Errorf("GX_STALL_THRESHOLD: %w", err)
		}
	}
	// Test hook: gxfixture reads free space from a file and shortens the watcher
	// interval, so a flow can steer the disk watcher from outside the process.
	var freeSpace func(string) (wire.DiskReading, error)
	if v := os.Getenv("GX_DISK_FREE_FILE"); v != "" {
		freeSpace = disk.FileFreeSpace(v)
	}
	var diskPollInterval time.Duration
	if v := os.Getenv("GX_DISK_WATCH_INTERVAL"); v != "" {
		if diskPollInterval, err = time.ParseDuration(v); err != nil {
			return fmt.Errorf("GX_DISK_WATCH_INTERVAL: %w", err)
		}
	}
	// Test hook: gxfixture shortens the usage sample scan, so a flow need not wait a minute.
	var usagePollInterval time.Duration
	if v := os.Getenv("GX_USAGE_POLL_INTERVAL"); v != "" {
		if usagePollInterval, err = time.ParseDuration(v); err != nil {
			return fmt.Errorf("GX_USAGE_POLL_INTERVAL: %w", err)
		}
	}
	// Test hook: gxfixture shortens the budget ledger poll, so a flow sees new spend within seconds.
	var budgetPollInterval time.Duration
	if v := os.Getenv("GX_BUDGET_POLL_INTERVAL"); v != "" {
		if budgetPollInterval, err = time.ParseDuration(v); err != nil {
			return fmt.Errorf("GX_BUDGET_POLL_INTERVAL: %w", err)
		}
	}
	// Test hook: gxfixture shortens the token ledger poll.
	var tokenPollInterval time.Duration
	if v := os.Getenv("GX_TOKEN_POLL_INTERVAL"); v != "" {
		if tokenPollInterval, err = time.ParseDuration(v); err != nil {
			return fmt.Errorf("GX_TOKEN_POLL_INTERVAL: %w", err)
		}
	}
	// Test hooks: gxfixture shortens the limits reading timer (negative is off)
	// and its reading timeout.
	var limitsReadInterval, limitsReadTimeout time.Duration
	if v := os.Getenv("GX_LIMITS_READ_INTERVAL"); v != "" {
		if limitsReadInterval, err = time.ParseDuration(v); err != nil {
			return fmt.Errorf("GX_LIMITS_READ_INTERVAL: %w", err)
		}
	}
	if v := os.Getenv("GX_LIMITS_READ_TIMEOUT"); v != "" {
		if limitsReadTimeout, err = time.ParseDuration(v); err != nil {
			return fmt.Errorf("GX_LIMITS_READ_TIMEOUT: %w", err)
		}
	}
	// Test hook: gxfixture shortens the wait between the hard limit's ctrl+c and closing the pane.
	var budgetKillGrace time.Duration
	if v := os.Getenv("GX_BUDGET_KILL_GRACE"); v != "" {
		if budgetKillGrace, err = time.ParseDuration(v); err != nil {
			return fmt.Errorf("GX_BUDGET_KILL_GRACE: %w", err)
		}
	}
	// Test hook: gxfixture shortens how often a running iteration ticks its guards.
	var guardPoll time.Duration
	if v := os.Getenv("GX_GUARD_POLL"); v != "" {
		if guardPoll, err = time.ParseDuration(v); err != nil {
			return fmt.Errorf("GX_GUARD_POLL: %w", err)
		}
	}
	// Test hook: gxfixture shortens the wait past a rate limit's reset.
	var rateLimitBuffer time.Duration
	if v := os.Getenv("GX_RATE_LIMIT_BUFFER"); v != "" {
		if rateLimitBuffer, err = time.ParseDuration(v); err != nil {
			return fmt.Errorf("GX_RATE_LIMIT_BUFFER: %w", err)
		}
	}
	// Test hook: gxfixture shortens the wait for a typed key or prompt to take effect.
	var promptGrace time.Duration
	if v := os.Getenv("GX_PROMPT_GRACE"); v != "" {
		if promptGrace, err = time.ParseDuration(v); err != nil {
			return fmt.Errorf("GX_PROMPT_GRACE: %w", err)
		}
	}
	// Test hook: gxfixture shortens a launch slash prompt's retype window and landed-check grace.
	var launchTimings deliver.LaunchTimings
	if v := os.Getenv("GX_LAUNCH_TIMINGS"); v != "" {
		d, perr := time.ParseDuration(v)
		if perr != nil {
			return fmt.Errorf("GX_LAUNCH_TIMINGS: %w", perr)
		}
		launchTimings = deliver.LaunchTimings{Grace: d, Window: d}
	}
	// Test hook: gxfixture reads CPU and memory from a control file and shortens the
	// health read interval, so a flow can steer the Tray meters from outside the process.
	var systemHealth syshealth.Reader
	if v := os.Getenv("GX_HEALTH_FILE"); v != "" {
		systemHealth = health.FileSystemHealth(v)
	}
	// Test hook: the process table for the cause lists comes from a control file too.
	var processSource syshealth.ProcessReader
	if v := os.Getenv("GX_HEALTH_PROCESSES"); v != "" {
		processSource = health.FileProcesses(v)
		if _, err := processSource.Read(); err != nil {
			return fmt.Errorf("GX_HEALTH_PROCESSES: %w", err)
		}
	}
	var healthPollInterval time.Duration
	if v := os.Getenv("GX_HEALTH_INTERVAL"); v != "" {
		if healthPollInterval, err = time.ParseDuration(v); err != nil {
			return fmt.Errorf("GX_HEALTH_INTERVAL: %w", err)
		}
	}
	// Test hook: gxfixture points the restart at a fake gx binary.
	restartBin := func() string { return restartBinary(d.dirs(), stateDir) }
	if v := os.Getenv("GX_RESTART_BINARY"); v != "" {
		restartBin = func() string { return v }
	}
	// Test hooks: gxfixture holds the start-up migration open and adds failing or noting steps.
	migrationReg, err := migrationHooks(os.Getenv)
	if err != nil {
		return err
	}
	// Test hook: gxfixture pins the day of the spend summary.
	spendNow, err := spendClock(os.Getenv)
	if err != nil {
		return err
	}
	// Test hooks: gxfixture shortens the Chat timers and points Telegram at a fake.
	chatHooks, err := chatTestHooks(os.Getenv)
	if err != nil {
		return err
	}
	serverSettings := settings.FromConfig(cfg)
	serverSettings.Chat.FlushInterval = chatHooks.FlushInterval
	serverSettings.Chat.ProgressInterval = chatHooks.ProgressInterval
	serverSettings.Chat.TelegramBaseURL = chatHooks.TelegramBaseURL
	srv, err := server.New(server.Config{CheckCommand: d.CheckCommand, Migrations: migrationReg, Settings: serverSettings, StateDir: stateDir, Build: getVersion(), SnapshotBuild: snapshotBuild(os.Getenv), SchedulesLoad: schedulesLoad(os.Getenv), Runner: runner, RunnerFor: runnerFor, RestartBinary: restartBin,
		TicketStore: cfg.TicketStore.Path, ConfigPath: configPath, AgentRunner: cfg.AgentRunner, RunnerWait: cfg.RunnerWait, WebAddr: cfg.Server.Web.Listen, LogLevel: logLevel,
		AutoAdvanceDelay: autoAdvanceDelay, CommandListAge: commandListAge, StallThreshold: stallThreshold, FreeSpace: freeSpace, DiskPollInterval: diskPollInterval, Env: d.Env.Env,
		SystemHealth: systemHealth, HealthPollInterval: healthPollInterval, UsagePollInterval: usagePollInterval, BudgetPollInterval: budgetPollInterval, TokenPollInterval: tokenPollInterval, LimitsReadInterval: limitsReadInterval, LimitsReadTimeout: limitsReadTimeout, PromptGrace: promptGrace, LaunchTimings: launchTimings, RateLimitResetBuffer: rateLimitBuffer, GuardPoll: guardPoll, BudgetKillGrace: budgetKillGrace, SpendNow: spendNow,
		ProcessSource: processSource, RefreshSkills: skillscmd.NewSharedRefresh(func() error { return skillscmd.Refresh(d.skillsDeps(), io.Discard) }).Refresh, ForkHookDir: os.Getenv("GX_FORK_HOOK_DIR"), WrapLateFinishScan: wrapLateFinishScan(os.Getenv), Sleep: fastSleep(os.Getenv), PollInterval: fastPollInterval(os.Getenv),
		PushAllowHTTPEndpoints: os.Getenv("GX_PUSH_ALLOW_HTTP_ENDPOINTS") == "1",
		// Test hooks: gxfixture moves the login clock and picks the platform's login checks.
		ClaudeLogin: claudelogin.Options{ClockFile: os.Getenv("GX_CLAUDE_LOGIN_CLOCK_FILE"), GOOS: os.Getenv("GX_CLAUDE_LOGIN_GOOS")},
		// Test hook: gxfixture turns judging off, so no fixture starts judges.
		JudgeFollowUps: os.Getenv("GX_NO_JUDGING") == "", ResumeEndedDesigns: true,
		StampDesignStats: true, AddMockReviews: true})
	if err != nil {
		return err
	}
	srvRef.Store(srv)
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	return srv.Serve(ctx)
}

// StatusInfo is the `gx server status --json` payload.
type StatusInfo struct {
	Running bool   `json:"running"`
	Pid     int    `json:"pid,omitempty"`
	Build   string `json:"build,omitempty"`
	Paused  bool   `json:"paused,omitempty"`
	// Migrating: the start-up migration of the projects is still running.
	Migrating bool `json:"migrating,omitempty"`
	// WebURL is the plain web UI URL; empty when the web listener is off.
	WebURL string `json:"web_url,omitempty"`
	// WebSetupCode and WebSetupExpires are set only while the web Setup code exists.
	WebSetupCode    string    `json:"web_setup_code,omitempty"`
	WebSetupExpires time.Time `json:"web_setup_expires,omitzero"`
	// WebFingerprint is the web root certificate's SHA-256 in 8 groups of 8.
	WebFingerprint string `json:"web_fingerprint,omitempty"`
	// Starting: a server holds the lock but does not answer yet. It builds the
	// ticket index before it opens its socket.
	Starting bool `json:"starting,omitempty"`
	// Stopping: the lock holder is shutting down and does not answer.
	Stopping bool     `json:"stopping,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
	// Budget is today's spend and limits; nil when the server did not answer.
	Budget *wire.BudgetStatus `json:"budget,omitempty"`
	// Config is the reload status; nil when there is nothing to show.
	Config *wire.ConfigStatus `json:"config,omitempty"`
	// ConfigError is why config.json does not load; status then uses defaults.
	ConfigError string `json:"config_error,omitempty"`
}

func runServerStatus(ctx context.Context, dirs config.Dirs, jsonOut bool, w io.Writer) error {
	if ctx == nil {
		ctx = context.Background()
	}
	c, err := cmdbase.ServerClient(dirs)
	if err != nil {
		return err
	}
	return runServerStatusWith(ctx, dirs, c, jsonOut, w)
}

func runServerStatusWith(ctx context.Context, dirs config.Dirs, c *apiclient.Client, jsonOut bool, w io.Writer) error {
	cfg, cfgErr := dirs.Load()
	if cfgErr != nil {
		cfg = config.Default()
	}
	info := StatusInfo{}
	n, err := c.Negotiate(ctx, getVersion())
	if err == nil {
		stateDir, serr := dirs.StateDir()
		if serr != nil {
			return serr
		}
		paused, perr := queue.QueuePaused(stateDir)
		if perr != nil {
			return perr
		}
		info = StatusInfo{Running: true, Pid: n.Pid, Build: n.Build, Paused: paused, Migrating: n.Migrating, Warnings: statusWarnings(n, cfg.TicketStore.Path)}
		if n.WebURL != "" {
			info.WebURL = n.WebURL
			if wi, werr := c.Web.Info(ctx); werr == nil && !wi.Refused {
				info.WebFingerprint = wi.Fingerprint
				if wi.SetupCode != "" {
					info.WebSetupCode, info.WebSetupExpires = wi.SetupCode, wi.SetupExpires
				}
				for _, host := range wi.LeftOutHosts {
					info.Warnings = append(info.Warnings, "web certificate leaves out allowed host "+host+": the root does not permit it")
				}
			}
		}
		if b, berr := c.Reads.Budget(ctx); berr == nil {
			info.Budget = &b
		}
		if st, serr := c.Admin.ConfigStatus(ctx); serr == nil && !st.Empty() {
			info.Config = &st
		}
	}
	if cfgErr != nil {
		info.ConfigError = cfgErr.Error()
	}
	if !info.Running {
		if stateDir, serr := dirs.StateDir(); serr == nil {
			if pid, held := server.LockHeldBy(stateDir); held {
				info.Pid = pid
				if _, stopping := server.StoppingHeldBy(stateDir); stopping {
					info.Stopping = true
				} else {
					info.Starting = true
				}
			}
		}
	}
	if jsonOut {
		via := cmdbase.ViaDirect
		if info.Running {
			via = cmdbase.ViaServer
		}
		return cmdbase.EncodeProvenance(w, info, via, cmdbase.CallerActor(os.Getwd))
	}
	if info.ConfigError != "" {
		if _, err = fmt.Fprintln(w, "config error: "+info.ConfigError); err != nil {
			return err
		}
	}
	if info.Stopping {
		_, werr := fmt.Fprintf(w, "stopping (pid %d): shutting down, not answering\n", info.Pid)
		return werr
	}
	if info.Starting {
		_, werr := fmt.Fprintf(w, "starting (pid %d): indexing the ticket store, not answering yet\n", info.Pid)
		return werr
	}
	if !info.Running {
		_, werr := fmt.Fprintln(w, "not running")
		return werr
	}
	if _, err = fmt.Fprintf(w, "running\npid: %d\nbuild: %s\n", info.Pid, info.Build); err != nil {
		return err
	}
	if info.WebURL != "" {
		if _, err = fmt.Fprintln(w, "web: "+info.WebURL); err != nil {
			return err
		}
	}
	if info.WebSetupCode != "" {
		if _, err = fmt.Fprintln(w, cmdbase.SetupCodeLine(info.WebSetupCode, info.WebSetupExpires)); err != nil {
			return err
		}
	}
	if info.WebFingerprint != "" {
		if _, err = fmt.Fprintln(w, "fingerprint: "+info.WebFingerprint); err != nil {
			return err
		}
	}
	if info.Migrating {
		if _, err = fmt.Fprintln(w, "migrating: updating the ticket store, new tickets wait"); err != nil {
			return err
		}
	}
	if info.Paused {
		if _, err = fmt.Fprintln(w, "queue: paused (gx server queue resume)"); err != nil {
			return err
		}
	}
	if info.Budget != nil {
		if _, err = fmt.Fprintln(w, "budget: "+limits.BudgetLine(*info.Budget)); err != nil {
			return err
		}
	}
	if info.Config != nil {
		if err = cmdbase.WriteConfigBlock(w, *info.Config, time.Now()); err != nil {
			return err
		}
	}
	for _, warning := range info.Warnings {
		if _, err = fmt.Fprintln(w, "warning: "+warning); err != nil {
			return err
		}
	}
	return nil
}

// statusWarnings lists what `gx server status` flags. n.Hint covers the
// binary-on-disk-vs-running-build mismatch (and API mismatch).
func statusWarnings(n apiclient.Negotiation, storePath string) []string {
	var out []string
	if n.WebError != "" {
		out = append(out, "web UI listener failed to bind: "+n.WebError)
	}
	if n.Hint != "" {
		out = append(out, n.Hint)
	}
	if !hasPushRemote(storePath) {
		out = append(out, "ticket store has no push remote configured; tickets are not backed up")
	}
	return out
}

func hasPushRemote(storePath string) bool {
	remotes, err := git.ListRemotes(git.Repo{Root: storePath})
	return err == nil && len(remotes) > 0
}

// spawnFunc launches a detached server; its error is the launch failure. exited
// closes when that server's process ends, and is nil when there is no child to
// watch.
type spawnFunc func() (exited <-chan struct{}, err error)

// startPlan is how runServerStart launches a server and reports its failure.
type startPlan struct {
	stateDir string
	spawn    spawnFunc
	// diagnose, when not nil, runs once if the server never answers and returns
	// the path of a report to name in the error.
	diagnose func() string
	// timeout is how long to wait for the server to answer; zero is stopTimeout.
	timeout time.Duration
}

// runServerStart is idempotent: a server that already answers is left alone.
func runServerStart(ctx context.Context, c *apiclient.Client, w io.Writer, p startPlan) error {
	if h, err := c.Handshake(ctx); err == nil {
		_, werr := fmt.Fprintf(w, "already running (pid %d)\n", h.Pid)
		return werr
	}
	logPath := server.LogPath(p.stateDir)
	// Only what this start logs can name its cause.
	offset := fileSize(logPath)
	exited, err := p.spawn()
	if err != nil {
		return err
	}
	timeout := p.timeout
	if timeout == 0 {
		timeout = stopTimeout
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		// Read before the handshake, so a child that answered and then exited
		// is not reported as never started.
		gone := isClosed(exited)
		if h, err := c.Handshake(ctx); err == nil {
			_, werr := fmt.Fprintf(w, "started (pid %d)\n", h.Pid)
			return werr
		}
		// Our child also exits when it loses the lock to a server that is
		// still starting; that one may yet answer.
		if _, held := server.LockHeldBy(p.stateDir); gone && !held {
			return startError("server did not start", ", ", startFailureCause(logPath, offset), true)
		}
		time.Sleep(50 * time.Millisecond)
	}
	msg := fmt.Sprintf("server did not answer within %s", timeout)
	if p.diagnose != nil {
		if report := p.diagnose(); report != "" {
			msg += fmt.Sprintf(" (launchd state saved to %s)", report)
		}
	}
	return startError(msg, ": ", startFailureCause(logPath, offset), false)
}

// spawnDetached re-executes this binary as `gx server` in its own session with
// no terminal, so closing the launching terminal cannot stop it. exec.Cmd
// already closes every fd except stdio, and stdio is /dev/null plus the log.
func spawnDetached(env []string, stateDir string) spawnFunc {
	return func() (<-chan struct{}, error) {
		exe, err := os.Executable()
		if err != nil {
			return nil, err
		}
		if err := os.MkdirAll(stateDir, 0o700); err != nil {
			return nil, err
		}
		logf, err := os.OpenFile(server.LogPath(stateDir), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return nil, err
		}
		defer logf.Close()
		return startAndReap(detachedServerCmd(exe, env, logf))
	}
}

// startAndReap starts child and closes exited once it has been waited for.
func startAndReap(child *exec.Cmd) (<-chan struct{}, error) {
	if err := child.Start(); err != nil {
		return nil, fmt.Errorf("start server: %w", err)
	}
	// A second restart or stop can beat our first handshake. Reap the
	// child while we're alive so waitForExit never waits on a zombie.
	exited := make(chan struct{})
	go func() {
		_ = child.Wait()
		close(exited)
	}()
	return exited, nil
}

// detachedServerCmd builds the `gx server` child spawnDetached starts, running
// under env.
func detachedServerCmd(exe string, env []string, logf *os.File) *exec.Cmd {
	child := exec.Command(exe, "server")
	child.Env = append([]string{}, env...)
	child.Stdout, child.Stderr = logf, logf // Stdin nil = /dev/null
	child.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return child
}

// installedService returns the OS supervisor when `gx server install` has been
// run for stateDir, nil otherwise. Once installed it is the only way to start
// that server.
func installedService(dirs config.Dirs, stateDir string) serviceManager {
	a, err := newLaunchdAgent(dirs, stateDir)
	if err != nil || !a.servesThisStateDir() {
		return nil
	}
	return a
}

func runServerInstall(dirs config.Dirs, w io.Writer) error {
	stateDir, err := dirs.StateDir()
	if err != nil {
		return err
	}
	a, err := newLaunchdAgent(dirs, stateDir)
	if err != nil {
		return err
	}
	if err := a.Install(); err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "installed %s\n", a.plistPath())
	return err
}

func runServerUninstall(dirs config.Dirs, w io.Writer) error {
	stateDir, err := dirs.StateDir()
	if err != nil {
		return err
	}
	a, err := newLaunchdAgent(dirs, stateDir)
	if err != nil {
		return err
	}
	return a.Uninstall(w)
}

// runServerStartCmd installs the skill bundle, then starts the server. A
// skill install problem is a warning, never a failed start.
func runServerStartCmd(ctx context.Context, d Deps, w io.Writer) error {
	dirs := d.dirs()
	if ctx == nil {
		ctx = context.Background()
	}
	stateDir, err := dirs.StateDir()
	if err != nil {
		return err
	}
	_ = skillscmd.Refresh(d.skillsDeps(), w) // a problem is already printed as a warning
	c, err := cmdbase.ServerClient(dirs)
	if err != nil {
		return err
	}
	plan := startPlan{stateDir: stateDir, spawn: d.spawn}
	if plan.spawn == nil {
		plan.spawn, plan.diagnose = serverSpawn(dirs, stateDir)
	}
	return runServerStart(ctx, c, w, plan)
}

// serverSpawn is the installed service when there is one, else a detached child.
// The second result saves the service's state after a failed start; it is nil
// without a service.
func serverSpawn(dirs config.Dirs, stateDir string) (spawnFunc, func() string) {
	if svc := installedService(dirs, stateDir); svc != nil {
		// launchd owns the process, so there is no child to watch.
		start := func() (<-chan struct{}, error) { return nil, svc.Start() }
		return start, func() string { return saveStartFailure(stateDir, svc) }
	}
	env, err := serverSpawnEnv(dirs)
	if err != nil {
		return func() (<-chan struct{}, error) { return nil, err }, nil
	}
	return spawnDetached(env, stateDir), nil
}

// Starter is runServerStart without output, for the TUI.
func Starter(dirs config.Dirs, c *apiclient.Client) func(context.Context) error {
	return func(ctx context.Context) error {
		stateDir, err := dirs.StateDir()
		if err != nil {
			return err
		}
		spawn, diagnose := serverSpawn(dirs, stateDir)
		return runServerStart(ctx, c, io.Discard, startPlan{stateDir: stateDir, spawn: spawn, diagnose: diagnose})
	}
}

func runServerRestart(ctx context.Context, d Deps, w io.Writer) error {
	dirs := d.dirs()
	return restartSteps(
		func() error { return runServerStop(ctx, dirs, w) },
		func() error { return runServerStartCmd(ctx, d, w) },
	)
}

// runServerRestartContinue is the restart the web UI runs. Output goes to w
// and to the fixed restart log.
func runServerRestartContinue(ctx context.Context, d Deps, w io.Writer) error {
	logf, err := openRestartLog(d.dirs())
	if err != nil {
		return err
	}
	defer logf.Close()
	return runServerRestart(ctx, d, io.MultiWriter(w, logf))
}

func openRestartLog(dirs config.Dirs) (*os.File, error) {
	stateDir, err := dirs.StateDir()
	if err != nil {
		return nil, err
	}
	return os.OpenFile(migratefail.RestartLogPath(stateDir), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
}

// restartSteps stops, then starts. A failed stop does not start.
func restartSteps(stop, start func() error) error {
	if err := stop(); err != nil {
		return err
	}
	return start()
}

func runServerStop(ctx context.Context, dirs config.Dirs, w io.Writer) error {
	stateDir, err := dirs.StateDir()
	if err != nil {
		return err
	}
	c, err := cmdbase.ServerClient(dirs)
	if err != nil {
		return err
	}
	sig := func(pid int) error { return syscall.Kill(pid, syscall.SIGTERM) }
	if svc := installedService(dirs, stateDir); svc != nil {
		sig = func(int) error { return svc.Stop() }
	}
	return stopServer(ctx, c, w, sig)
}

// stopServer signals the server and returns once it stops answering, which
// happens after Serve has released the lock.
func stopServer(ctx context.Context, c *apiclient.Client, w io.Writer, signal func(pid int) error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	h, err := c.Handshake(ctx)
	if err != nil {
		_, werr := fmt.Fprintln(w, "not running")
		return werr
	}
	if err := signal(h.Pid); err != nil {
		return fmt.Errorf("signal server (pid %d): %w", h.Pid, err)
	}
	deadline := time.Now().Add(stopTimeout)
	for time.Now().Before(deadline) {
		if _, err := c.Handshake(ctx); err != nil {
			// The socket closes before the process exits. A launchd kickstart
			// in that gap sees the job still running and does nothing, so
			// restart would leave the server stopped.
			if err := waitForExit(h.Pid, deadline, syshealth.PidAlive); err != nil {
				return err
			}
			_, werr := fmt.Fprintf(w, "stopped (pid %d)\n", h.Pid)
			return werr
		}
		time.Sleep(50 * time.Millisecond)
	}
	return fmt.Errorf("server (pid %d) still running after %s", h.Pid, stopTimeout)
}

// waitForExit polls until pid is gone or deadline passes.
func waitForExit(pid int, deadline time.Time, alive func(pid int) bool) error {
	for alive(pid) {
		if !time.Now().Before(deadline) {
			return fmt.Errorf("server (pid %d) still running after %s", pid, stopTimeout)
		}
		time.Sleep(50 * time.Millisecond)
	}
	return nil
}

// stopTimeout outlasts server.DefaultMergeStopTimeout so a stop that waits for a
// merge is not reported as a failure.
const stopTimeout = server.DefaultMergeStopTimeout + 15*time.Second
