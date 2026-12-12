package migrations

import (
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/designstats"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tokenledger"
	"github.com/elentok/gx/transcript"
)

// ledgerStepName is a released name once shipped: never rename or reuse it.
const ledgerStepName = "token-ledger-backfill"

// Pass is what the project runs of one migration pass share: one server
// start-up run over all projects, or one `gx tickets migrate` invocation. A nil
// *Pass is a pass of one project run.
type Pass struct {
	noProjectDone     atomic.Bool
	noProjectRepriced atomic.Bool
	noProjectClaude   atomic.Bool

	claudeOnce sync.Once
	claudeRec  metrics.ClaudeReconciliation
	claudeErr  error

	scanOnce sync.Once
	claude   []metrics.SessionDay
	codex    []codexsession.DayUsage
	scanErr  error

	indexOnce sync.Once
	index     *transcript.Index

	designOnce sync.Once
	designs    *designstats.Scanner
}

// designScanner measures Designs, reading their transcripts once per pass.
func (p *Pass) designScanner(homes designstats.Homes) *designstats.Scanner {
	if p == nil {
		return designstats.NewScanner(homes)
	}
	p.designOnce.Do(func() { p.designs = designstats.NewScanner(homes) })
	return p.designs
}

// transcripts finds transcripts by session id, listing the project folders
// once per pass.
func (p *Pass) transcripts(home string) *transcript.Index {
	if p == nil {
		return transcript.NewIndex(home)
	}
	p.indexOnce.Do(func() { p.index = transcript.NewIndex(home) })
	return p.index
}

// claimNoProject reports whether this is the first run of the pass, which owns
// the transcripts that belong to no project.
func (p *Pass) claimNoProject() bool {
	if p == nil {
		return true
	}
	return p.noProjectDone.CompareAndSwap(false, true)
}

// claimNoProjectReprice is claimNoProject for the reprice step, which can run
// in the same pass as the rebuild.
func (p *Pass) claimNoProjectReprice() bool {
	if p == nil {
		return true
	}
	return p.noProjectRepriced.CompareAndSwap(false, true)
}

// scan reads every transcript once per pass, so a pass over many projects does
// not rescan them for each one.
func (p *Pass) scan(home string) ([]metrics.SessionDay, []codexsession.DayUsage, error) {
	read := func() (c []metrics.SessionDay, x []codexsession.DayUsage, err error) {
		if c, err = metrics.ClaudeSessionDays(home, time.Local); err != nil {
			return nil, nil, err
		}
		x, err = codexsession.SessionDaysIn(filepath.Join(home, ".codex"), time.Local)
		return c, x, err
	}
	if p == nil {
		return read()
	}
	p.scanOnce.Do(func() { p.claude, p.codex, p.scanErr = read() })
	return p.claude, p.codex, p.scanErr
}

// projectLedgerRows reads the project's transcripts as daily ledger rows. A
// root that is not a store project has none. claim is the step's own
// once-per-pass claim on the transcripts that belong to no project.
func projectLedgerRows(e Env, claim func() bool) ([]tokenledger.Row, error) {
	root := e.LookupRoot
	if root == "" {
		root = e.Root
	}
	if _, err := config.ReadProjectFile(root); err != nil {
		return nil, nil
	}
	home, err := e.Dirs.Home()
	if err != nil {
		return nil, err
	}
	attr, err := Attribute(e.Dirs, root)
	if err != nil {
		return nil, err
	}
	claude, codex, err := e.Pass.scan(home)
	if err != nil {
		return nil, err
	}
	return ledgerRows(attr, tickets.ProjectName(root), claim(), claude, codex), nil
}

// rebuildLedger rebuilds the project's daily tokens and dollars from the old
// transcripts (see tokenledger.ApplyRebuilt). A project with no transcripts has
// nothing to rebuild.
func rebuildLedger(e Env) ([]tickets.MigrationChange, error) {
	rows, err := projectLedgerRows(e, e.Pass.claimNoProject)
	if err != nil || len(rows) == 0 {
		return nil, err
	}

	ledger, err := tokenledger.Open(e.StateDir)
	if err != nil {
		return nil, err
	}
	days, skipped, tokens, dollars, err := ledger.PlanRebuilt(rows)
	if err != nil {
		return nil, err
	}

	verb := "written"
	if e.DryRun {
		verb = "would be written"
	} else {
		written, _, err := ledger.ApplyRebuilt(rows)
		if err != nil {
			return nil, err
		}
		if written == 0 {
			return nil, nil
		}
	}
	note := fmt.Sprintf("%d days %s, %d days skipped (live rows exist), %d tokens, $%.2f", days, verb, skipped, tokens, dollars)
	return ledgerChange(e, note), nil
}

// repriceLedger reprices the Claude buckets of the project's daily history.
func repriceLedger(e Env) ([]tickets.MigrationChange, error) {
	rows, err := projectLedgerRows(e, e.Pass.claimNoProjectReprice)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	ledger, err := tokenledger.Open(e.StateDir)
	if err != nil {
		return nil, err
	}
	// Planned first: Reprice takes the lock, which creates the state dir.
	buckets, delta, err := ledger.PlanReprice(rows)
	if err != nil || buckets == 0 {
		return nil, err
	}

	verb := "would be repriced"
	if !e.DryRun {
		verb = "repriced"
		if buckets, err = ledger.Reprice(rows); err != nil || buckets == 0 {
			return nil, err
		}
	}
	return ledgerChange(e, fmt.Sprintf("%d buckets %s, $%+.2f", buckets, verb, delta)), nil
}

func ledgerChange(e Env, note string) []tickets.MigrationChange {
	return []tickets.MigrationChange{{Path: filepath.Join(e.StateDir, tokenledger.FileName), Notes: []string{note}}}
}

// ledgerRows sums the per-day deltas of the project's sessions into ledger
// rows. The sessions that belong to no project are included when noProject.
func ledgerRows(attr Attributions, project string, noProject bool, claude []metrics.SessionDay, codex []codexsession.DayUsage) []tokenledger.Row {
	sums := map[tokenledger.Key]tokenledger.Row{}
	add := func(c Contribution) {
		if c.Project != project && !(noProject && c.Project == "") {
			return
		}
		k := tokenledger.Key{Day: c.Day, Project: c.Project, Group: c.Group, Harness: c.Harness}
		r := sums[k]
		r.Key = k
		r.Tokens += c.Tokens
		r.Dollars += c.Dollars
		r.Rebuilt = true
		sums[k] = r
	}
	for _, c := range claudeContributions(attr, claude) {
		add(c)
	}
	for _, d := range codex {
		at := attr.Of(d.SessionID)
		add(Contribution{Day: d.Day, Group: at.Group, Project: at.Project, Harness: string(harness.Codex), Tokens: int64(d.Tokens)})
	}
	out := make([]tokenledger.Row, 0, len(sums))
	for _, r := range sums {
		out = append(out, r)
	}
	return out
}
