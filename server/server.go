// Package server is the orchestrator daemon: HTTP/JSON over a unix socket in
// the state dir, routes under /v1/. Its writes are the server-wide queue in the
// state dir and the claim of a queued root's frontier ticket.
package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/elentok/gx/git/pr"
	schedrec "github.com/elentok/gx/schedules"
	"github.com/elentok/gx/server/diffdir"
	"github.com/elentok/gx/server/prflow"
	"github.com/elentok/gx/server/queue"
	srvrecovery "github.com/elentok/gx/server/recovery"
	"github.com/elentok/gx/server/rest"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/sched"
	"github.com/elentok/gx/server/schedules"
	"github.com/elentok/gx/server/scratchpad"
	"github.com/elentok/gx/server/sessioncost"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/sessions/alerting"
	"github.com/elentok/gx/server/socketpath"

	"github.com/elentok/gx/config"
	cfgregistry "github.com/elentok/gx/config/registry"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/osnotify"
	"github.com/elentok/gx/ralphloop/notify"
	"github.com/elentok/gx/server/archive"
	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/budget"
	"github.com/elentok/gx/server/chatdrafts"
	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/server/cleanup"
	"github.com/elentok/gx/server/designs"
	"github.com/elentok/gx/server/devbuild"
	"github.com/elentok/gx/server/devvite"
	"github.com/elentok/gx/server/diff"
	"github.com/elentok/gx/server/diffcomments"
	"github.com/elentok/gx/server/disk"
	"github.com/elentok/gx/server/drafthistory"
	"github.com/elentok/gx/server/epics"
	"github.com/elentok/gx/server/epics/ticketdetail"
	harnesschoice "github.com/elentok/gx/server/harness"
	"github.com/elentok/gx/server/health"
	"github.com/elentok/gx/server/index"
	"github.com/elentok/gx/server/judgeratio"
	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/server/lifecycle"
	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/mockreview"
	"github.com/elentok/gx/server/mockreview/mockreviewwire"
	"github.com/elentok/gx/server/notifyadapters"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/sessions/chat/filecache"
	"github.com/elentok/gx/server/sessions/chat/livereads"
	"github.com/elentok/gx/server/sessions/fixagent"
	sessprompt "github.com/elentok/gx/server/sessions/prompt"
	"github.com/elentok/gx/server/sessions/startdesign"
	"github.com/elentok/gx/server/sessions/startinitiative"
	"github.com/elentok/gx/server/sessions/webattach"
	"github.com/elentok/gx/server/settings"
	"github.com/elentok/gx/server/settingsapi"
	"github.com/elentok/gx/server/smalltaskpass"
	"github.com/elentok/gx/server/stats"
	"github.com/elentok/gx/server/ticketops"
	"github.com/elentok/gx/server/ticketwrite"
	"github.com/elentok/gx/server/tips"
	"github.com/elentok/gx/server/web"
	"github.com/elentok/gx/server/webpush"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/server/workspaces"
	"github.com/elentok/gx/sound"
	"github.com/elentok/gx/syshealth"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tokenledger"
	"github.com/elentok/gx/webperf"
)

// NoticeServerStarted is the chat notice kind sent when Serve begins.
const NoticeServerStarted = "server-started"

// SocketPath is where the server listens inside stateDir.
func SocketPath(stateDir string) string { return socketpath.Path(stateDir) }

// Settings are the Config fields a config reload may change. The server reads
// them through an atomic snapshot (Server.settings.Load), never from Config.
// It is an alias so the many readers and hand-built test values keep the name.
type Settings = settings.Settings

// Server owns the state-dir lock and the listening socket.
type Server struct {
	cfg Config
	// routes is every endpoint (assembleRoutes), gathered once in New.
	routes []wire.Route
	// restarter serves the restart check and the restart; startup runs the steps
	// that wait for the migrations.
	restarter *lifecycle.Restarter
	startup   *lifecycle.Startup
	// settings is the live copy of cfg.Settings, its reload, status, config
	// watcher and store commit loop. A reader loads it once per decision; a
	// reload swaps in a new value and never mutates the old one.
	settings settings.Holder
	disks    *disk.Disk
	health   *health.Health
	// claudeLogin is wired in claudeloginwire.go.
	claudeLogin *claudelogin.Login
	// schedState and schedRunner start Scheduled runs at each set time.
	schedState  *schedules.State
	schedRunner *schedules.Scheduler
	schedules   *schedules.Schedules
	// sessionChat reads the sessions' transcripts; liveReads reads their
	// commands, permissions and screens.
	sessionChat *chat.Chat
	liveReads   *livereads.Reads
	// diffDirs caches which session directories can show a diff; the session
	// Manager and the Queue's agent rows share it.
	diffDirs *diffdir.Checker
	// prompt holds the auto-advance countdowns and the turn settling.
	prompt     *sessprompt.Prompt
	webAttach  *webattach.Attaches
	lock       *lifecycle.Lock
	ln         net.Listener
	http       *http.Server
	web        *web.Web // the web listener; off unless Config.WebAddr is set and bound
	vite       *devvite.Supervisor
	viteServed atomic.Bool // the web UI is served from Vite, so a swap away needs a reload; see devmode.go
	devBuild   *devbuild.Builder
	logf       *lifecycle.RotatingFile
	log        *slog.Logger
	// vapid is the Web Push key pair, loaded once in New.
	vapid          *webpush.Keys
	push           *webpush.Dispatcher
	idx            *index.Index
	harness        *harnesschoice.Harness
	settingsWriter *settingsapi.Writer
	projects       *projects.Registry
	migrationView
	checks  *projects.Checks
	cleanup *cleanup.Cleanup
	archive *archive.Archive

	queue      *queue.Queue
	afk        *queue.AFK
	rest       *rest.Runner
	workspaces *workspaces.Store
	// diffComments is shared by the Diff routes and the archive re-key.
	diffComments *diffcomments.Store
	oneOffs      *queue.OneOffs
	budget       *budget.Budget
	tokens       *tokenledger.Ledger
	webPerf      *webperf.Store
	limits       *limits.Limits
	stats        *stats.Stats
	statsPins    *stats.Pins
	sessionCost  *sessioncost.Checker
	smallTasks   *smalltaskpass.Pass
	diff         *diff.Diff
	tips         *tips.Tips
	judges       *judges.Judges
	// judgeQuestions latches the notice that Judge questions wait.
	judgeQuestions judgeQuestions
	events         *broker.Broker
	writer         *ticketwrite.Writer
	ops            *ticketops.Ops
	pauseHold      ticketwrite.RecoveryHold
	recovery       *srvrecovery.Recovery
	mergeParts
	scheduler *sched.Scheduler

	chat     *notify.ServerChat // never nil; sends nothing when no destination is configured
	registry *runs.Registry
	progress *sched.ProgressTimer
	prWatch  *prflow.Watcher // polls open PRs; see prwatch.go
	// PR is the PR flow surface; see prwatch.go.
	PR PRFlow
	// prReasons and prMergedHook belong to the PR open step; see propen.go.
	prReasons    prflow.Reasons
	prMergedHook func(queue.RootRef, pr.HeadPR)
	prPushes     pushStop
	reclaimer    *sched.Reclaimer
	launcher     *sched.Launcher
	guards       *runs.Guards
	explain      *sched.Explainer
	// sessions creates, stops and watches the sessions; resumer brings them back.
	sessions *sessions.Manager
	resumer  *sessions.Resumer
	fixAgent *fixagent.FixAgent
	// startDesign starts the Backlog's Start Design chats.
	startDesign *startdesign.StartDesign
	// initiativeStarter starts an Initiative's gx-initiative session.
	initiativeStarter *startinitiative.Starter
	// designs opens, cleans up and deletes the Design sessions; the Manager calls it back.
	designs *designs.Designs
	// chatDrafts serves the chat draft routes; see chatdraftsdeps.go.
	chatDrafts *chatdrafts.ChatDrafts
	scratchpad *scratchpad.Scratchpad
	// draftHistory is the one Draft history store: the history list route and
	// the chat draft, Design draft and Prompt code all use it.
	draftHistory *drafthistory.Store
	focus        *sessions.FocusReports
	epics        *epics.Epics
	detail       *ticketdetail.Details
	// channels is what the notification channels read from this server.
	channels *notifyadapters.Deps
}

// New prepares the state dir, takes the server lock and binds the socket.
// It does not serve until Serve is called.
func New(cfg Config) (*Server, error) {
	if cfg.Env == nil {
		cfg.Env = os.Environ()
	}
	if cfg.LookPath == nil {
		cfg.LookPath = harnesschoice.DefaultLookPath(cfg.Env)
	}
	if cfg.Runner == nil {
		return nil, errors.New("server: Config.Runner is required: the server builds no default runner")
	}
	// s is built far below; the predicate reads the Rest runner through it.
	var s *Server
	quiet := func() bool { return s != nil && s.rest != nil && s.rest.Quiet() }
	if cfg.Notifier == nil {
		cfg.Notifier = osnotify.NewSystemNotifier()
	}
	// The Desktop switch drops every banner and sound, system banners included.
	desktopOff := func() bool {
		if s == nil {
			return false
		}
		cur := s.settings.Load()
		return cur != nil && !cur.NotifyChannels.Desktop.Enabled
	}
	silent := func() bool { return quiet() || desktopOff() }
	cfg.Notifier = quietNotifier{next: cfg.Notifier, quiet: silent}
	if cfg.ProcessSource == nil {
		cfg.ProcessSource = syshealth.DefaultProcess()
	}
	if cfg.SessionBannerDelay == 0 {
		cfg.SessionBannerDelay = alerting.DefaultDelay
	}
	if cfg.ChatPollInterval == 0 {
		cfg.ChatPollInterval = chat.DefaultPollInterval
	}
	if cfg.Chat.GateStatePath == "" {
		cfg.Chat.GateStatePath = notify.NotificationStatePath(cfg.StateDir)
	}
	if cfg.StallThreshold == 0 {
		cfg.StallThreshold = chat.DefaultStallThreshold
	}
	if cfg.TurnSettleTimeout == 0 {
		cfg.TurnSettleTimeout = sessprompt.DefaultTurnSettleTimeout
	}
	if cfg.TranscriptMissTTL == 0 {
		cfg.TranscriptMissTTL = filecache.DefaultTranscriptMissTTL
	}
	if cfg.SessionsDir == "" {
		data, err := config.DataDir()
		if err != nil {
			return nil, err
		}
		cfg.SessionsDir = filepath.Join(data, "sessions")
	}
	if cfg.ConversationsDir == "" {
		dir, err := conversations.DirIn(config.DirsFrom(cfg.Env))
		if err != nil {
			return nil, err
		}
		cfg.ConversationsDir = dir
	}
	if err := conversations.MarkStarted(cfg.ConversationsDir, time.Now()); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(cfg.StateDir, 0o700); err != nil {
		return nil, err
	}
	// MkdirAll leaves a pre-existing dir's mode alone; the socket's only
	// protection beyond its own mode is the dir, so enforce it.
	if err := os.Chmod(cfg.StateDir, 0o700); err != nil {
		return nil, err
	}
	lock, err := lifecycle.AcquireLock(filepath.Join(cfg.StateDir, lifecycle.LockFileName))
	if err != nil {
		return nil, err
	}
	if cfg.TicketStore != "" {
		if err := projects.EnsureScratchProject(cfg.TicketStore); err != nil {
			lock.Release()
			return nil, fmt.Errorf("create scratch project: %w", err)
		}
		if err := projects.PruneScratchWorkspace(cfg.TicketStore); err != nil {
			lock.Release()
			return nil, fmt.Errorf("prune scratch workspace: %w", err)
		}
	}
	events := broker.New(cfg.SubscriberBuffer)
	q, err := queue.OpenQueue(cfg.StateDir)
	if err != nil {
		lock.Release()
		return nil, fmt.Errorf("load queue: %w", err)
	}
	afk, err := queue.OpenAFK(cfg.StateDir, events)
	if err != nil {
		lock.Release()
		return nil, fmt.Errorf("load afk mode: %w", err)
	}
	restClock := cfg.RestClock
	if restClock == nil {
		restClock = time.Now
	}
	restRunner, err := rest.Open(cfg.StateDir, events, func() config.MentalHealthConfig { return s.settings.Load().MentalHealth }, restClock)
	if err != nil {
		lock.Release()
		return nil, fmt.Errorf("load rest state: %w", err)
	}
	cfg.Chat.Quiet = restRunner
	policy := &notifyadapters.ChatPolicy{}
	cfg.Chat.Policy = policy
	desktop := &notifyadapters.Desktop{}
	cfg.Chat.Desktop = desktop
	pushChannel := &pushAdapter{}
	cfg.Chat.Push = pushChannel
	webToast := &notifyadapters.WebToast{}
	cfg.Chat.WebToast = webToast
	wsStore, err := workspaces.Open(cfg.StateDir, events, func() workspaces.Directory { return workspacesDirectory{s} })
	if err != nil {
		lock.Release()
		return nil, fmt.Errorf("load workspaces: %w", err)
	}
	tokens, err := tokenledger.Open(cfg.StateDir)
	if err != nil {
		lock.Release()
		return nil, fmt.Errorf("load token ledger: %w", err)
	}
	statsPins, err := stats.OpenPins(cfg.StateDir)
	if err != nil {
		lock.Release()
		return nil, fmt.Errorf("load stats pins: %w", err)
	}
	clock := cfg.Clock
	if clock == nil {
		clock = time.Now
	}
	webPerf, err := webperf.Open(cfg.StateDir, clock)
	if err != nil {
		lock.Release()
		return nil, fmt.Errorf("open web performance store: %w", err)
	}
	sock := SocketPath(cfg.StateDir)
	// We hold the lock, so any socket file is stale from a crashed server.
	_ = os.Remove(sock)
	ln, err := net.Listen("unix", sock)
	if err != nil {
		lock.Release()
		return nil, err
	}
	if err := os.Chmod(sock, 0o600); err != nil {
		ln.Close()
		lock.Release()
		return nil, err
	}
	logf, err := lifecycle.OpenServerLog(cfg.StateDir)
	if err != nil {
		ln.Close()
		lock.Release()
		return nil, err
	}
	log := slog.New(slog.NewJSONHandler(logf, &slog.HandlerOptions{Level: cfg.LogLevel}))
	warnIgnoredDevURL(log, cfg.ConfigPath)
	settings.MigrateConfigFile(log, cfg.ConfigPath)
	idx := index.New(cfg.TicketStore, events, log)
	vapid, err := webpush.LoadOrCreate(cfg.StateDir, log)
	if err != nil {
		ln.Close()
		_ = logf.Close()
		lock.Release()
		return nil, fmt.Errorf("load web push keys: %w", err)
	}
	registry, savedRuns, err := runs.Open(cfg.StateDir, log)
	if err != nil {
		ln.Close()
		_ = logf.Close()
		lock.Release()
		return nil, fmt.Errorf("load runs: %w", err)
	}
	s = &Server{
		cfg:  cfg,
		lock: lock,
		ln:   ln,
		logf: logf,
		log:  log,
		idx:  idx,

		vapid: vapid,

		chat:     notify.NewServerChat(cfg.Chat),
		registry: registry,
		prPushes: newPushStop(),

		queue: q,
		afk:   afk,
		rest:  restRunner,

		workspaces: wsStore,
		tokens:     tokens,
		webPerf:    webPerf,
		statsPins:  statsPins,
		events:     events,
		guards:     runs.NewGuards(),

		focus: sessions.NewFocusReports(),
	}
	s.channels = newChannelDeps(s)
	policy.Settings, desktop.Deps, webToast.Deps = &s.settings, s.channels, s.channels
	pushChannel.s = s
	s.restarter = s.newRestarter()
	s.initProjects()
	// A project write drops the project cache's snapshot.
	s.settingsWriter = &settingsapi.Writer{Registry: cfgregistry.Default(), GlobalPath: cfg.ConfigPath, ProjectDir: s.projects.Dir, ProjectWritten: s.idx.ProjectCache().Invalidate}
	s.startup = lifecycle.NewStartup(startupHost{s}, log)
	s.harness = harnesschoice.New(harnesschoice.Deps{
		Config: harnesschoice.Config{
			Env: cfg.Env, LookPath: cfg.LookPath, Runner: cfg.Runner, RunnerFor: cfg.RunnerFor,
			AgentRunner: cfg.AgentRunner, ConfigPath: cfg.ConfigPath,
		},
		Host: sessionHost{s}, Log: log, Index: idx, Projects: s.projects, Queue: q, Registry: registry, Settings: &s.settings,
		Writer: s.settingsWriter,
	})
	// The ledger loads here, after the listeners, so a failure releases them as a runs failure does.
	s.budget, err = budget.New(budget.Deps{
		Config: budget.Config{
			StateDir: cfg.StateDir, SoftLimit: cfg.BudgetSoftLimit, HardLimit: cfg.BudgetHardLimit,
			KillGrace: cfg.BudgetKillGrace, PollInterval: cfg.BudgetPollInterval,
			HardLimitGrace: cfg.HardLimitGrace, EventInterval: cfg.BudgetEventInterval, EventClock: cfg.BudgetEventClock, Env: cfg.Env,
			ExtraUsageCheck: cfg.ExtraUsageCheck,
		},
		Settings: &s.settings, Projects: s.projects, Index: idx, Registry: registry, Harness: s.harness,
		Events: events, Guards: s.guards, Chat: s.chat, Log: log, Host: budgetHost{s},
	})
	if err != nil {
		ln.Close()
		_ = logf.Close()
		lock.Release()
		return nil, fmt.Errorf("load budget ledger: %w", err)
	}
	host := queueHost{sessionHost{s}, s.harness}
	s.diffDirs = diffdir.New(cfg.TicketStore, cfg.DiffCommonDir)
	s.queue.Attach(queue.QueueDeps{Events: events, Guards: s.guards, Index: idx, Projects: s.projects, Registry: registry, Host: host, DiffDirs: s.diffDirs})
	s.oneOffs = queue.NewOneOffs(queue.OneOffsDeps{Queue: s.queue, Index: idx, Projects: s.projects, Registry: registry, Events: events, Log: log, Chat: s.chat, Host: host, TicketStore: cfg.TicketStore})
	schedState, err := schedules.Open(cfg.StateDir)
	if err != nil {
		return nil, fmt.Errorf("open schedule state: %w", err)
	}
	s.schedState = schedState
	sweepAt := time.Now()
	if cfg.SchedulesClock != nil {
		sweepAt = cfg.SchedulesClock()
	}
	schedStore := schedrec.NewStore(cfg.TicketStore)
	if cfg.SchedulesClock != nil {
		schedStore.WithClock(cfg.SchedulesClock)
	}
	s.schedRunner = &schedules.Scheduler{
		Store: schedStore, State: schedState, Submit: s.oneOffs, Notify: func(text string) { s.chat.NotifyOutcomes(text) }, TicketStore: cfg.TicketStore, Log: log,
		Now: cfg.SchedulesClock, Load: cfg.SchedulesLoad, Interval: cfg.SchedulesInterval, Ready: s.migrator.StartupDone(),
		ProjectDir: s.projects.Dir,
	}
	if err := s.schedRunner.Sweep(sweepAt); err != nil {
		return nil, fmt.Errorf("sweep shell runs: %w", err)
	}
	s.schedules = &schedules.Schedules{
		Store: s.schedRunner.Store, State: schedState, TicketStore: cfg.TicketStore, Now: cfg.SchedulesClock, Events: events, Check: s.schedRunner.Check, RunNow: s.schedRunner.RunNow,
		Projects: func() ([]string, error) {
			ps, err := idx.ListProjects()
			names := make([]string, 0, len(ps))
			for _, p := range ps {
				names = append(names, p.Name)
			}
			return names, err
		},
		DefaultHarness: func(project string) string { return string(s.harness.DefaultHarness(project)) },
	}
	s.harness.GiveLog(cfg.Runner)
	if s.cfg.Player == nil {
		s.cfg.Player = sound.NewSystemPlayer(log)
	}
	s.cfg.Player = quietPlayer{next: s.cfg.Player, quiet: silent}
	s.channels.Player = s.cfg.Player
	s.push = newPush(s, quiet)
	s.writer = newTicketWriter(s)
	// s.explain is set further down, so the func reads it when called.
	s.claudeLogin = newClaudeLogin(cfg, events, s.guards, log, func() bool { return claudeTicketsWaiting(s.explain, s.registry) }, serverNotifier{s}, s.rest)
	// Built here: it subscribes before rest.Start can end a quiet time.
	s.sessionCost = sessioncost.NewChecker(cfg.StateDir, cfg.CostJumpNow, serverNotifier{s}, log)
	s.rest.OnQuietEnd(s.sessionCost.SendHeld)
	s.recovery = newRecovery(s)
	// Built once the fields they copy are set; they and rec reach each other through s.
	buildMerge(s)
	s.settings.Init(settings.Options{
		ConfigPath: cfg.ConfigPath,
		Startup: settings.Startup{
			TicketStore: cfg.TicketStore,
			Config:      startupConfig(cfg),
		},
		WatchDebounce: cfg.ConfigWatchDebounce,
		WatchAfter:    cfg.ConfigWatchAfter,
		Notifier:      cfg.Notifier,
		Log:           log,
		Events:        events,
		Env:           cfg.Env,
		HardStopAt:    s.budget.HardStopAt,
	})
	s.settings.Store(&cfg.Settings)
	s.settings.SetAppliers(lifecycle.ReloadAppliers(reloadHost{s}))
	if err := s.rest.Start(); err != nil {
		s.log.Error("rest engine start failed", "err", err)
	}
	s.cleanup = cleanup.New(cleanup.Deps{TicketStore: cfg.TicketStore, StateDir: cfg.StateDir, Env: cfg.Env, Events: events,
		Sessions:               func() ([]wire.SessionInfo, error) { return s.sessions.ListSessions() },
		IsStarred:              func(k string) bool { return s.workspaces.IsStarred(k) },
		RemoveSession:          func(id string, yes bool) (wire.SessionResult, error) { return s.sessions.RemoveTarget(id, yes) },
		SubmitOneOff:           s.oneOffs.Submit,
		DuplicateOneOffRefusal: queue.DuplicateOneOffRefusal,
		StartRefusal: func(project string) (wire.SessionResult, bool) {
			return s.sessions.ClaudeStartRefusal(s.projects.LaunchHarness(project))
		},
		ArchiveEpic: func(project, epic string, yes bool) (ops.CleanupWriteResult, error) {
			return s.archive.Cleanup(project, epic, yes)
		},
		ArchiveDryRun: func(project, epic string, row []string) (archive.EpicCheck, error) {
			return s.archive.DryRun(project, epic, row)
		},
		ArchiveRow: func(p, epic string) ([]string, error) { return s.archive.Row(p, epic) },
		RetroBlock: func(project, epic string) (string, string, error) { return s.archive.RetroBlock(project, epic) }})
	s.disks = disk.New(disk.Deps{
		Config: disk.Config{
			FreeSpace: cfg.FreeSpace, GoCacheDir: cfg.GoCacheDir, DiskPollInterval: cfg.DiskPollInterval,
			CleanupRunner: cfg.CleanupRunner, CleanupTimeout: cfg.CleanupTimeout,
			TempSweepDir: cfg.TempSweepDir, TempSweepMinAge: cfg.TempSweepMinAge,
			CacheGateCap: cfg.CacheGateCap, CacheGateScan: cfg.CacheGateScan,
			CheckLockNoticeAfter: cfg.CheckLockNoticeAfter,
			StateDir:             cfg.StateDir, TicketStore: cfg.TicketStore, Env: cfg.Env,
		},
		Settings: &s.settings, Projects: s.projects, Events: events, Chat: s.chat, Guards: s.guards, Log: log,
		HealthSink: func(now time.Time) { s.health.ObserveDisk(now) },
	})
	s.schedRunner.Cleaner = s.disks
	s.health = health.New(health.Deps{
		Config: health.Config{
			Build: cfg.Build, StateDir: cfg.StateDir, SessionsDir: cfg.SessionsDir,
			SystemHealth: cfg.SystemHealth, HealthPollInterval: cfg.HealthPollInterval,
			ProcessSource: cfg.ProcessSource, ProcessSecondReadDelay: cfg.ProcessSecondReadDelay,
			ProcessShareWindow: cfg.ProcessShareWindow, ProcessCutoff: cfg.ProcessCutoff, ProcessWaitCap: cfg.ProcessWaitCap,
		},
		Settings: &s.settings, Projects: s.projects, Events: events, Disks: s.disks, OneOffs: s.oneOffs,
		Registry: s.registry, Harness: s.harness, Sessions: sessions.NewSessionMetas(), Log: log,
		Stopper: s.budget.Stopper, Notifier: cfg.Notifier,
	})
	s.limits = limits.New(limits.Deps{
		Config: limits.Config{
			StateDir: cfg.StateDir, SessionsDir: cfg.SessionsDir, TicketStore: cfg.TicketStore,
			UsagePollInterval: cfg.UsagePollInterval, LimitsEventInterval: cfg.LimitsEventInterval,
			TokenPollInterval: cfg.TokenPollInterval,
			ReadInterval:      cfg.LimitsReadInterval, ReadingTimeout: cfg.LimitsReadTimeout,
			ReadNow: cfg.LimitsReadNow, ReadAfter: cfg.LimitsReadAfter,
		},
		Settings: &s.settings, Projects: s.projects, Events: events, Guards: s.guards, Log: log,
		Registry: s.registry, Tokens: s.tokens, TokenHost: tokenHost{s},
		SpendDays: s.budget.DaysCopy, SpendNow: cfg.SpendNow,
		Env: cfg.Env, LookPath: cfg.LookPath,
	})
	envDirs := config.DirsFrom(cfg.Env)
	s.stats = stats.New(stats.Deps{
		TicketStore: cfg.TicketStore, ConversationsDir: cfg.ConversationsDir,
		Tokens: s.tokens, Burns: s.limits, MapEpics: tokenHost{s}, WebPerf: s.webPerf,
		Rest: s.rest.Records(), Pins: s.statsPins, Readings: s.limits, StateDir: cfg.StateDir,
		Home: envDirs.Getenv("HOME"), CodexDir: envDirs.CodexHome(), Dirs: envDirs,
	})
	s.tips = tips.New(tips.Deps{
		Projects: func() []string {
			dirs, _ := tickets.ProjectDirs(cfg.TicketStore)
			names := make([]string, len(dirs))
			for i, d := range dirs {
				names[i] = tickets.ProjectName(d)
			}
			return names
		},
		WorktreeDir: s.projects.WorktreeDir, GOOS: cfg.TipsGOOS, Extra: cfg.TipsExtra,
	})
	s.judges = judges.New(judges.Deps{StateDir: cfg.StateDir, Projects: s.projects, Log: log,
		Loaded: s.idx.Loaded, Submit: s.oneOffs.SubmitJudge,
		Harness: func(project string) string { return string(s.harness.DefaultHarness(project)) },
		Dirs:    config.DirsFrom(cfg.Env), RefuseActive: s.refuseActive, Rescan: s.idx.Rescan,
		CheckCommand: cfg.CheckCommand, FixBatch: s.projects.FixBatchConfig,
		// s.epics is built later.
		EpicBlocker: func(req wire.EpicBlockerRequest) (wire.EpicBlockerResult, error) { return s.epics.EpicBlocker(req) },
		Ratio:       func(harness string) float64 { return judgeratio.Ratio(cfg.TicketStore, s.idx.Loaded(), harness) },
		// s.ops is built later.
		Cancel: func(req wire.QueueRequest) (wire.QueueResult, error) { return s.ops.Cancel(req) }})
	s.projects.SetSavedCodexHome(s.judges.Records.SavedCodexHome)
	chatCfg := chat.Config{
		TranscriptMissTTL: cfg.TranscriptMissTTL, ChatPollInterval: cfg.ChatPollInterval,
		StallThreshold: cfg.StallThreshold, CommandListAge: cfg.CommandListAge,
		Env: cfg.Env, StateDir: cfg.StateDir,
	}
	s.sessionChat = chat.New(chat.Deps{Config: chatCfg, Source: chatSource{s}, Log: log})
	s.liveReads = livereads.New(livereads.Deps{Config: chatCfg, Source: chatSource{s}, Chat: s.sessionChat})
	// The Manager copies projects, harness, sessionChat and liveReads, so it comes after them.
	s.draftHistory = drafthistory.New(cfg.StateDir)
	s.designs = designs.New(designsDeps(s))
	s.designs.Drafts.Startup()
	s.prompt = sessprompt.New(sessprompt.Deps{
		Cfg: sessprompt.Config{
			AutoAdvanceDelay: cfg.AutoAdvanceDelay, TurnSettleTimeout: cfg.TurnSettleTimeout,
			TicketStore: cfg.TicketStore, FirstPromptStartTimeout: cfg.FirstPromptStartTimeout,
			PromptGrace: cfg.PromptGrace, LaunchTimings: cfg.LaunchTimings,
			ActionStepStartTimeout: cfg.ActionStepStartTimeout, ActionSlashSettle: cfg.ActionSlashSettle,
			KeysSettleStep: cfg.KeysSettleStep, KeysSettleCap: cfg.KeysSettleCap,
			CodexQuestionWait: cfg.CodexQuestionWait, Env: cfg.Env,
		},
		Log: log, Events: events, SessionChat: s.sessionChat, Settings: &s.settings,
		Projects: s.projects, BadRounds: s.recovery, Held: s.workspaces.IsHeld, Queue: s.queue,
		History: s.draftHistory,
	})
	s.sessions = newManager(s)
	s.smallTasks = newSmallTaskPass(s)
	s.webAttach = webattach.New(s.sessions, cfg.WebAttachIdle)
	s.chatDrafts = newChatDrafts(s)
	s.scratchpad = scratchpad.NewScratchpad(log, cfg.StateDir, events)
	s.diffComments = diffcomments.Open(cfg.StateDir)
	s.archive = newArchive(s)
	s.sessions.Maps.OnDesignStart = members{s}.clearHold
	s.sessions.OnSessionGone = func(id string) {
		members{s}.dropSessionMember(id)
		sessprompt.ForgetSession(s.prompt, id)
		s.webAttach.Forget(id)
	}
	s.sessions.OnSessionRemoved = members{s}.clearSessionStar
	s.designs.GiveSessions(s.sessions)
	s.diff = diff.New(diff.Deps{
		TicketStore: cfg.TicketStore, Epics: s.projects.EpicsWithArchived,
		Run: func(address string) (string, bool) {
			t, ok := s.registry.Tracked(address)
			return t.Base, ok
		},
		WorktreeDir: s.projects.WorktreeDir,
		Session: func(id string) (diff.SessionRef, bool) {
			_, meta, res, err := s.sessions.ReadableSession(id)
			if err != nil || res.Refused {
				return diff.SessionRef{}, false
			}
			ref := diff.SessionRef{Dir: meta.Dir, Name: meta.Name, NoDiff: meta.HasNoShowDiff(), LinkedWorktree: meta.LinkedWorktree}
			if strings.HasPrefix(id, queue.AgentIDPrefix) {
				ref.RunTicket = meta.RunTicket
			}
			return ref, true
		},
		DesignWorktree: designs.Worktrees{Projects: s.projects}.Path,
		Comments:       s.diffComments,
		Publish:        s.events.PublishEvent,
	})
	s.prompt.GiveSessions(s.sessions)
	s.rec.GiveSessions(s.sessions)
	s.resumer = newResumer(s)
	s.fixAgent = fixagent.New(fixAgentHost{sessionHost{s}})
	s.startDesign = startdesign.New(startDesignHost{projectChatHost{sessionHost{s}}})
	s.initiativeStarter = startinitiative.New(initiativeHost{sessionHost{s}})
	s.prompt.GiveResumer(s.resumer)
	sendAdvancesOnRecovery(s.claudeLogin, s.prompt)
	s.PR = PRFlow{s}
	s.epics = epics.New(epicsDeps(s))
	s.detail = ticketdetail.New(ticketDetailDeps(s))
	s.ops = newTicketOps(s)
	s.schedRunner.Cancel = s.ops.Cancel
	s.prompt.AnswerTicket, s.prompt.AnswerPermission = s.ops.Answer, s.ops.AgentAnswer
	mux := http.NewServeMux()
	// The rescan steps run in this order after every store scan.
	s.idx.OnRescan(s.rec.ScanParentDefects)
	scanLateFinishes := s.rec.ScanLateFinishes
	if cfg.WrapLateFinishScan != nil {
		scanLateFinishes = cfg.WrapLateFinishScan(scanLateFinishes)
	}
	s.idx.OnRescan(scanLateFinishes)
	s.idx.OnRescan(s.oneOffs.Sweep)
	if cfg.JudgeFollowUps {
		s.idx.OnRescan(s.judges.FollowUps.Scan)
	}
	if cfg.ForkHookDir != "" {
		s.idx.OnRescan(func() { s.recovery.ScanReporterHook(cfg.ForkHookDir) })
	}
	s.idx.OnRescan(s.scanJudgeQuestions)
	s.idx.OnRescan(s.designs.ScanCleanups)
	s.idx.OnRescan(s.designs.DraftProgressStep())
	s.idx.OnRescan(members{s}.pruneEpicMembers)
	if cfg.AddMockReviews {
		s.idx.OnRescan(func() { mockreview.AddMissing(s.log, s.idx.Loaded()) })
	}
	// Until the start-up migrations end no code may read or change tickets.
	s.idx.SetReady(func() bool { return !s.migrator.Migrating() })
	s.routes = assembleRoutes(s)
	registerRoutes(mux, s.routes)
	s.http = &http.Server{Handler: mux}
	s.web = s.newWeb()
	s.web.Bind()
	if err := (devHost{s}).newDevVite(); err != nil {
		return nil, fmt.Errorf("start dev vite supervisor: %w", err)
	}
	s.devBuild = (devHost{s}).newDevBuild()
	// The scheduler and the launcher call each other, so the launcher is set after both exist.
	s.progress = sched.NewProgressTimer(sched.ProgressTimerDeps{
		Registry: s.registry, Projects: s.projects, Writer: s.writer, Chat: s.chat, Interval: cfg.Chat.ProgressInterval,
	})
	s.prWatch = prflow.NewWatcher(prWatchHost{s})
	s.scheduler = sched.NewScheduler(sched.SchedulerDeps{
		Log: s.log, Projects: s.projects, Recovery: s.recovery, Registry: s.registry,
		Index: s.idx, Writer: s.writer, Settings: &s.settings, Migrator: s.migrator, Queue: s.queue,
		Budget: s.budget, Disks: s.disks, Rec: s.rec, Merger: s.merger, Guards: s.guards,
		Harness:      s.harness,
		PollInterval: s.cfg.PollInterval, TicketStore: s.cfg.TicketStore,
	})
	// The explanation reads the scheduler's caps and the claim pass asks it for holds.
	s.explain = newExplainer(s)
	s.scheduler.Explain = s.explain
	s.launcher = mockreviewwire.NewLauncher(sched.LauncherDeps{
		Log: s.log, Host: s.scheduler, Projects: s.projects, Recovery: s.recovery, Sessions: s.sessions,
		Settings: &s.settings, Registry: s.registry, Guards: s.guards, Events: s.events, Index: s.idx,
		Budget: s.budget, Writer: s.writer, Harness: s.harness, Landing: s.landing, Merger: s.merger,
		OneOffs: s.oneOffs, Chat: s.chat, Progress: s.progress, Blocks: s.sessions.Blocks,
		Judges: s.judges, Socket: SocketPath(cfg.StateDir), ClaudeVersion: cfg.ClaudeVersion,
		Pace: s.explain.Pace,
	}, s.explain, cfg.CheckMocks, cfg.StateDir)
	s.scheduler.Launcher = s.launcher
	s.reclaimer = sched.NewReclaimer(s.log, reclaimHost{s}, s.registry, savedRuns)
	return s, nil
}

// RoutePatterns lists every registered "METHOD /path" pattern. cmd's parity
// test diffs it against the CLI command tree, so every route needs a `--json` verb.
func RoutePatterns() []string {
	var out []string
	for _, r := range assembleRoutes(nil) {
		if r.Handler != nil {
			out = append(out, r.Pattern)
		}
	}
	return out
}

// startupConfig is the values the server started with, for every registry key
// flagged Restart. Anything the server was not handed stays at its default.
func startupConfig(cfg Config) config.Config {
	c := config.Default()
	c.TicketStore.Path = cfg.TicketStore
	c.Server.Web.Listen = cfg.WebAddr
	if cfg.AgentRunner != "" {
		c.AgentRunner = cfg.AgentRunner
	}
	if cfg.RunnerWait > 0 {
		c.RunnerWait = cfg.RunnerWait
	}
	return c
}

// DefaultMergeStopTimeout is how long a stop waits for a merge in flight.
const DefaultMergeStopTimeout = 30 * time.Second

// Serve blocks until ctx is cancelled, then shuts down and releases the lock.
func (s *Server) Serve(ctx context.Context) error {
	s.log.Info("server started", "pid", os.Getpid(), "build", s.cfg.Build, "socket", SocketPath(s.cfg.StateDir))
	s.budget.SeedNotes(time.Now())
	s.chat.Notice(notify.ServerNotice{Kind: NoticeServerStarted, Emoji: "🚀", Title: "server started", Detail: "Build " + s.cfg.Build})
	s.budget.StartExtraUsageCheck(time.Now())
	freshCtx, stopFresh := context.WithCancel(ctx)
	// Armed before the socket serves, so no save after startup goes unseen.
	s.settings.StartConfigWatch(freshCtx)
	// Before the socket serves, so a session created at startup is never
	// taken for one whose holder died while the server was down.
	s.resumer.RestoreSessions()
	// A login that recovered while the server was down changes no state now.
	sessprompt.SendWaitingAdvances(s.prompt)
	// Before the socket serves too, so no new build can race the stop.
	devbuild.StopLeftover(devbuild.RecordPath(s.cfg.StateDir), s.cfg.DevBuildKillGrace, s.log)
	s.claudeLogin.SignIns().StopLeftover()
	errc := make(chan error, 2)
	lns := []net.Listener{s.ln}
	go func() { errc <- s.http.Serve(s.ln) }()
	// Shutdown waits for the requests in flight, so first end the target checks
	// they may be waiting on and release the held questions.
	shutdown := func() error {
		s.prPushes.stop()
		s.devBuild.StopChecks()
		s.sessions.StopHolding()
		return s.http.Shutdown(context.Background())
	}
	if ln := s.web.Listener(); ln != nil {
		stopAPI := shutdown
		shutdown = func() error { return errors.Join(stopAPI(), s.web.Shutdown(context.Background())) }
		lns = append(lns, ln)
		go func() { errc <- s.web.Serve() }()
	}
	go s.migrator.MigrateAll(ctx)
	stopCommits := s.settings.StartStoreCommits()
	watchArmed := make(chan struct{})
	startupDone := make(chan struct{})
	go func() { defer close(startupDone); s.startup.Run(freshCtx, watchArmed) }()
	freshDone := make(chan struct{})
	go func() {
		defer close(freshDone)
		s.idx.KeepFresh(freshCtx, index.WatchConfig{
			PollInterval:  s.cfg.PollInterval,
			DisableWatch:  s.cfg.DisableWatch,
			Armed:         watchArmed,
			Hold:          s.migrator.StartupDone(),
			OnStoreChange: s.settings.TouchStoreCommits,
			OnPoll:        s.settings.CheckStoreCommits,
		})
	}()
	// A claim must not see a low disk before the watcher has recorded its projects.
	s.disks.Check()
	loginDone := make(chan struct{})
	go func() { defer close(loginDone); s.claudeLogin.Run(freshCtx) }()
	claimDone := make(chan struct{})
	go func() { defer close(claimDone); s.scheduler.KeepClaiming(freshCtx) }()
	pruneDone := make(chan struct{})
	go func() {
		defer close(pruneDone)
		s.sessions.Logs.KeepPruned(freshCtx, func(now time.Time) { pruneLogs(s, now) })
	}()
	budgetDone := make(chan struct{})
	go func() { defer close(budgetDone); s.budget.KeepPolled(freshCtx) }()
	tokensDone := make(chan struct{})
	go func() { defer close(tokensDone); s.limits.KeepTokensPolled(freshCtx) }()
	smallTasksDone := startSmallTaskPass(freshCtx, s)
	costDone := make(chan struct{})
	go func() {
		defer close(costDone)
		s.sessionCost.Run(freshCtx, s.migrator.StartupDone(), s.limits.FirstTokenPoll())
	}()
	gatesDone := make(chan struct{})
	go func() { defer close(gatesDone); s.scheduler.KeepGatesWatched(freshCtx) }()
	cpuDone := make(chan struct{})
	go func() { defer close(cpuDone); s.health.KeepCPUWatched(freshCtx) }()
	stormDone := make(chan struct{})
	go func() { defer close(stormDone); s.health.KeepStormWatched(freshCtx) }()
	disksDone := make(chan struct{})
	go func() { defer close(disksDone); s.disks.Run(freshCtx) }()
	migFailDone := make(chan struct{})
	go func() { defer close(migFailDone); s.migrator.KeepFailuresWatched(freshCtx) }()
	healthDone := make(chan struct{})
	go func() { defer close(healthDone); s.health.KeepWatched(freshCtx) }()
	usageDone := make(chan struct{})
	go func() { defer close(usageDone); s.limits.Run(freshCtx) }()
	readDone := make(chan struct{})
	go func() { defer close(readDone); s.limits.KeepRefreshed(freshCtx) }()
	sweepDone := make(chan struct{})
	go func() { defer close(sweepDone); s.sessions.Conv.SweepDesignCounts() }()
	modelsDone := make(chan struct{})
	go func() { defer close(modelsDone); s.sessions.Models.Run(freshCtx) }()
	progressDone := make(chan struct{})
	go func() { defer close(progressDone); s.progress.Run(freshCtx) }()
	prWatchDone := make(chan struct{})
	go func() { defer close(prWatchDone); s.prWatch.Run(freshCtx) }()
	schedulesDone := make(chan struct{})
	go func() { defer close(schedulesDone); s.schedRunner.Run(freshCtx) }()
	go watchSnapshotBuild(freshCtx, s.cfg.SnapshotBuild, s.events)
	s.health.FileStartIncident(time.Now())
	var err error
	// Both paths below start the shutdown: mark it so status and server.log
	// tell it from a start-up that is still indexing.
	recordShutdown := func(step string) {
		s.log.Info("shutdown step", "step", step)
		notifyShutdownRecorder(step)
	}
	beginShutdown := func() {
		s.log.Info("server stopping")
		if werr := lifecycle.WriteStopping(s.cfg.StateDir); werr != nil {
			s.log.Warn("writing the stopping marker failed", "err", werr)
		}
	}
	select {
	case <-ctx.Done():
		beginShutdown()
		s.disks.Stop()   // a manual clean in flight would otherwise hold Shutdown
		s.events.Close() // open streams would otherwise hold Shutdown
		err = shutdown()
		for range lns {
			<-errc
		}
	case err = <-errc:
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		beginShutdown()
		_ = shutdown()
	}
	if err := s.vite.Close(); err != nil {
		s.log.Warn("closing the Vite supervisor failed", "err", err)
	}
	recordShutdown("dev-build-close")
	s.devBuild.Close()
	// Stop claiming, let a merge in flight finish, then flush the store commit
	// loop, and only then release the lock. Agents in their panes are not touched.
	recordShutdown("stop-fresh")
	stopFresh()
	s.disks.Stop()
	recordShutdown("limits-events-stop")
	s.limits.Stop()
	recordShutdown("budget-events-stop")
	s.budget.StopEvents()
	recordShutdown("session-watches-close")
	s.sessions.Watches.Close()
	for _, w := range []struct {
		name string
		done chan struct{}
	}{
		{"wait-startup", startupDone},
		{"wait-fresh", freshDone},
		{"wait-claude-login", loginDone},
		{"wait-claim", claimDone},
		{"wait-prune", pruneDone},
		{"wait-budget", budgetDone},
		{"wait-tokens", tokensDone},
		{"wait-small-tasks", smallTasksDone},
		{"wait-cost-jumps", costDone},
		{"wait-gates", gatesDone},
		{"wait-cpu", cpuDone},
		{"wait-storm", stormDone},
		{"wait-disks", disksDone},
		{"wait-migration-failures", migFailDone},
		{"wait-health", healthDone},
		{"wait-usage", usageDone},
		{"wait-limit-reads", readDone},
		{"wait-sweep", sweepDone},
		{"wait-models", modelsDone},
		{"wait-progress", progressDone},
		{"wait-pr-watch", prWatchDone},
		{"wait-schedules", schedulesDone},
	} {
		recordShutdown(w.name)
		<-w.done
	}
	// The watches' close cancelled every launch in flight; each rolls back, so
	// this ends without waiting out an install. The claim loop is done, so no
	// launch starts after it.
	recordShutdown("wait-launches")
	s.launcher.WaitLaunches()
	// A watcher reload still in flight can start a countdown, so stop it after.
	recordShutdown("config-watch-wait")
	s.settings.WaitConfigWatch()
	recordShutdown("stop-hard-grace")
	s.budget.StopHardGrace()
	timeout := s.cfg.MergeStopTimeout
	if timeout <= 0 {
		timeout = DefaultMergeStopTimeout
	}
	recordShutdown("merges-close-and-wait")
	if !s.guards.Merges.CloseAndWait(timeout) {
		s.log.Warn("stopping with a merge still in flight", "timeout", timeout)
	}
	recordShutdown("stop-commits")
	stopCommits()
	recordShutdown("chat-close")
	s.chat.Close()
	s.push.Close()
	s.webPerf.Close()
	s.rest.Close()
	_ = os.Remove(SocketPath(s.cfg.StateDir))
	s.log.Info("server stopped")
	_ = s.logf.Close()
	recordShutdown("lock-release")
	lifecycle.RemoveStopping(s.cfg.StateDir)
	s.lock.Release()
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}
	return nil
}

// Settings is the settings subsystem, for tests that reach its seams from
// outside the package.
func (s *Server) Settings() *settings.Holder { return &s.settings }

// Rest is the live Rest engine. Only the test harness uses it (no web-layer or
// other production caller), to read the view and tick the engine.
func (s *Server) Rest() *rest.Runner { return s.rest }
