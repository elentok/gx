package server

import (
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/migrationstate"
)

// projectsEnvOf is how the projects types see the Server's config: they hold
// this getter and call it on every read, so a later change to the config shows.
func (s *Server) projectsEnvOf() projects.Env {
	c := &s.cfg
	env := projects.Env{
		TicketStore: c.TicketStore, StateDir: c.StateDir, Env: c.Env,
		SessionsDir: c.SessionsDir, ConversationsDir: c.ConversationsDir, ConfigPath: c.ConfigPath, Migrations: c.Migrations,
		Chat: c.Chat, GuardPoll: c.GuardPoll, RefreshSkills: c.RefreshSkills,
		InstallDeps: c.InstallDeps, RateLimitResetBuffer: c.RateLimitResetBuffer, RunnerWait: c.RunnerWait, Sleep: c.Sleep,
	}
	// A nil *claudelogin.Login in the interface would not read as nil.
	if s.claudeLogin != nil {
		env.ClaudeLogin = s.claudeLogin
	}
	return env
}

// initProjects builds the projects Registry, Migrator and Checks from the
// Server's own fields. Tests that build a bare Server call it too.
func (s *Server) initProjects() {
	s.projects = projects.NewRegistry(s.projectsEnvOf, s.log, s.idx, &s.settings, s.chat, projectsBack{s},
		func(event string) { s.events.Publish(event, "") })
	s.migrator = projects.NewMigrator(s.projectsEnvOf, s.log, projectsBack{s})
	s.checks = projects.NewChecks(s.projectsEnvOf, s.projects, s.guards)
}

// projectsBack is projects.RegistryBack and projects.MigratorBack.
type projectsBack struct{ s *Server }

// BusyAddresses implements projects.RegistryBack.
func (b projectsBack) BusyAddresses() []string {
	s := b.s
	var out []string
	for _, it := range s.queue.List() {
		out = append(out, it.Address)
	}
	for _, r := range s.registry.List() {
		out = append(out, r.Address)
	}
	return out
}

// FailuresChanged implements projects.MigratorBack.
func (b projectsBack) FailuresChanged() {
	s := b.s
	s.events.Publish(wire.EventMigrationFailuresChanged, "")
	s.guards.Kick() // a clear ends a Migration block: claim now, not at the next tick
}

// ProgressChanged implements projects.MigratorBack.
func (b projectsBack) ProgressChanged() {
	b.s.events.Publish(migrationstate.EventProgress, "")
}

// migrationView holds the Migrator and its Server-level accessors; the Server
// embeds it so these methods stay off the Server's own method count.
type migrationView struct{ migrator *projects.Migrator }

// MigrationsDone is closed when the start-up migration of every project has
// ended, whether each project passed or failed. It is closed even when there is
// no ticket store.
func (v migrationView) MigrationsDone() <-chan struct{} { return v.migrator.Done() }

// MigrationFailures reads the saved failed migrations of the projects now in
// the ticket store. The CLI writes the record, so each call reads the file.
func (v migrationView) MigrationFailures() []migrationstate.MigrationFailure {
	return v.migrator.Failures()
}

// StartupDone closes once the startup steps, the first rescan among them, ended.
func (v migrationView) StartupDone() <-chan struct{} { return v.migrator.StartupDone() }

// WorktreeDir is where the project's iteration worktrees live.
func (s *Server) WorktreeDir(project string) string { return s.projects.WorktreeDir(project) }
