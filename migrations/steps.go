package migrations

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/migrations/smalltaskfill"
	"github.com/elentok/gx/migrations/spendhistory"
	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketmigrate"
	"github.com/elentok/gx/tokenledger"
)

func init() {
	// The pause plan runs first and its apply last (see tickets/migrate_pause.go).
	// The question-section step still looks for "## Needs Answer", so it runs
	// before the apply.
	Default.Register(Step{Name: "pause-and-question-sections", Append: true, Run: pauseUnit})
	Default.Register(Step{Name: "backfill-merged-at", Append: true, Run: func(e Env) ([]tickets.MigrationChange, error) {
		return ticketmigrate.BackfillMergedAt(e.Root, epicLandedUnder(e.Dirs, e.LookupRoot))
	}})
	Default.Register(Step{Name: "backfill-epic-times", Append: true, Run: func(e Env) ([]tickets.MigrationChange, error) {
		return ticketmigrate.BackfillEpicTimes(e.Root)
	}})
	Default.Register(Step{Name: "backfill-ticket-totals", Run: backfillTicketTotals})
	Default.Register(Step{Name: "backfill-friction", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return ticketmigrate.BackfillFriction(e.Root, ticketFrictionUnder(e.LookupRoot))
	}})
	Default.Register(Step{Name: "backfill-epic-totals", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return ticketmigrate.BackfillEpicTotals(e.Root, epicTrailerLinesUnder(e.Dirs, e.LookupRoot))
	}})
	Default.Register(Step{Name: "destination-unconfirmed", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return ticketmigrate.MigrateDestinationUnconfirmed(e.Root)
	}})
	Default.Register(Step{Name: "design-step", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return ticketmigrate.MigrateDesignStep(e.Root, designProbeUnder(e.LookupRoot))
	}})
	Default.Register(Step{Name: "map-done", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return ticketmigrate.MigrateMapDone(e.Root, false)
	}})
	Default.Register(Step{Name: "ticket-creation", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return backfillTicketCreation(e.Root, false)
	}})
	Default.Register(Step{Name: "grilling", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return backfillGrilling(e.Dirs, e.LookupRoot, e.DryRun)
	}})
	// model-fields: ModelRan, ModelExpected, TierOverride, LongTicketTurns and the
	// model-mismatch pause are all optional. An older ticket reads as the zero
	// value, so there is nothing to rewrite.
	Default.Register(Step{Name: "model-fields", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	Default.Register(Step{Name: ledgerStepName, Append: true, Run: rebuildLedger})
	Default.Register(Step{Name: claudeStepName, Append: true, Run: backfillClaude})
	Default.Register(Step{Name: spendStepName, Append: true, Run: importSpend})
	// prefix-tokens: PrefixTokens is optional and an older ticket reads as zero,
	// so there is nothing to rewrite.
	Default.Register(Step{Name: "prefix-tokens", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// launch-stamp: Launch is optional and an older ticket reads as none, so
	// there is nothing to rewrite; old launches are not reported.
	Default.Register(Step{Name: "launch-stamp", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// classifier-outage: the pause reason is a new enum value; no older ticket
	// carries it, so there is nothing to rewrite.
	Default.Register(Step{Name: "classifier-outage", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// process-storm: a new pause reason enum value; no older ticket carries it.
	Default.Register(Step{Name: "process-storm", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// ci-fix-pr-text-types: new ticket type values; no older ticket carries them.
	Default.Register(Step{Name: "ci-fix-pr-text-types", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// pr-epic-fields: pr_number and pr_url are optional and read as zero when absent.
	Default.Register(Step{Name: "pr-epic-fields", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// pr-pause-kinds: new pause kind enum values; no older ticket or epic carries them.
	Default.Register(Step{Name: "pr-pause-kinds", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// original-address-list: original_address takes a string or a list; a string still parses and a single entry is written back as a string.
	Default.Register(Step{Name: "original-address-list", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// epic-archive-fields: archived_at, archived_workspace and branch_name are optional; absent is the default.
	Default.Register(Step{Name: "epic-archive-fields", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// ticket-scheduled-for: scheduled_for is optional; absent is the default.
	Default.Register(Step{Name: "ticket-scheduled-for", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// epic-range-backfill: range_base and range_tip are optional; absent is "no recorded range".
	Default.Register(Step{Name: "epic-range-backfill", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return ticketmigrate.BackfillEpicRange(e.Root, epicRangeUnder(e.Dirs, e.LookupRoot, e.Log))
	}})
	// area-epic-kind: kind: area is optional; existing stores need no rewrite.
	Default.Register(Step{Name: "area-epic-kind", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// backlog-epic-kind: the area epic kind was renamed backlog; rewrite kind: area.
	Default.Register(Step{Name: "backlog-epic-kind", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return ticketmigrate.MigrateAreaToBacklogKind(e.Root)
	}})
	// verify-stories: the ## Stories section is optional. A ticket without it
	// stays valid, so there is nothing to rewrite. Never rename this step.
	Default.Register(Step{Name: "verify-stories", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// pane-busy-to-iteration-error: agent_pane_busy no longer exists as a pause
	// reason. Never rename this step.
	Default.Register(Step{Name: "pane-busy-to-iteration-error", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return ticketmigrate.MigratePaneBusyToIterationError(e.Root)
	}})
	// initiative-epic-kind: kind: initiative and a map's initiative: and milestone:
	// fields are optional; existing stores need no rewrite. Never rename this step.
	Default.Register(Step{Name: "initiative-epic-kind", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// epic-blocker-lists: Epic.UnreleasedBlockers and InvalidBlockers are
	// derived in memory and never stored, so nothing needs rewriting. Never
	// rename this step.
	Default.Register(Step{Name: "epic-blocker-lists", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// iteration-blocked-status: a new iteration_status enum value; no older
	// ticket carries it. Never rename this step.
	Default.Register(Step{Name: "iteration-blocked-status", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// epic-auto-merge: auto_merge in an epic's ticket.md is optional and absent
	// means inherit the project, so nothing needs rewriting. Never rename this step.
	Default.Register(Step{Name: "epic-auto-merge", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// retro-link-repair: removes evolve_ticket links that open the wrong ticket
	// or none. Never rename this step.
	Default.Register(Step{Name: "retro-link-repair", Run: repairRetroLinks})
	// recompute-session-totals: lowers ticket and conversation totals that were
	// summed once per transcript line. Never rename this step.
	Default.Register(Step{Name: "recompute-session-totals", Run: recomputeSessionTotals})
	// recompute-epic-totals: lowers the epic and map sums of those totals. Never
	// rename this step.
	Default.Register(Step{Name: "recompute-epic-totals", Run: recomputeEpicTotals})
	// reprice-claude-costs: reprices saved Claude costs and the daily spend
	// history at the per-model-version prices. Never rename this step.
	Default.Register(Step{Name: "reprice-claude-costs", Run: repriceClaudeCosts})
	// follow-up-judge-fields: the judge ticket type, the follow-up and made
	// ticket judge fields and the Ready epic fields are new and optional; absent
	// is unset. Never rename this step.
	Default.Register(Step{Name: "follow-up-judge-fields", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// ready-epic-write-field: epicwrite.EpicFields gained the optional
	// ready_follow_ups key, which code sets; absent is unset. Never rename this
	// step.
	Default.Register(Step{Name: "ready-epic-write-field", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// design-step-stats: design_gx_version and design_step_stats are new and
	// optional; old Designs are filled by a later step. Never rename this step.
	Default.Register(Step{Name: "design-step-stats", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// design-writer-stats: design_writer_stats and design_faults are new and
	// optional; old Designs are filled by a later step. Never rename this step.
	Default.Register(Step{Name: "design-writer-stats", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// backfill-design-stats: fills the stats and the new design_build_cost of
	// past Designs from the transcripts still on disk. Never rename this step.
	Default.Register(Step{Name: "backfill-design-stats", Run: backfillDesignStats})
	// login-held-event: the run log gained the login-held event; older logs hold
	// none. Never rename this step.
	Default.Register(Step{Name: "login-held-event", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// judge-skip-pace-field: the skip_judge_pace ticket field is new and
	// optional; absent is false. Never rename this step.
	Default.Register(Step{Name: "judge-skip-pace-field", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// follow-up-urgent-mark: the urgent_mark ticket field is new and optional;
	// absent means never marked. Never rename this step.
	Default.Register(Step{Name: "follow-up-urgent-mark", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// slice-list: fills the slices: list of every kind: map Design that has an
	// impl epic. Never rename this step.
	Default.Register(Step{Name: "slice-list", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return ticketmigrate.BackfillSlices(e.Root)
	}})
	// slice-entry-fields: a slices: entry gained optional title, stories,
	// refactor and delivers. An entry without them covers the whole spec, so
	// nothing is rewritten. Never rename this step.
	Default.Register(Step{Name: "slice-entry-fields", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// slice-entry-needs: a slices: entry gained needs. A split published before
	// ran in order, so each of its Slices needs all earlier ones. Never rename
	// this step.
	Default.Register(Step{Name: "slice-entry-needs", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return ticketmigrate.BackfillSliceNeeds(e.Root)
	}})
	// impl-step-stats: a loop epic gained impl_step_stats, its done tickets'
	// time, cost and tokens by implementation part. Past merged epics are filled
	// from their ticket stamps. Never rename this step.
	Default.Register(Step{Name: "impl-step-stats", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return ticketmigrate.BackfillImplSteps(e.Root)
	}})
	// design-grilling-stats: design_step_stats gained chart, tickets, ticket_types,
	// spec_grilling and findings_grilling, and the spec and review no longer count
	// the grilling inside them. Past Designs are re-measured from their transcripts.
	// Never rename this step.
	Default.Register(Step{Name: "design-grilling-stats", Run: backfillDesignGrilling})
	// ticket-model-costs: a done ticket gained model_costs, its cost split by
	// model. Past tickets are filled from their transcripts. Never rename this
	// step.
	Default.Register(Step{Name: "ticket-model-costs", Run: backfillTicketModels})
	// impl-step-models: impl_step_stats parts gained models, summed from the
	// tickets' model_costs, so it runs after ticket-model-costs. Never rename
	// this step.
	Default.Register(Step{Name: "impl-step-models", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return ticketmigrate.BackfillImplStepModels(e.Root)
	}})
	// design-step-models: design_step_stats steps gained models. Past Designs
	// are re-measured from their transcripts. Never rename this step.
	Default.Register(Step{Name: "design-step-models", Run: backfillDesignModels})
	// removable-blockers: an epic's old blockers key was renamed removable_blockers.
	// Never rename this step.
	Default.Register(Step{Name: "removable-blockers", Run: renameRemovableBlockers})
	Default.Register(Step{Name: codexCwdStepName, Append: true, Run: fixCodexCwd})
	// claude-root-fill: old Claude spend records have no session id; fill it
	// from the transcripts. Never rename this step.
	Default.Register(Step{Name: claudeRootStepName, Append: true, Run: fillClaudeRoots})
	// claude-model-fill: old Claude spend records have no model; fill it from
	// the transcripts. Never rename this step.
	Default.Register(Step{Name: claudeModelStepName, Append: true, Run: fillClaudeModels})
	// epic-rebase-fields: the rebase_state, rebase_reason and rebase_push epic
	// keys are new and optional; absent means no rebase. Never rename this step.
	Default.Register(Step{Name: "epic-rebase-fields", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// Changes no data: the mock review's ticket type, pause reason and
	// behaviour_changed field are absent from every older store, and a missing
	// review data file (tickets/mockreview) reads as empty.
	Default.Register(Step{Name: "mock-review", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// Changes no data: review data with no measurements reads as none.
	Default.Register(Step{Name: "mock-measurements", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// Changes no data: nothing wrote a repair record before it got these fields.
	Default.Register(Step{Name: "mock-repair-record", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// Changes no data: a round with no told groups is told of again.
	Default.Register(Step{Name: "mock-review-told", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// Changes no data: a round with no finished field is not finished.
	Default.Register(Step{Name: "mock-review-finished", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// Changes no data: a round with no each field has every switch off.
	Default.Register(Step{Name: "mock-review-each", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// Changes no data: review data with no fix_verifies has added no verify.
	Default.Register(Step{Name: "mock-review-fix-verifies", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// Changes no data: a round with no told_repairs has told of no repair.
	Default.Register(Step{Name: "mock-review-told-repairs", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// Changes no data: a finished review from before has no fix tickets to name.
	Default.Register(Step{Name: "mock-review-fix-tickets", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// Changes no data: the next check groups an unfinished round again.
	Default.Register(Step{Name: "mock-review-screen-reason", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// Changes no data: a repair record with no boxes marks nothing.
	Default.Register(Step{Name: "mock-repair-boxes", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// Changes no data: a review screen with no note shows none.
	Default.Register(Step{Name: "mock-review-screen-note", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	// Changes no data: a round with no reopening field has no finish to complete.
	Default.Register(Step{Name: "mock-review-reopening", Run: func(e Env) ([]tickets.MigrationChange, error) {
		return nil, nil
	}})
	Default.Register(Step{Name: "small-task-claude-fill", Append: true, Run: fillSmallTasks})
	// spend-history-fill: spend records for work done before the transcript
	// import. Never rename this step.
	Default.Register(Step{Name: "spend-history-fill", Append: true, Run: fillSpendHistory})
}

// costRepairSteps are the steps that repair saved ticket costs.
var costRepairSteps = []string{"recompute-session-totals", "reprice-claude-costs", "ticket-model-costs"}

// spendHistoryDays is how long before the transcript import the history fill
// stops, so it does not meet the usage the import read.
const spendHistoryDays = 30

// fillSpendHistory runs the history fill of ticket spend. It waits, with no
// error, until the transcript import is done and every project's costs are
// repaired; the last project that migrates does the fill.
func fillSpendHistory(e Env) ([]tickets.MigrationChange, error) {
	if e.DryRun || e.StateDir == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(filepath.Join(e.StateDir, spendDoneFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	imported, err := time.Parse(time.RFC3339, strings.TrimSpace(string(raw)))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", spendDoneFile, err)
	}
	cfg, err := e.Dirs.Load()
	if err != nil || cfg.TicketStore.Path == "" {
		return nil, err
	}
	projects, err := tickets.ProjectDirs(cfg.TicketStore.Path)
	if err != nil {
		return nil, err
	}
	for _, dir := range projects {
		applied, err := readApplied(filepath.Join(dir, AppliedFile))
		if err != nil {
			return nil, err
		}
		for _, step := range costRepairSteps {
			if !slices.Contains(applied, step) {
				return nil, nil
			}
		}
	}
	data, err := e.Dirs.DataDir()
	if err != nil {
		return nil, err
	}
	metas, err := readAttrMetas(data)
	if err != nil {
		return nil, err
	}
	talks, err := conversations.DirIn(e.Dirs)
	if err != nil {
		return nil, err
	}
	return spendhistory.Fill(spendhistory.Options{
		StateDir: e.StateDir, Projects: projects, Log: e.Log, Conversations: talks,
		Cutoff: imported.Local().AddDate(0, 0, -spendHistoryDays).Format(tokenledger.DayLayout),
		Epics:  allEpics, Group: ticketGroup, Steps: ticketSteps, Native: nativeIDs(metas),
	})
}

// fillSmallTasks runs the history fill of the Small task runs.
func fillSmallTasks(e Env) ([]tickets.MigrationChange, error) {
	// It reads git, so only a call that is filled pays for it.
	var checkout func(string) string
	return smalltaskfill.Fill(smalltaskfill.Options{
		Dirs: e.Dirs, StateDir: e.StateDir, DryRun: e.DryRun, Log: e.Log,
		Project: func(cwd string) string {
			if checkout == nil {
				checkout = CheckoutProjects(spendRoots(e))
			}
			return checkout(cwd)
		},
	})
}

// backfillTicketTotals runs ticketmigrate.BackfillTicketTotals for the project
// at e.Root.
func backfillTicketTotals(e Env) ([]tickets.MigrationChange, error) {
	home, err := e.Dirs.Home()
	if err != nil {
		return nil, err
	}
	find := e.Pass.transcripts(home).Find
	totals := func(ids []string) (int64, float64, error) { return metrics.SessionIDsTotals(find, ids) }
	return ticketmigrate.BackfillTicketTotals(e.Root, totals, conflictSessionsUnder(e.LookupRoot))
}

// pauseUnit plans the pause migration, runs the frontmatter migration and the
// question-section step, then applies the pause plan. A failure of the plan or
// the frontmatter migration is early: nothing was changed.
func pauseUnit(e Env) ([]tickets.MigrationChange, error) {
	pause, err := ticketmigrate.PlanPauseMigration(e.Root)
	if err != nil {
		return nil, earlyError{err}
	}
	result, err := ticketmigrate.Migrate(e.Root)
	if err != nil {
		return nil, earlyError{err}
	}
	changes := result.Changes
	moved, err := ticketmigrate.MigrateQuestionSections(e.Root, time.Now())
	changes = append(changes, moved...)
	if err != nil {
		return changes, err
	}
	paused, err := ticketmigrate.ApplyPauseMigration(pause)
	return mergeChanges(changes, paused), err
}
