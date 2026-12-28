package sessions

import (
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/commandlist"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/osnotify"
	"github.com/elentok/gx/ralphloop/notify"
	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/diffdir"
	harnesschoice "github.com/elentok/gx/server/harness"
	"github.com/elentok/gx/server/index"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/sessions/agentlogs"
	"github.com/elentok/gx/server/sessions/alerting"
	"github.com/elentok/gx/server/sessions/askhold"
	"github.com/elentok/gx/server/sessions/blockreport"
	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/sessions/chat/livereads"
	"github.com/elentok/gx/server/sessions/claudegate"
	"github.com/elentok/gx/server/sessions/convrecord"
	"github.com/elentok/gx/server/sessions/mapepics"
	"github.com/elentok/gx/server/sessions/switchstate"
	"github.com/elentok/gx/server/settings"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/sound"
)

// SessionsConfig is the slice of the server Config the Manager reads.
type SessionsConfig struct {
	StateDir         string // holds spend.db, where step reports are kept; empty keeps none
	SessionsDir      string
	ConversationsDir string
	TicketStore      string
	Env              []string
	Holder           []string
	// ProcCount counts processes for the holder's cap; nil means
	// proccap.DefaultCount.
	ProcCount               func() (int, error)
	Notifier                osnotify.Notifier
	Player                  sound.Player
	SessionBannerDelay      time.Duration
	SessionExitCleanupDelay time.Duration
}

// Reattacher adopts the agent a previous server launched.
type Reattacher interface {
	Reattach(label string) (agentrunner.Session, nativerunner.Verdict, error)
}

// Host is what the Manager and the Resumer need from the rest of the root.
type Host interface {
	WebURL() string
}

type askHolds = askhold.Holds

// Manager creates, stops, removes and watches sessions, and reads and writes
// their meta. It owns the watch goroutines (watches).
type Manager struct {
	cfg      SessionsConfig
	log      *slog.Logger
	events   *broker.Broker
	projects *projects.Registry
	settings *settings.Holder
	harness  *harnesschoice.Harness
	idx      *index.Index
	// askHolds are the AskUserQuestion calls held by Claude's hook.
	askHolds
	// chat reads the sessions' transcripts for the watch loop.
	chat     *chat.Chat
	reads    *livereads.Reads
	Pages    *PageWatches // focus reports and watches of the open web pages
	Launcher *Launcher
	Stopper  *Stopper
	afk      *queue.AFK
	// queue is the Queue whose live agents the reads show.
	queue agentRows
	// Banners holds each session's pending banner and sends its alerts.
	Banners *alerting.Banners
	host    Host
	Watches *sessionWatches
	Logs    *agentlogs.AgentLogs // prunes the agent logs
	Maps    *mapepics.MapEpics   // answers for the map epic of an address
	// OnSessionGone is told the id of a session that exited or was removed;
	// OnSessionRemoved, after it, only of a removed one. Nil is a no-op.
	OnSessionGone, OnSessionRemoved func(id string)
	Conv                            *convrecord.Recorder  // keeps the sessions' conversations on the record
	Blocks                          *blockreport.Reporter // reports a block that no card answers
	// prompter is the prompt, turn and auto-advance side the watch loop calls.
	prompter Prompter
	// designs is the design cleanup the remove path calls back.
	designs designCleaner
	// workspaces places a web-created chat in the workspace the page named.
	workspaces WorkspaceMembers
	// rollouts answers whether Codex still has a rollout for a session.
	rollouts codexRollouts
	// login is told the error a turn ended with; nil is a no-op.
	login ClaudeLogin
	// Gate refuses new Claude sessions while the login blocks.
	claudegate.Gate
	switches switchstate.States // hand switches that have not reached idle yet
	diffDirs *diffdir.Checker   // marks the chats whose directory can show a diff
	// Models caches the harnesses' model lists; Serve runs it to keep them fresh.
	Models *commandlist.ModelCache
}

// ManagerDeps is what the root hands NewManager. Each field is the Manager
// field of the same name; the watches are made by NewManager.
type ManagerDeps struct {
	Cfg      SessionsConfig
	Log      *slog.Logger
	Events   *broker.Broker
	Projects *projects.Registry
	Settings *settings.Holder
	Harness  *harnesschoice.Harness
	Idx      *index.Index
	Chat     *chat.Chat
	Reads    *livereads.Reads
	Focus    *FocusReports
	AFK      *queue.AFK
	Alerts   *notify.ServerChat
	Queue    agentRows
	// DiffDirs may be nil, which builds one over the ticket store.
	DiffDirs *diffdir.Checker
	Host     Host
	Prompter Prompter
	Designs  designCleaner
	Rollouts codexRollouts
	// ClaudeLogin may be nil.
	ClaudeLogin ClaudeLogin
	// Models may be nil, which builds the real cache; tests pass one with fake probes.
	Models *commandlist.ModelCache
	// Env is the environment the real cache's probes run with.
	Env []string
	// Workspaces may be nil, which skips placing web creates.
	Workspaces WorkspaceMembers
	// Blocked is the root's part of the block reporter; NewManager adds the rest.
	Blocked blockreport.Deps
}

// WorkspaceMembers is the slice of the workspace store a web create uses.
type WorkspaceMembers interface {
	SetMember(key, workspace string) error
}

// NewManager builds the Manager from d.
func NewManager(d ManagerDeps) *Manager {
	maps := &mapepics.MapEpics{Projects: d.Projects}
	if d.Models == nil {
		// The probes run in the server's own working directory. A failed lookup
		// leaves Dir empty, which runs them in the process's directory.
		dir, err := os.Getwd()
		if err != nil && d.Log != nil {
			d.Log.Warn("model probes: working directory unknown", "err", err)
		}
		d.Models = commandlist.NewModelCache(commandlist.ModelCacheDeps{Dir: dir, Env: d.Env, Log: d.Log})
	}
	if d.DiffDirs == nil {
		d.DiffDirs = diffdir.New(d.Cfg.TicketStore, nil)
	}
	mg := &Manager{
		Models: d.Models, diffDirs: d.DiffDirs,
		cfg: d.Cfg, log: d.Log, events: d.Events, projects: d.Projects,
		settings: d.Settings, harness: d.Harness, idx: d.Idx, chat: d.Chat, reads: d.Reads,
		afk: d.AFK, queue: d.Queue, host: d.Host,
		Watches: NewSessionWatches(), prompter: d.Prompter,
		Logs:    agentlogs.New(d.Cfg.TicketStore, d.Log, d.Settings, d.Harness),
		Maps:    maps,
		Conv:    &convrecord.Recorder{Dir: d.Cfg.ConversationsDir, Log: d.Log, Host: convHost{d.Projects, maps}},
		designs: d.Designs, rollouts: d.Rollouts, workspaces: d.Workspaces,
		login: d.ClaudeLogin, Gate: claudegate.Gate{Login: d.ClaudeLogin},
	}
	mg.Pages = &PageWatches{mg: mg, focus: d.Focus}
	mg.Launcher, mg.Stopper = &Launcher{mg}, &Stopper{mg}
	mg.askHolds.Changed = func(id string) {
		mg.events.Publish(wire.EventSessionChanged, id)
		// Off the hook's request: it marks the session Blocked only once this
		// returns.
		if len(mg.askHolds.HeldAsks(id)) > 0 {
			mg.Watches.Start(func() { mg.Banners.NoteQuestionCards(id) })
		}
	}
	mg.Banners = alerting.New(alerting.Deps{
		Delay: d.Cfg.SessionBannerDelay, Log: d.Log, Projects: d.Projects, Chat: d.Chat,
		AFK: d.AFK, Focus: d.Focus, Alerts: d.Alerts, WebURL: func() string { return mg.host.WebURL() },
		Start: mg.Watches.Start, Stop: mg.Watches.Stop,
		Login: func() alerting.LoginState { return loginState(mg) },
		Session: func(id string) (alerting.Session, bool) {
			dir, m, res, err := mg.SessionDir(id)
			if res.Refused || err != nil {
				return alerting.Session{}, false
			}
			return alerting.Session{Dir: dir, Info: m.Info(), Chat: m.ChatMeta(), BlockedAt: m.BlockedAt, ActionableReason: m.Actionable.Reason}, true
		},
	})
	b := d.Blocked
	b.Env, b.Log, b.Chat, b.Released = d.Cfg.Env, d.Log, d.Chat, mg.askHolds.ReleasedOnScreen
	b.Start, b.Stop, b.LaunchEnv = mg.Watches.Start, mg.Watches.Stop, func(project string) []string { return mg.projects.LaunchEnv(project) }
	b.Session = func(id string) (string, chat.Meta, bool) {
		dir, m, res, err := mg.ReadableSession(id)
		return dir, m.ChatMeta(), !res.Refused && err == nil
	}
	mg.Blocks = blockreport.New(b)
	if d.Focus != nil {
		d.Focus.OnGone = mg.Pages.endClient
	}
	return mg
}

// convHost is the convrecord.Host over the project registry and the map epics.
type convHost struct {
	*projects.Registry
	maps *mapepics.MapEpics
}

func (h convHost) OnMapEpic(address string) bool { return h.maps.OnMapEpic(address) }

// Resumer brings sessions back: resume, restore, opt-in auto-resume on start, handoff, link,
// and step.
type Resumer struct {
	mg    *Manager
	guard RelaunchGuard
	// restoreMu makes the Person's Restores one at a time.
	restoreMu sync.Mutex
}

// RelaunchGuard decides whether meta's session may start a new agent. A refused
// result stops it. The unlock is never nil and the caller defers it over the
// whole relaunch. Call it before MetaMu is taken: the guard may take a lock a
// holder of MetaMu waits for.
type RelaunchGuard func(meta Meta) (res wire.SessionResult, unlock func())

// NewResumer builds the Resumer over mg. guard may be nil for a Resumer that
// serves neither ResumeSession nor SwitchSession.
func NewResumer(mg *Manager, guard RelaunchGuard) *Resumer {
	return &Resumer{mg: mg, guard: guard}
}

// guardRelaunch runs the guard on the session id, read without MetaMu. A
// session that cannot be read is left to the caller's own refusal.
func (rs *Resumer) guardRelaunch(id string) (wire.SessionResult, func()) {
	if rs.guard == nil {
		return wire.SessionResult{}, func() {}
	}
	_, meta, res, err := rs.mg.SessionDir(id)
	if err != nil || res.Refused {
		return wire.SessionResult{}, func() {}
	}
	return rs.guard(meta)
}

// Prompter is what the session watch loop needs from the prompt, turn and
// auto-advance code. The root implements it; the move into server/sessions/prompt
// keeps the hook.
type Prompter interface {
	NewFirstPrompt(dir, id string, run int) FirstPrompt
	MarkTurn(dir, id string) (chat.TurnMark, bool)
	SettleTurn(dir, id string, mark chat.TurnMark, design chat.DesignRef, cancel <-chan struct{})
	DetectDesignActionable(dir, id string, design chat.DesignRef)
	SendAction(dir, label string, action []string)
	TakeNext(m *Meta) *wire.NextPrompt
	SendNext(dir, id string, meta Meta, next *wire.NextPrompt)
	PersonInput(id string) func(m *Meta) bool
	CancelAutoAdvance(id, why string) bool
	CancelAutoQueue(id, why string) bool
	AutoAdvanceDeadline(id string) time.Time
	AutoQueueDeadline(id string) time.Time
}

// FirstPrompt is the first-prompt tracker of one watch.
type FirstPrompt interface {
	Observe(state string, ready harness.ReadySignal) string
	NoteState(state string)
	PersonInput()
	Start(signal, prompt string)
	Stop()
}

// designCleaner is the designs back-call of the exit paths.
type designCleaner interface {
	CleanupDesign(project, epic string)
	DesignEnded(ended Meta)
}

// codexRollouts is the sched back-call of the resume path.
type codexRollouts interface {
	CodexRolloutExists(cwd, id string) bool
}
