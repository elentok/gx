package designs

import (
	"log/slog"
	"path/filepath"
	"sync"

	"github.com/elentok/gx/designstats"
	"github.com/elentok/gx/server/chatdrafts"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/version"
)

// StatsStamper saves each Design's gx version and step numbers on its map.
type StatsStamper struct {
	enabled bool
	// home holds the Claude transcripts the numbers are measured from.
	home string
	// transcripts keeps the parsed ones between stamps.
	transcripts      designstats.Cache
	conversationsDir string
	log              *slog.Logger
	projects         *projects.Registry
	guards           *runs.Guards
	// pastWhenSeen maps each epic address a rescan has seen to whether it was
	// already past Branch the first time.
	pastWhenSeen sync.Map
	// locks keeps, per epic address, an older measurement from being written
	// over a newer one.
	locks   keyLocks
	hookDir string
}

func newStatsStamper(d Deps) *StatsStamper {
	return &StatsStamper{
		enabled: d.StampStats, home: d.Home, conversationsDir: d.ConversationsDir,
		log: d.Log, projects: d.Projects, guards: d.Guards, hookDir: d.ForkHookDir,
	}
}

// Stamp saves the map's numbers in the background. It does nothing when stamping
// is off, and skips a Design that was already past Branch when first seen: those
// are left to the fill of past Designs. A map no rescan has seen yet is skipped
// too, as a session that ended while the server was down is recorded before the
// first one.
func (s *StatsStamper) Stamp(project, epic string) {
	if !s.enabled {
		return
	}
	addr := project + ":" + epic
	if past, seen := s.pastWhenSeen.Load(addr); !seen || past.(bool) {
		s.log.Info("design stats skipped", "map", addr)
		return
	}
	s.guards.GoSettle(func() {
		defer s.locks.lock(addr)()
		if err := s.write(project, epic); err != nil {
			s.log.Warn("design stats not stamped", "map", addr, "err", err)
		}
	})
}

// sawStep takes the map's step at a rescan, with the one before it unless this
// is the first one seen.
func (s *StatsStamper) sawStep(project, epic string, prev any, step tickets.DesignStep) {
	switch {
	case prev == nil:
		s.pastWhenSeen.Store(project+":"+epic, pastBranchStep(step))
	case prev != step && measuredStep(step):
		s.Stamp(project, epic)
	}
}

// measuredStep reports whether a move to step saves the Design's numbers.
func measuredStep(step tickets.DesignStep) bool {
	switch step {
	case tickets.StepReview, tickets.StepGrillFindings, tickets.StepCreateTickets, tickets.StepBranch, tickets.StepDone:
		return true
	}
	return false
}

func (s *StatsStamper) write(project, epic string) error {
	projectDir, _, err := s.projects.Of(project)
	if err != nil {
		return err
	}
	path := filepath.Join(projectDir, epic)
	saved := tickets.LoadEpicTicketMD(path)
	if !saved.IsMap {
		return nil
	}
	if chatdrafts.HookArmed(s.hookDir, chatdrafts.HookStatsHold) {
		s.log.Info("design stats held", "map", project+":"+epic)
		chatdrafts.HookHold(s.hookDir, chatdrafts.HookStatsHold)
	}
	// A project with no Codex home still has its Claude transcripts.
	codexHome, err := s.projects.CodexHome()
	if err != nil {
		s.log.Warn("design stats: no Codex home", "err", err)
	}
	homes := designstats.Homes{Claude: s.home, Conversations: s.conversationsDir, Codex: codexHome}
	measured, err := s.transcripts.Scanner(homes).Measure(project, epic, path)
	if err != nil {
		return err
	}
	stats := measured.Steps
	if saved.DesignStepStats != nil {
		stats = stats.Over(*saved.DesignStepStats)
	}
	writers := measured.Writers.Over(saved.DesignWriterStats)
	faults := measured.Faults
	if saved.DesignFaults != nil {
		faults = faults.Over(*saved.DesignFaults)
	}
	if err := epicstamp.StampEpicFields(path, map[string]any{"design_gx_version": version.Get()}); err != nil {
		return err
	}
	// A field with nothing measured and nothing saved stays off the map.
	fields := map[string]any{}
	if !stats.IsZero() {
		fields["design_step_stats"] = stats
	}
	if len(writers) > 0 {
		fields["design_writer_stats"] = writers
	}
	if faults != (schema.DesignFaults{}) {
		fields["design_faults"] = faults
	}
	if len(fields) > 0 {
		if err := epicstamp.OverwriteEpicFields(path, fields); err != nil {
			return err
		}
	}
	s.log.Info("design stats stamped", "map", project+":"+epic)
	return nil
}
