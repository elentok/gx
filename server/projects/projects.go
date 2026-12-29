// Package projects holds the project registry, the start-up migrator and the
// checks reads and saves, with their routes. It does not import server.
package projects

import (
	"cmp"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/migrations"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/agent/agenttier"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/notify"
	"github.com/elentok/gx/server/index"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/settings"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
)

// RegistryBack is what the Registry reads from the Server.
type RegistryBack interface {
	// BusyAddresses is the address of every queued ticket, then of every run.
	BusyAddresses() []string
}

// Env is the part of the Server's Config that Registry, Migrator and Checks read.
type Env struct {
	TicketStore          string
	StateDir             string
	SessionsDir          string
	ConversationsDir     string
	ConfigPath           string
	Env                  []string
	Migrations           *migrations.Registry
	Chat                 notify.ServerChatConfig
	GuardPoll            time.Duration
	RefreshSkills        func() error
	InstallDeps          deps.InstallFunc
	RateLimitResetBuffer time.Duration
	RunnerWait           time.Duration
	Sleep                func(time.Duration)
	ClaudeLogin          deps.LoginReporter
}

// The three types hold a getter for the Server's config and call it on every
// read, so a later change to the config shows.

// Registry is project lookup and edit: the store's project dirs, their
// project.json, the env-derived dirs and the typing rules.
type Registry struct {
	cfg         func() Env
	log         *slog.Logger
	idx         *index.Index
	settings    *settings.Holder
	chat        *notify.ServerChat
	back        RegistryBack
	publish     func(event string) // nil: nothing listens
	unavailable unavailableNotes

	worktreeDirsMu sync.Mutex
	worktreeDirs   map[string]worktreeDirEntry
	findRepo       func(dir string) (*git.Repo, error) // nil: git.FindRepo; a test seam

	projectFilesMu sync.Mutex
	projectFiles   map[string]projectFileEntry

	savedCodexHome func(tickets.Address) (string, error)
}

// SetSavedCodexHome sets where a ticket whose agent runs in a Codex home of its
// own saved it; "" means it has none. It is a setter because the owner of those
// homes is built after the Registry.
func (p *Registry) SetSavedCodexHome(saved func(tickets.Address) (string, error)) {
	p.savedCodexHome = saved
}

// NewRegistry builds the Registry. publish announces an event after a project
// is added, removed or re-pathed; nil means nobody listens.
func NewRegistry(cfg func() Env, log *slog.Logger, idx *index.Index, set *settings.Holder, chat *notify.ServerChat, back RegistryBack, publish func(event string)) *Registry {
	return &Registry{cfg: cfg, log: log, idx: idx, settings: set, chat: chat, back: back, publish: publish}
}

// changed drops the project cache, then announces the change. It is a function,
// not a method, to keep Registry under its method limit.
func changed(p *Registry) {
	p.cache().Invalidate()
	if p.publish != nil {
		p.publish(wire.EventProjectsChanged)
	}
}

// NewMigrator builds the Migrator.
func NewMigrator(cfg func() Env, log *slog.Logger, back MigratorBack) *Migrator {
	m := &Migrator{cfg: cfg, log: log, back: back, done: make(chan struct{}), startupDone: make(chan struct{}), now: map[string]bool{}}
	m.ended.L = &m.mu
	return m
}

// NewChecks builds Checks over the Registry.
func NewChecks(cfg func() Env, reg *Registry, guards *runs.Guards) *Checks {
	return &Checks{cfg: cfg, projects: reg, guards: guards}
}

// cache is the index's project cache. With no index there is no store scan to
// follow, so every read goes to the store the config names now.
func (p *Registry) cache() *tickets.ProjectCache {
	if p.idx == nil {
		return tickets.NewProjectCache(p.cfg().TicketStore, nil)
	}
	return p.idx.ProjectCache()
}

// Dir finds the project's directory in the store.
func (p *Registry) Dir(project string) (string, error) {
	cache := p.cache()
	dirs, err := cache.Dirs()
	if err != nil {
		return "", err
	}
	for _, d := range dirs {
		if cache.Name(d) == project {
			return d, nil
		}
	}
	return "", fmt.Errorf("no project %s in the ticket store", project)
}

// ProjectFile is dir's project.json as of the last store scan.
func (p *Registry) ProjectFile(dir string) (config.ProjectFile, error) {
	return p.cache().File(dir)
}

// Of finds the project's directory in the store and the repo its agents run in.
func (p *Registry) Of(project string) (dir, repo string, err error) {
	d, err := p.Dir(project)
	if err != nil {
		return "", "", err
	}
	pf, err := config.ReadProjectFile(d)
	if err != nil {
		return "", "", err
	}
	if pf.Repo == nil {
		return "", "", fmt.Errorf("project %s has no repo", project)
	}
	return d, *pf.Repo, nil
}

// Epics is the named project's epics as of the last store scan; a project the
// scan has not seen yet is read from disk.
func (p *Registry) Epics(project string) ([]tickets.Epic, error) {
	cache := p.cache()
	dirs, err := cache.Dirs()
	if err != nil {
		return nil, err
	}
	for _, dir := range dirs {
		if cache.Name(dir) != project {
			continue
		}
		if epics, ok := p.idx.EpicsOf(dir); ok {
			return epics, nil
		}
		return tickets.LoadResolved(project, dir)
	}
	return nil, &tickets.AddressError{Code: tickets.CodeUnknownProject, Msg: "no project " + project}
}

// EpicsWithArchived is Epics plus the project's archived epics, so a commit
// trailer naming an archived epic still resolves.
func (p *Registry) EpicsWithArchived(project string) ([]tickets.Epic, error) {
	live, err := p.Epics(project)
	if err != nil {
		return nil, err
	}
	dir, err := p.Dir(project)
	if err != nil {
		return nil, err
	}
	archived, err := tickets.LoadArchived(dir)
	if err != nil {
		return nil, err
	}
	return append(slices.Clone(live), archived...), nil
}

// MergingOnMerged reports whether the project uses the on-merged merging policy.
// An unreadable project file falls back to the default policy.
func (p *Registry) MergingOnMerged(project string) bool {
	dir, err := p.Dir(project)
	if err != nil {
		return true
	}
	pf, _ := config.ReadProjectFile(dir)
	return pf.LandingPolicy() == config.LandingOnLanded
}

// worktreeDirKey identifies the project.json a cached worktree dir was read from.
type worktreeDirKey struct {
	mtime time.Time
	size  int64
}

type worktreeDirEntry struct {
	key worktreeDirKey
	dir string
}

// WorktreeDir is where the project's repo keeps its linked worktrees. The
// budget and token pollers ask for every live ticket each tick, and resolving
// it forks git, so a hit is served until project.json changes. A failed
// lookup is not cached.
func (p *Registry) WorktreeDir(project string) string {
	projectDir := filepath.Join(p.cfg().TicketStore, project)
	st, err := os.Stat(filepath.Join(projectDir, config.ProjectFileName))
	if err != nil {
		return ""
	}
	key := worktreeDirKey{mtime: st.ModTime(), size: st.Size()}
	p.worktreeDirsMu.Lock()
	e, ok := p.worktreeDirs[project]
	p.worktreeDirsMu.Unlock()
	if ok && e.key == key {
		return e.dir
	}
	pf, err := config.ReadProjectFile(projectDir)
	if err != nil || pf.Repo == nil {
		return ""
	}
	find := p.findRepo
	if find == nil {
		find = git.FindRepo
	}
	repo, err := find(*pf.Repo)
	if err != nil {
		return ""
	}
	dir := repo.LinkedWorktreeDir()
	p.worktreeDirsMu.Lock()
	if p.worktreeDirs == nil {
		p.worktreeDirs = map[string]worktreeDirEntry{}
	}
	p.worktreeDirs[project] = worktreeDirEntry{key: key, dir: dir}
	p.worktreeDirsMu.Unlock()
	return dir
}

// Folders maps each registered project's repo and linked worktree folders to
// its name.
func (p *Registry) Folders() (map[string]string, error) {
	cache := p.cache()
	dirs, err := cache.Dirs()
	if err != nil {
		return nil, err
	}
	folders := map[string]string{}
	for _, dir := range dirs {
		pf, err := cache.File(dir)
		if err != nil || pf.Repo == nil {
			continue
		}
		name := cache.Name(dir)
		folders[*pf.Repo] = name
		if worktrees := p.WorktreeDir(filepath.Base(dir)); worktrees != "" {
			folders[worktrees] = name
		}
	}
	return folders, nil
}

// DepsWith is addr's default deps talking to runner.
func (p *Registry) DepsWith(runner agentrunner.Runner, addr tickets.Address) deps.Deps {
	d := p.DefaultDepsFor(addr)
	d.Runner = runner
	d.ClaudeLogin = p.cfg().ClaudeLogin
	if p.cfg().Sleep != nil {
		d.Sleep = p.cfg().Sleep
	}
	if p.cfg().InstallDeps != nil {
		d.InstallDeps = deps.CapInstalls(p.cfg().InstallDeps)
	}
	return d
}

// ChatOverride is the project's own notification block from project.json, nil
// when it has none (or is unreadable) so its notifications use the global one.
func (p *Registry) ChatOverride(project string) *notify.ServerChatConfig {
	dir, err := p.Dir(project)
	if err != nil {
		return nil
	}
	pf, err := config.ReadProjectFile(dir)
	if err != nil || pf.Notifications == nil {
		return nil
	}
	n := pf.Notifications
	return &notify.ServerChatConfig{
		TelegramBotToken: n.Telegram.BotToken,
		TelegramChatID:   n.Telegram.ChatID,
		SlackWebhookURL:  n.Slack.WebhookURL,
		GateStatePath:    p.cfg().Chat.GateStatePath,
	}
}

// AgentsConfig is config agents.* for project, with the project's overrides on
// top.
func (p *Registry) AgentsConfig(project string) config.AgentsConfig {
	set := p.settings.Load()
	cfg := config.Config{Agents: config.AgentsConfig{Claude: set.AgentsClaude, Codex: set.AgentsCodex, DefaultHarness: set.AgentsDefaultHarness, WritableDirectories: set.AgentsWritableDirectories, Env: set.AgentsEnv, CodexPassEnv: &set.AgentsCodexPassEnv}}
	if pf, ok := p.cachedProjectFile(project); ok {
		cfg = cfg.WithProject(pf)
	}
	return cfg.Agents
}

// FixBatchConfig is config fix-batch.* for project, with the project's
// overrides on top. It is read at each join, so a change applies at once.
func (p *Registry) FixBatchConfig(project string) config.FixBatchConfig {
	def := config.DefaultFixBatchConfig()
	set := p.settings.Load().FixBatch
	// A snapshot built without the block holds zeros, which mean the defaults.
	cfg := config.Config{FixBatch: config.FixBatchConfig{
		MaxFollowUps:   cmp.Or(set.MaxFollowUps, def.MaxFollowUps),
		MaxWorkTokens:  cmp.Or(set.MaxWorkTokens, def.MaxWorkTokens),
		MaxEpicTickets: cmp.Or(set.MaxEpicTickets, def.MaxEpicTickets),
	}}
	if pf, ok := p.cachedProjectFile(project); ok {
		cfg = cfg.WithProject(pf)
	}
	return cfg.FixBatch
}

// ExecutionQueueConfig is the per-root caps of config execution-queue.* for
// project, with the project's overrides on top. Other fields are zero. It is
// read at each scheduling decision, so a change applies at once.
func (p *Registry) ExecutionQueueConfig(project string) config.ExecutionQueueConfig {
	def := config.DefaultExecutionQueueConfig()
	set := p.settings.Load()
	// A snapshot built without the block holds zeros, which mean the defaults.
	cfg := config.Config{ExecutionQueue: config.ExecutionQueueConfig{
		MaxConcurrentTicketsPerEpic: cmp.Or(max(set.MaxAgentsPerRoot, 0), def.MaxConcurrentTicketsPerEpic),
		MaxOneOffAgents:             cmp.Or(max(set.MaxOneOffAgents, 0), def.MaxOneOffAgents),
	}}
	if pf, ok := p.cachedProjectFile(project); ok {
		cfg = cfg.WithProject(pf)
	}
	return cfg.ExecutionQueue
}

// readProjectFile is swapped in tests to count parses.
var readProjectFile = config.ReadProjectFile

type projectFileEntry struct {
	key worktreeDirKey
	pf  config.ProjectFile
}

// cachedProjectFile is the project's parsed project.json. Each call costs one
// stat; the file is parsed again only when its mtime or size changed. A
// missing or invalid file reports false and is not cached. The result is
// shared: callers must not modify it.
func (p *Registry) cachedProjectFile(project string) (config.ProjectFile, bool) {
	dir, err := p.Dir(project)
	if err != nil {
		return config.ProjectFile{}, false
	}
	st, err := os.Stat(filepath.Join(dir, config.ProjectFileName))
	if err != nil {
		return config.ProjectFile{}, false
	}
	key := worktreeDirKey{mtime: st.ModTime(), size: st.Size()}
	p.projectFilesMu.Lock()
	e, ok := p.projectFiles[dir]
	p.projectFilesMu.Unlock()
	if ok && e.key == key {
		return e.pf, true
	}
	pf, err := readProjectFile(dir)
	if err != nil {
		return config.ProjectFile{}, false
	}
	p.projectFilesMu.Lock()
	if p.projectFiles == nil {
		p.projectFiles = map[string]projectFileEntry{}
	}
	p.projectFiles[dir] = projectFileEntry{key: key, pf: pf}
	p.projectFilesMu.Unlock()
	return pf, true
}

// prFlowConfig is the config of the PR flow for project, with the project's
// overrides on top. A function, not a method, to keep Registry under its method
// limit.
func prFlowConfig(p *Registry, project string) config.Config {
	set := p.settings.Load()
	cfg := config.Config{
		Skills:      config.SkillsConfig{CIFix: set.CIFixSkills},
		PromptNotes: config.PromptNotesConfig{PRText: set.PRTextNotes},
	}
	if pf, ok := p.cachedProjectFile(project); ok {
		cfg = cfg.WithProject(pf)
	}
	return cfg
}

// CIFixSkills is config skills.ci-fix for project: the project's list replaces
// the global one when it sets one.
func (p *Registry) CIFixSkills(project string) []string { return prFlowConfig(p, project).Skills.CIFix }

// PRTextNotes is config prompt-notes.pr-text for project, "" for no notes.
func (p *Registry) PRTextNotes(project string) string {
	return prFlowConfig(p, project).PromptNotes.PRText
}

// LaunchHarness is the harness a new interactive session in project starts on
// when its request names none. Unlike the Default harness it keeps an
// unregistered name, so createSession refuses it instead of silently running
// Claude.
func (p *Registry) LaunchHarness(project string) string {
	return cmp.Or(p.AgentsConfig(project).DefaultHarness, string(agent.AgentClaude))
}

// RunAgentConfig is the model and effort run's agent launched under, else
// the project's agents.* config. Every launch, finish and adoption resolves
// them here.
func (p *Registry) RunAgentConfig(project string, agentKind agent.AgentKind, run runs.Run) (model, effort string) {
	model, effort = agenttier.ResolveTier(p.AgentsConfig(project), agentKind, agent.TierWorker)
	return cmp.Or(run.Model, model), cmp.Or(run.Effort, effort)
}
