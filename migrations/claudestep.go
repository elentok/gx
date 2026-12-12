package migrations

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tokenledger"
)

// claudeStepName is a released name once shipped: never rename or reuse it. It
// is separate from ledgerStepName so a project that already applied the legacy
// backfill still runs this one.
const claudeStepName = "claude-usage-backfill"

// claudeReconciled reconciles every retained transcript once per pass.
func (p *Pass) claudeReconciled(home string) (metrics.ClaudeReconciliation, error) {
	read := func() (metrics.ClaudeReconciliation, error) {
		obs, err := metrics.ClaudeObservations(home)
		if err != nil {
			return metrics.ClaudeReconciliation{}, err
		}
		return metrics.ReconcileClaudeResponses(obs, time.Local), nil
	}
	if p == nil {
		return read()
	}
	p.claudeOnce.Do(func() { p.claudeRec, p.claudeErr = read() })
	return p.claudeRec, p.claudeErr
}

// backfillClaude recovers the project's response-level Claude usage into the
// corrected store. Legacy rows are untouched. A historical scan adds detail
// only: it records no observed coverage, and the days that lost a response
// are recorded as gaps.
func backfillClaude(e Env) ([]tickets.MigrationChange, error) {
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
	rec, err := e.Pass.claudeReconciled(home)
	if err != nil {
		return nil, err
	}
	project := tickets.ProjectName(root)
	noProject := e.Pass == nil || e.Pass.noProjectClaude.CompareAndSwap(false, true)

	store := tokenledger.OpenClaude(e.StateDir)
	existing, err := store.Responses()
	if err != nil {
		return nil, err
	}
	out := claudeResponsesOf(attr, project, noProject, rec, existing)
	var gaps []tokenledger.Interval
	if noProject {
		if gaps, err = incompleteGaps(rec); err != nil {
			return nil, err
		}
	}
	if len(out) == 0 && len(gaps) == 0 {
		return nil, nil
	}
	verb := "would be written"
	if !e.DryRun {
		verb = "written"
		if err := store.Commit(tokenledger.ClaudeCommit{Store: home, Responses: out, Gaps: gaps}); err != nil {
			return nil, err
		}
	}
	note := fmt.Sprintf("%d Claude responses %s, %d incomplete days", len(out), verb, len(gaps))
	return []tickets.MigrationChange{{Path: filepath.Join(e.StateDir, tokenledger.ClaudeFileName), Notes: []string{note}}}, nil
}

// claudeResponseDay shapes a reconciled response as the SessionDay that
// claudeContributions classifies.
func claudeResponseDay(r metrics.ClaudeResponse) metrics.SessionDay {
	d := metrics.SessionDay{Day: r.Day, Lineage: r.Lineage(), Roots: r.Roots}
	if d.Lineage == metrics.LineageRoot {
		d.SessionID, d.Roots = r.Roots[0], nil
	}
	return d
}
