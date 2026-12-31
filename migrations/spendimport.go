package migrations

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/elentok/gx/spendcollect"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tokenledger"
)

// spendStepName is a released name once shipped: never rename or reuse it.
const spendStepName = "spend-store-import"

// spendDoneFile marks the machine-wide import in the state dir. The step runs
// once per project, the import once per machine.
const spendDoneFile = "spend-import-done"

// spendBackfillDays is how far back the migration reads transcripts.
const spendBackfillDays = 90

const legacyInteractiveGroup = "Interactive"

// afterSpendFile is a test seam: it runs after each transcript of the fill is
// stored and fails the fill when it returns an error.
var afterSpendFile func(done int) error

// fillCodexRollouts is a test seam for the Codex fill.
var fillCodexRollouts = spendcollect.FillCodex

// importSpend creates spend.db, imports claude-usage.json, renames the legacy
// Interactive group to Chat and fills from every Claude transcript. Every part
// is safe to repeat; the marker is written only after the fill ends.
func importSpend(e Env) ([]tickets.MigrationChange, error) {
	if e.DryRun || e.StateDir == "" {
		return nil, nil
	}
	marker := filepath.Join(e.StateDir, spendDoneFile)
	if _, err := os.Stat(marker); err == nil {
		return nil, nil
	}
	if err := os.MkdirAll(e.StateDir, 0o755); err != nil {
		return nil, err
	}
	home, err := e.Dirs.Home()
	if err != nil {
		return nil, err
	}
	spend, err := spendstore.Open(filepath.Join(e.StateDir, spendstore.FileName))
	if err != nil {
		return nil, err
	}
	defer spend.Close()

	unobserved := map[string]bool{}
	imported, err := importClaudeJSON(e, home, spend, unobserved)
	if err != nil {
		return nil, err
	}
	if err := spend.RenameGroup(legacyInteractiveGroup, tokenledger.GroupChat); err != nil {
		return nil, err
	}
	// Both fills share it, so the backfill reads the ticket stores once.
	run := newEvidenceRun(nil)
	filled, err := fillClaude(e, home, spend, run)
	if err != nil {
		return nil, err
	}
	if err := markUnobservedPartial(spend, unobserved); err != nil {
		return nil, err
	}
	if err := fillCodex(e, spend, run); err != nil {
		return nil, err
	}
	if err := os.WriteFile(marker, []byte(time.Now().UTC().Format(time.RFC3339)+"\n"), 0o644); err != nil {
		return nil, err
	}
	if imported == 0 && filled == 0 {
		return nil, nil
	}
	note := fmt.Sprintf("%d Claude responses imported, %d transcripts filled", imported, filled)
	return []tickets.MigrationChange{{Path: filepath.Join(e.StateDir, spendstore.FileName), Notes: []string{note}}}, nil
}

// importClaudeJSON moves the records of claude-usage.json into the store, each
// with the time of its response in its transcript. A record whose transcript is
// gone has no time: it stays in its day total and makes the day partial. The
// file is removed last, so a crash imports it again.
//
// A day the old ledger did not observe is stored nowhere (the store reads it as
// unavailable); it goes into unobserved, so a transcript fill that later puts
// usage on it can make it partial instead of observed.
func importClaudeJSON(e Env, home string, spend *spendstore.Store, unobserved map[string]bool) (int, error) {
	path := filepath.Join(e.StateDir, tokenledger.ClaudeFileName)
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	ledger := tokenledger.OpenClaude(e.StateDir)
	old, err := ledger.Responses()
	if err != nil {
		return 0, err
	}
	rec, err := e.Pass.claudeReconciled(home)
	if err != nil {
		return 0, err
	}
	at, model := map[string]time.Time{}, map[string]string{}
	for _, r := range rec.Responses {
		id := r.RequestID + "|" + r.MessageID
		at[id], model[id] = r.At, r.Usage.Model
	}
	first, last := "", ""
	untimed := map[string]bool{}
	for id, r := range old {
		t := at[id]
		err := spend.Upsert(spendstore.Record{
			ID: claudeSpendID(id), Harness: spendstore.HarnessClaude,
			At: t, Day: r.Day, Project: r.Project, Group: r.Group, Reason: r.Reason, Model: model[id],
			Input: r.Input, Output: r.Output, CacheRead: r.CacheRead, CacheWrite: r.CacheWrite, Dollars: r.Dollars,
		})
		if err != nil {
			return 0, err
		}
		if t.IsZero() {
			untimed[r.Day] = true
		}
		if first == "" || r.Day < first {
			first = r.Day
		}
		if r.Day > last {
			last = r.Day
		}
	}
	// Coverage outside the responses' own span (or with no responses) counts too.
	cf, cl, err := ledger.CoverageSpan(home, time.Local)
	if err != nil {
		return 0, err
	}
	if cf != "" && (first == "" || cf < first) {
		first = cf
	}
	if cl > last {
		last = cl
	}
	if first != "" {
		days, err := ledger.Range(home, first, last, time.Local)
		if err != nil {
			return 0, err
		}
		for _, d := range days {
			if d.Coverage == spendstore.CoverageUnavailable {
				unobserved[d.Day] = true
				continue
			}
			if err := spend.SetCoverage(spendstore.HarnessClaude, d.Day, d.Coverage); err != nil {
				return 0, err
			}
		}
	}
	for d := range untimed {
		if err := spend.SetCoverage(spendstore.HarnessClaude, d, spendstore.CoveragePartial); err != nil {
			return 0, err
		}
	}
	if err := os.Remove(path); err != nil {
		return 0, err
	}
	return len(old), nil
}

// markUnobservedPartial makes partial each day the old ledger never observed
// that now holds records.
func markUnobservedPartial(spend *spendstore.Store, unobserved map[string]bool) error {
	if len(unobserved) == 0 {
		return nil
	}
	sums, err := spend.SumDays(spendstore.HarnessClaude, "0000-01-01", "9999-12-31")
	if err != nil {
		return err
	}
	for _, s := range sums {
		if unobserved[s.Day] {
			if err := spend.SetCoverage(spendstore.HarnessClaude, s.Day, spendstore.CoveragePartial); err != nil {
				return err
			}
		}
	}
	return nil
}

// claudeSpendID turns a JSON ledger id "<request>|<message>" into the store's
// "<request>/<message>".
func claudeSpendID(id string) string {
	for i := range len(id) {
		if id[i] == '|' {
			return id[:i] + "/" + id[i+1:]
		}
	}
	return id
}

// fillClaude stores the responses of every transcript of the last
// spendBackfillDays days, one file
// at a time with its checkpoint, so a crash keeps the finished files.
func fillClaude(e Env, home string, spend *spendstore.Store, run *evidenceRun) (int, error) {
	c := ClaudeCollect{Dirs: e.Dirs, Roots: spendRoots(e), StateDir: e.StateDir, Now: time.Now(), run: run}
	c.Since = c.Now.AddDate(0, 0, -spendBackfillDays)
	files, err := changedClaudeFiles(c, home, spend)
	if err != nil {
		return 0, err
	}
	for i, f := range files {
		gaps, err := upsertClaudeFiles(c, home, spend, []changedClaudeFile{f})
		if err != nil {
			return i, err
		}
		// A day that lost a response's identity is partial; the checkpoint now
		// stored means no later tick reads this file again to flag it.
		for _, g := range gaps {
			if err := spend.SetCoverage(spendstore.HarnessClaude, g.Start.Format(tokenledger.DayLayout), spendstore.CoveragePartial); err != nil {
				return i, err
			}
		}
		if afterSpendFile != nil {
			if err := afterSpendFile(i + 1); err != nil {
				return i + 1, err
			}
		}
	}
	return len(files), nil
}

// fillCodex stores every Codex rollout with the groups the data of the
// projects names. FillCodex also sets the Codex day coverage.
func fillCodex(e Env, spend *spendstore.Store, run *evidenceRun) error {
	groups, projects := codexSpendEvidence(e.Dirs, spendRoots(e), run)
	return fillCodexRollouts(e.Dirs.CodexHome(), spend, time.Local, groups, projects)
}

// spendRoots are the projects of the ticket store that holds e.Root, so each
// response gets the group its own project says; e.Root alone when the store
// cannot be listed.
func spendRoots(e Env) []string {
	if dirs, err := tickets.ProjectDirs(filepath.Dir(e.Root)); err == nil && len(dirs) > 0 {
		return dirs
	}
	return []string{e.Root}
}
