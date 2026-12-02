package projects

import (
	"context"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/migratefail"
	"github.com/elentok/gx/migrations"
	"github.com/elentok/gx/projectlock"
	"github.com/elentok/gx/server/wire/migrationstate"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets"
)

// MigratorBack is what the Migrator reads from the Server.
type MigratorBack interface {
	// FailuresChanged announces a change to the saved migration failures.
	FailuresChanged()
	// ProgressChanged announces a change to Migrator.Progress.
	ProgressChanged()
}

// Migrator runs the start-up migration of every project and the retries, and
// reads the failures they leave.
type Migrator struct {
	cfg  func() Env
	log  *slog.Logger
	back MigratorBack
	// done closes when the start-up migration run ends.
	done chan struct{}
	// startupDone closes when the steps that run after the migrations (the
	// first scan, merge recovery, run reclaim) have ended; claiming waits for it.
	startupDone chan struct{}
	// now holds the projects a migration run (the start-up run or Retry) is in
	// flight for; ended is signalled when one leaves it.
	mu    sync.Mutex
	ended sync.Cond
	now   map[string]bool
	// progress is the start-up run's current step, nil between projects; mu guards it.
	progress *migrationstate.MigrationProgress
}

// Progress is where the start-up run is, or nil. A retry reports none.
func (m *Migrator) Progress() *migrationstate.MigrationProgress {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.progress
}

// setProgress replaces the progress; p is never changed afterwards.
func (m *Migrator) setProgress(p *migrationstate.MigrationProgress) {
	m.mu.Lock()
	changed := m.progress != p
	m.progress = p
	m.mu.Unlock()
	if changed {
		m.back.ProgressChanged()
	}
}

// Done is closed when the start-up migration of every project has ended,
// whether each project passed or failed. It is closed even when there is no
// ticket store.
func (m *Migrator) Done() <-chan struct{} { return m.done }

// StartupDone is closed when the steps that run after the migrations have
// ended; claiming waits for it.
func (m *Migrator) StartupDone() <-chan struct{} { return m.startupDone }

// EndStartup closes StartupDone. Call it once.
func (m *Migrator) EndStartup() { close(m.startupDone) }

// migrating reports whether the start-up migration run is still going.
func (m *Migrator) Migrating() bool {
	select {
	case <-m.done:
		return false
	default:
		return true
	}
}

func (m *Migrator) Steps() *migrations.Registry {
	if m.cfg().Migrations != nil {
		return m.cfg().Migrations
	}
	return migrations.Default
}

// migrateAll migrates the projects one after another. A failure is saved and
// the next project still runs. It does not stop a step in progress when ctx
// ends; it only starts no further project.
func (m *Migrator) MigrateAll(ctx context.Context) {
	defer close(m.done)
	if m.cfg().TicketStore == "" {
		return
	}
	dirs, err := tickets.ProjectDirs(m.cfg().TicketStore)
	if err != nil {
		m.log.Error("list projects to migrate", "err", err)
		return
	}
	reg := m.Steps()
	if unknown, err := reg.UnknownApplied(dirs...); err != nil {
		m.log.Warn("read applied migrations", "err", err)
	} else if len(unknown) > 0 {
		m.log.Warn("applied migrations unknown to this gx (a newer version ran them)", "names", strings.Join(unknown, ", "))
	}
	pass := &migrations.Pass{}
	var skipped []string
	// Done promises that no start-up migration is still going, so wait for the
	// retries that took a project from this run.
	defer func() { m.awaitEnd(skipped) }()
	for i, dir := range dirs {
		if ctx.Err() != nil {
			return
		}
		name := tickets.ProjectName(dir)
		if !m.begin(name) {
			m.log.Info("skip migration: a retry of the project is running", "project", name)
			skipped = append(skipped, name)
			continue
		}
		m.migrateProject(reg, dir, pass, func(step, total int) {
			m.setProgress(&migrationstate.MigrationProgress{Project: name, Place: i + 1, Projects: len(dirs), Step: step, Steps: total})
		})
		m.setProgress(nil)
		m.end(name)
	}
}

// Retry runs the project's pending steps in the background, the same code path
// as the start-up run.
func (m *Migrator) Retry(project string) (ops.RetryMigrationResult, error) {
	dir := ""
	if m.cfg().TicketStore != "" {
		dirs, err := tickets.ProjectDirs(m.cfg().TicketStore)
		if err != nil {
			return ops.RetryMigrationResult{}, err
		}
		for _, d := range dirs {
			if tickets.ProjectName(d) == project {
				dir = d
			}
		}
	}
	if dir == "" {
		return ops.RetryMigrationResult{Refused: true, Reason: ops.ReasonRetryUnknownProject, Message: "no project " + project}, nil
	}
	if !m.begin(project) {
		return ops.RetryMigrationResult{Refused: true, Reason: ops.ReasonRetryRunning, Message: "project " + project + " is migrating"}, nil
	}
	go func() {
		defer m.end(project)
		m.migrateProject(m.Steps(), dir, &migrations.Pass{}, nil)
	}()
	return ops.RetryMigrationResult{Started: true}, nil
}

// begin marks project as migrating; it reports false when another run of that
// project is already in flight.
func (m *Migrator) begin(project string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.now[project] {
		return false
	}
	m.now[project] = true
	return true
}

func (m *Migrator) end(project string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.now, project)
	m.ended.Broadcast()
}

// awaitEnd blocks until no run of any of the projects is in flight.
func (m *Migrator) awaitEnd(projects []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for slices.ContainsFunc(projects, func(p string) bool { return m.now[p] }) {
		m.ended.Wait()
	}
}

func (m *Migrator) migrateProject(reg *migrations.Registry, dir string, pass *migrations.Pass, progress func(step, total int)) {
	name := tickets.ProjectName(dir)
	unlock, err := projectlock.Exclusive(dir)
	if err != nil {
		m.recordFailure(name, err)
		return
	}
	defer unlock()
	changes, _, err := reg.Run(migrations.Env{
		Dirs: config.DirsFrom(m.cfg().Env), Root: dir, LookupRoot: dir,
		AppliedPath: filepath.Join(dir, migrations.AppliedFile),
		SkipApplied: true,
		StateDir:    m.cfg().StateDir, Pass: pass, Log: m.log, Progress: progress,
	})
	for _, c := range changes {
		for _, note := range c.Notes {
			m.log.Info("migration note", "project", name, "path", c.Path, "note", note)
		}
	}
	if err != nil {
		m.recordFailure(name, err)
		return
	}
	// Clear takes a lock file in the state dir; skip it when there is no record.
	if recorded, err := migratefail.Read(m.cfg().StateDir, []string{name}); err == nil && len(recorded) == 0 {
		return
	}
	if err := migratefail.Clear(m.cfg().StateDir, name); err != nil {
		m.log.Error("clear migration failure", "project", name, "err", err)
	}
}

func (m *Migrator) recordFailure(project string, err error) {
	m.log.Error("migration failed", "project", project, "err", err)
	if recErr := migratefail.Record(m.cfg().StateDir, project, err.Error()); recErr != nil {
		m.log.Error("save migration failure", "project", project, "err", recErr)
	}
}
