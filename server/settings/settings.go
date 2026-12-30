// Package settings holds the server's live, reloadable settings: the atomic
// snapshot, the config reload, the reload status and the config file watcher.
// It imports no other server package except wire. What a reload applies
// outside it (budget, chat, certs, log prune, the runner kick) comes in as
// Appliers the root registers.
package settings

import (
	"cmp"
	"net"
	"strings"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/ralphloop/notify"
	"github.com/elentok/gx/recovery"
)

// DefaultFollowUps is the epic that receives follow-up drafts when
// recovery.follow-ups is unset.
const DefaultFollowUps = "gx:follow-ups"

// FollowUpsTarget is the project and epic that receive follow-ups from
// fromProject's tickets. A setting with no project names an epic of fromProject.
func (s *Settings) FollowUpsTarget(fromProject string) (project, epic string) {
	target := cmp.Or(s.RecoverySettings.FollowUps, DefaultFollowUps)
	if project, epic, ok := strings.Cut(target, ":"); ok {
		return project, epic
	}
	return fromProject, target
}

// Settings are the Config fields a config reload may change. The server reads
// them through an atomic snapshot (Holder.Load), never from Config.
type Settings struct {
	// Evolve is the global evolve mode (config.Evolve*); empty means off.
	Evolve string

	// LogRetention is how long a headless agent's logs are kept after its last
	// activity; zero means nativerunner.DefaultLogRetention.
	LogRetention time.Duration

	// BudgetSoftLimit and BudgetHardLimit are config.Budget's daily limits in
	// dollars, reported in the budget status; zero means off.
	BudgetSoftLimit float64
	BudgetHardLimit float64

	// LongTicketTurns is config.Budget's long-ticket alert threshold in
	// assistant turns; zero means off.
	LongTicketTurns int

	// SpendWarnBelow is config.Budget's Claude spend limit warning threshold;
	// zero means off.
	SpendWarnBelow float64

	// CostOrangeLimit and CostRedLimit are config.Budget's resolved cost colour
	// limits in dollars; the web UI colours a session's cost by them.
	CostOrangeLimit float64
	CostRedLimit    float64

	// Recovery is the catalog with the user's kill switch and disables applied.
	// The zero value is off.
	Recovery recovery.Catalog
	// RecoverySettings is the loaded config recovery block, defaults applied.
	// An empty FollowUps means DefaultFollowUps (see FollowUpsTarget); a zero NotifyHold sends a
	// pause's chat message without waiting for recovery.
	RecoverySettings config.RecoveryConfig

	// StoreCommitDebounce and StorePushRemote configure the store commit loop,
	// A zero debounce means 60s.
	StoreCommitDebounce time.Duration
	StorePushRemote     string
	// DocsPushRemote is the push remote of the docs folder's commit loop.
	DocsPushRemote string

	// MaxAgents caps live agents across all projects (config
	// execution-queue.max-agents); zero means the config default.
	MaxAgents int
	// MaxAgentsPerRoot caps live agents of one root (config
	// execution-queue.max-agents-per-epic). Zero means the default.
	MaxAgentsPerRoot int
	// MaxOneOffAgents caps live agents across one project's one-offs (config
	// execution-queue.max-one-off-agents).
	MaxOneOffAgents int
	// MaxJudges caps live Judge agents across every project (config
	// execution-queue.max-judges).
	MaxJudges int
	// The Judge pace config keys; read them through JudgePace.
	JudgeStartsPerHour    int
	JudgeFiveHourStopMark int
	JudgeWeeklyStopMark   int
	JudgeSpendStopMark    int
	// WaitingSlotGrace and MaxReleasedAgents are config
	// execution-queue.waiting-slot-grace and .max-released-agents; zero grace
	// means the config default.
	WaitingSlotGrace  time.Duration
	MaxReleasedAgents int
	// FixBatch is config fix-batch.*, the limits of one Fix batch.
	FixBatch config.FixBatchConfig
	// StalledNudgeDelay is config execution-queue.stalled-nudge-delay; zero
	// means the config default.
	StalledNudgeDelay time.Duration

	// Chat names the chat destinations the server notifies; empty means none.
	Chat notify.ServerChatConfig

	// SuppressExtraUsageWarning is config subscription.suppress-extra-usage-warning.
	SuppressExtraUsageWarning bool

	// NoChecksGrace is config pr.no-checks-grace.
	NoChecksGrace time.Duration

	// CIFixSkills is config skills.ci-fix; the per-check and per-PR caps are
	// pr.ci-fix-attempts-per-check and -per-pr. Zero caps mean the defaults.
	CIFixSkills []string
	// PRTextNotes is config prompt-notes.pr-text.
	PRTextNotes           string
	CIFixAttemptsPerCheck int
	CIFixAttemptsPerPR    int

	// WatchConfig reloads the config file whenever it is saved.
	WatchConfig bool

	// The interactive-session keys of config agents.*.
	AgentsResumeOnStart       bool
	AgentsBanners             bool
	AgentsSounds              config.AgentsSoundsConfig
	AgentsClaudeArgs          []string
	AgentsWritableDirectories []string
	AgentsEnv                 []string
	AgentsCodexPassEnv        bool
	// AgentsFixAgentRemoteControl is read at each fix-agent start.
	AgentsFixAgentRemoteControl bool
	// CodexAppServerPilot is read when the web opens a new chat.
	CodexAppServerPilot bool

	// NotifyChannels is config notification-channels: each channel's switch and
	// kind list. Read with holder.Load() on every send. Kept out of
	// notify.ServerChatConfig, which reloadHost compares with ==.
	NotifyChannels NotifyChannels

	// CPUWatchdog is config cpu-watchdog: when a CPU spike files a ticket.
	CPUWatchdog config.CPUWatchdogConfig
	// Watchdog is config watchdog: the process-storm limits.
	Watchdog config.WatchdogConfig

	// DiskSpace is config disk-space: the free-space thresholds and cleanup
	// command. Zero thresholds mean off, so hand-built Settings stay off.
	DiskSpace config.DiskSpaceConfig

	// MentalHealth is config mental-health: the bedtime and break rules. Zero
	// means off.
	MentalHealth config.MentalHealthConfig

	// RecentlyFinished is config server.recently-finished: how many completed
	// epics the snapshot lists. Zero lists none; the config layer supplies
	// config.DefaultRecentlyFinished when the key is unset.
	RecentlyFinished int

	// AgentsClaude and AgentsCodex are the global model and effort of config
	// agents.*, before a project's overrides.
	AgentsClaude config.AgentConfig
	AgentsCodex  config.AgentConfig
	// AgentsDefaultHarness is config agents.default-harness; empty means claude.
	AgentsDefaultHarness string

	// WebAllowedHosts is config server.web.allowed-hosts: names, besides IP
	// literals and localhost, that the web listener accepts in Host.
	WebAllowedHosts []string

	// WebFilesRoots is config server.web.files.roots: extra hosted-file roots.
	WebFilesRoots []string

	// WebTOTPOff is config server.web.totp turned off. Inverted so a zero
	// Settings keeps TOTP on.
	WebTOTPOff bool
	// WebStrictTLSOff is config server.web.strict-tls turned off. Inverted so
	// a zero Settings keeps strict mode on.
	WebStrictTLSOff bool
	// WebCookieRotationOff is config server.web.cookie-rotation turned off.
	// Inverted so a zero Settings keeps rotation on.
	WebCookieRotationOff bool
	// WebViEscape is config server.web.vi-escape: the key sequence that leaves
	// insert mode in the web UI's vi editors. Empty means off.
	WebViEscape string
	// WebLeaderKeyMac and WebLeaderKey are config server.web.leader-key-mac
	// and server.web.leader-key. Empty means chords are off.
	WebLeaderKeyMac string
	WebLeaderKey    string
	// WebPushContact is config server.web.push-contact-email. A consumer asks
	// webpush.ValidContact. Never log it.
	WebPushContact string

	// WebDevFrontend is config server.web.dev-frontend (Dev mode on).
	WebDevFrontend bool
	// WebDevDir is config server.web.dev-dir, the Dev checkout override.
	WebDevDir string

	// WebInterfaceIPs lists the local interface IPs the web URL may fall back
	// to; nil reads the machine's interfaces. Tests inject it.
	WebInterfaceIPs func() []net.IP

	// ChatHarness names the harness whose transcripts the session chat reads;
	// empty means claude. Not a config key: servertest points it at the fake
	// harness.
	ChatHarness string

	// RemoteControlHarness names the harness a fix-agent session may start
	// with --remote-control; empty means claude. Not a config key: servertest
	// points it at the fake harness, whose launch args stay unflagged.
	RemoteControlHarness string
}

// FromConfig maps the user config to the server's reloadable settings.
// Startup and reload both use it, so the two never disagree.
func FromConfig(cfg config.Config) Settings {
	return Settings{
		Evolve:                cfg.Evolve,
		LogRetention:          cfg.Server.LogRetention,
		BudgetSoftLimit:       cfg.Budget.SoftLimit,
		BudgetHardLimit:       cfg.Budget.HardLimit,
		LongTicketTurns:       cfg.Budget.LongTicketTurns,
		SpendWarnBelow:        cfg.Budget.ClaudeSpendWarnBelow,
		CostOrangeLimit:       cfg.Budget.CostOrangeLimit,
		CostRedLimit:          cfg.Budget.CostRedLimit,
		Recovery:              recovery.Default().WithConfig(cfg.Recovery.Enabled, cfg.Recovery.Disabled),
		RecoverySettings:      cfg.Recovery,
		StoreCommitDebounce:   time.Duration(cfg.TicketStore.CommitDebounce) * time.Second,
		StorePushRemote:       cfg.TicketStore.PushRemote,
		DocsPushRemote:        cfg.DocsStore.PushRemote,
		MaxAgents:             cfg.ExecutionQueue.MaxAgents,
		MaxAgentsPerRoot:      cfg.ExecutionQueue.MaxConcurrentTicketsPerEpic,
		MaxOneOffAgents:       cfg.ExecutionQueue.MaxOneOffAgents,
		MaxJudges:             cfg.ExecutionQueue.MaxJudges,
		JudgeStartsPerHour:    cfg.ExecutionQueue.JudgeStartsPerHour,
		JudgeFiveHourStopMark: cfg.ExecutionQueue.JudgeFiveHourStopMark,
		JudgeWeeklyStopMark:   cfg.ExecutionQueue.JudgeWeeklyStopMark,
		JudgeSpendStopMark:    cfg.ExecutionQueue.JudgeSpendStopMark,
		WaitingSlotGrace:      cfg.ExecutionQueue.WaitingSlotGrace,
		MaxReleasedAgents:     cfg.ExecutionQueue.MaxReleasedAgents,
		FixBatch:              cfg.FixBatch,
		StalledNudgeDelay:     cfg.ExecutionQueue.StalledNudgeDelay,
		Chat: notify.ServerChatConfig{
			TelegramBotToken: cfg.Notifications.Telegram.BotToken,
			TelegramChatID:   cfg.Notifications.Telegram.ChatID,
			SlackWebhookURL:  cfg.Notifications.Slack.WebhookURL,
		},
		SuppressExtraUsageWarning:   cfg.Subscription.SuppressExtraUsageWarning,
		WatchConfig:                 cfg.Server.WatchConfig,
		AgentsResumeOnStart:         cfg.Agents.ResumeOnStart,
		AgentsBanners:               cfg.Agents.Banners.Enabled,
		AgentsSounds:                cfg.Agents.Sounds,
		AgentsClaudeArgs:            cfg.Agents.ClaudeArgs,
		AgentsWritableDirectories:   cfg.Agents.WritableDirectories,
		AgentsEnv:                   cfg.Agents.Env,
		AgentsCodexPassEnv:          cfg.Agents.CodexPassEnvOn(),
		AgentsFixAgentRemoteControl: cfg.Agents.FixAgentRemoteControl,
		CodexAppServerPilot:         cfg.Agents.CodexAppServerPilot,
		NotifyChannels:              notifyChannelsFrom(cfg.NotificationChannels),
		CPUWatchdog:                 cfg.CPUWatchdog,
		Watchdog:                    cfg.Watchdog,
		DiskSpace:                   cfg.DiskSpace,
		MentalHealth:                cfg.MentalHealth,
		RecentlyFinished:            cfg.Server.RecentlyFinished,
		NoChecksGrace:               cfg.PR.NoChecksGrace,
		CIFixSkills:                 cfg.Skills.CIFix,
		PRTextNotes:                 cfg.PromptNotes.PRText,
		CIFixAttemptsPerCheck:       cfg.PR.CIFixAttemptsPerCheck,
		CIFixAttemptsPerPR:          cfg.PR.CIFixAttemptsPerPR,
		AgentsClaude:                cfg.Agents.Claude,
		AgentsCodex:                 cfg.Agents.Codex,
		AgentsDefaultHarness:        cfg.Agents.DefaultHarness,
		WebAllowedHosts:             cfg.Server.Web.AllowedHosts,
		WebFilesRoots:               cfg.Server.Web.Files.Roots,
		WebTOTPOff:                  !cfg.Server.Web.TOTP,
		WebStrictTLSOff:             !cfg.Server.Web.StrictTLS,
		WebCookieRotationOff:        !cfg.Server.Web.CookieRotation,
		WebViEscape:                 cfg.Server.Web.ViEscape,
		WebLeaderKeyMac:             cfg.Server.Web.LeaderKeyMac,
		WebLeaderKey:                cfg.Server.Web.LeaderKey,
		WebPushContact:              cfg.Server.Web.PushContactEmail,
		WebDevFrontend:              cfg.Server.Web.DevFrontend,
		WebDevDir:                   cfg.Server.Web.DevDir,
	}
}

// HasChatReader says whether sessions of harnessName have a chat reader: Codex,
// and the chat harness, which reads the Claude format.
func (s Settings) HasChatReader(harnessName string) bool {
	return harnessName == string(harness.Codex) || harnessName == cmp.Or(s.ChatHarness, string(harness.Claude))
}

func (s Settings) storeCommitDebounce() time.Duration {
	if s.StoreCommitDebounce <= 0 {
		return time.Duration(config.DefaultCommitDebounceSeconds) * time.Second
	}
	return s.StoreCommitDebounce
}
