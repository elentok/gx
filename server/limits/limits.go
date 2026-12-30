// Package limits owns the usage limits: the Claude limit store, the limit
// history, the per-harness usage samples and their gate and override, the usage
// summary and the burn stats.
package limits

import (
	"log/slog"
	"time"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/limits/spendlimit"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/settings"
	"github.com/elentok/gx/server/wire"
	spendwire "github.com/elentok/gx/server/wire/spendlimit"
	"github.com/elentok/gx/tokenledger"
)

// DayLayout is the local-day key format of the budget ledger, the stats days
// and the limit burn.
const DayLayout = "2006-01-02"

// Config is the part of the server config the limits read.
type Config struct {
	StateDir    string
	SessionsDir string
	TicketStore string
	// UsagePollInterval is how often agent records are scanned; zero means one minute.
	UsagePollInterval time.Duration
	// LimitsEventInterval spaces limits-changed events; see broker.LimitsInterval.
	LimitsEventInterval time.Duration
	// TokenPollInterval is how often live sessions' tokens are metered; zero means DefaultPoll.
	TokenPollInterval time.Duration
	// ReadingTimeout stops one limits reading; zero means readingTimeout.
	ReadingTimeout time.Duration
	// ReadInterval is the slow rate of the reading timer; zero means
	// defaultReadInterval and a negative value turns the timer off.
	ReadInterval time.Duration
	// ReadNow dates the reading attempts; nil means time.Now.
	ReadNow func() time.Time
	// ReadAfter is the timer's wake-up; nil means time.After.
	ReadAfter func(time.Duration) <-chan time.Time
	// ClaudeSpendAt is when Claude spend was last recorded (false: none). Nil
	// means the newest Claude record in the spend store.
	ClaudeSpendAt func() (time.Time, bool)
}

// Deps is what the limits need from the root. SpendDays returns a copy of the
// budget ledger's per-day totals; the ledger stays in the root until budget moves.
// Tokens is the token ledger, shared with the stats, which only read it.
type Deps struct {
	Config    Config
	Settings  *settings.Holder
	Projects  *projects.Registry
	Events    *broker.Broker
	Guards    *runs.Guards
	Registry  *runs.Registry
	Tokens    *tokenledger.Ledger
	TokenHost TokenHost
	Log       *slog.Logger
	SpendDays func() map[string]float64
	// SpendNow dates the spend windows; nil means time.Now.
	SpendNow func() time.Time
	// Env is the environment the reading programs run in.
	Env []string
	// LookPath finds a reading program; nil looks over Env's PATH.
	LookPath func(file string) (string, error)
}

// Limits is the limit store, the history, the usage samples and their loop.
type Limits struct {
	cfg       Config
	settings  *settings.Holder
	projects  *projects.Registry
	events    *broker.Broker
	guards    *runs.Guards
	log       *slog.Logger
	spendDays func() map[string]float64
	spendNow  func() time.Time
	env       []string
	lookPath  func(file string) (string, error)

	registry  *runs.Registry
	tokens    *tokenledger.Ledger
	tokenHost TokenHost
	tokenPoll tokenPoller

	store     *limitsStore
	spend     *spendlimit.Store
	history   *limitHistory
	spendHist *spendlimit.History
	spendStats
	usage      *usageSamples // Claude's
	usageCodex *usageSamples
	throttle   *broker.Throttle
	refresher  *refresher
}

// New opens the persisted state in the state dir.
func New(d Deps) *Limits {
	if d.SpendNow == nil {
		d.SpendNow = time.Now
	}
	if d.LookPath == nil {
		d.LookPath = func(file string) (string, error) { return brief.LookPath(d.Env, file) }
	}
	if d.Config.ReadNow == nil {
		d.Config.ReadNow = time.Now
	}
	if d.Config.ReadAfter == nil {
		d.Config.ReadAfter = time.After
	}
	if d.Config.ClaudeSpendAt == nil {
		d.Config.ClaudeSpendAt = storeClaudeSpendAt(d.Config.StateDir)
	}
	l := &Limits{
		env: d.Env, lookPath: d.LookPath, refresher: openRefresher(d.Config.StateDir),
		cfg: d.Config, settings: d.Settings, projects: d.Projects, events: d.Events, guards: d.Guards, log: d.Log,
		spendDays: d.SpendDays, spendNow: d.SpendNow,
		registry: d.Registry, tokens: d.Tokens, tokenHost: d.TokenHost,
		store:      openLimitsStore(d.Config.StateDir),
		spend:      spendlimit.OpenStore(d.Config.StateDir),
		history:    openLimitHistory(d.Config.StateDir),
		spendHist:  spendlimit.OpenHistory(d.Config.StateDir),
		usage:      openUsageSamples(d.Config.StateDir),
		usageCodex: openUsageFiles(d.Config.StateDir, usageSampleFileCodex, usageLiftFileCodex),
		throttle: broker.NewThrottle(broker.LimitsInterval(d.Config.LimitsEventInterval),
			func() { d.Events.Publish(wire.EventLimitsChanged, "") }),
	}
	l.tokenPoll.polled = make(chan struct{})
	l.spendStats = spendStats{l.spend, l.spendHist, func() float64 { return l.settings.Load().SpendWarnBelow }, l.history}
	if d.Registry != nil {
		runs.SetSpendLimitSource(d.Registry, func() *spendwire.SpendLimit { return l.spend.Block(l.cfg.ReadNow(), 0) })
	}
	return l
}

// Stop ends a running reading and the limits-changed throttle.
func (l *Limits) Stop() {
	l.refresher.stop()
	l.throttle.Stop()
}

// IsCodexRun reports a run on a harness other than Claude (today only Codex).
// Its session and transcript are found another way. An unset agent counts as
// Claude.
func IsCodexRun(r runs.Run) bool {
	return r.Agent != "" && r.Agent != string(agent.AgentClaude)
}
