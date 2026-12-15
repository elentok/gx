package migrations

import (
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/tokenledger"
)

// claudeResponsesOf shapes the reconciled responses of one project (and, for
// noProject, those no project owns) as stored responses.
func claudeResponsesOf(attr Attributions, project string, noProject bool, rec metrics.ClaudeReconciliation, existing map[string]tokenledger.Response) []tokenledger.Response {
	var out []tokenledger.Response
	for _, r := range rec.Responses {
		if r.Day == "" {
			continue
		}
		c := claudeContributions(attr, []metrics.SessionDay{claudeResponseDay(r)})[0]
		if c.Project != project && !(noProject && c.Project == "") {
			continue
		}
		id := r.RequestID + "|" + r.MessageID
		// A pruned, partial copy must not replace a more complete saved one.
		if old, ok := existing[id]; ok && old.Output > int64(r.Usage.OutputTokens) {
			continue
		}
		u := r.Usage
		out = append(out, tokenledger.Response{
			ID: id, Day: r.Day, Project: c.Project, Group: c.Group, Reason: string(c.Reason),
			Input: int64(u.InputTokens), CacheWrite: int64(u.CacheCreationInputTokens),
			CacheRead: int64(u.CacheReadInputTokens), Output: int64(u.OutputTokens), Dollars: r.CostUSD,
		})
	}
	return out
}

// incompleteGaps turns the days that lost a response into whole-day gaps.
func incompleteGaps(rec metrics.ClaudeReconciliation) ([]tokenledger.Interval, error) {
	var gaps []tokenledger.Interval
	for _, d := range rec.Coverage.IncompleteDays {
		start, err := time.ParseInLocation(tokenledger.DayLayout, d, time.Local)
		if err != nil {
			return nil, err
		}
		gaps = append(gaps, tokenledger.Interval{Start: start, End: start.AddDate(0, 0, 1)})
	}
	return gaps, nil
}

// ClaudeCollectedKey is the checkpoint holding the end of the last interval
// the collector observed.
const ClaudeCollectedKey = "collected-at"

// ClaudeCollect is one collection tick.
type ClaudeCollect struct {
	Dirs     config.Dirs
	Roots    []string // ticket-store project roots
	StateDir string
	Now      time.Time
	// Interval is the poll cadence. A checkpoint older than three intervals
	// means the collector was not running: that span is a gap.
	Interval time.Duration
	// Full reads every transcript whatever its checkpoint: the recovery scan at
	// start. Without it only a transcript whose size or mtime changed is read.
	Full bool
	// Unchanged says the caller found no transcript changed since its last
	// successful tick: no walk, no spend store, only the observed interval is
	// extended. A tick that crosses a local day still mirrors coverage.
	Unchanged bool
	// Since, when set, skips transcripts last modified before it: the backfill
	// reads only recent history.
	Since time.Time
	// attrs, when set, is shared by every upsertClaudeFiles call of one run, so
	// a backfill that stores files one at a time builds the attribution once.
	attrs *attributionCache
}

// attributionCache builds the attribution of every project at most once.
type attributionCache struct {
	built bool
	attrs []Attributions
}

func (a *attributionCache) get(c ClaudeCollect) []Attributions {
	if a.built {
		return a.attrs
	}
	for _, root := range c.Roots {
		if _, err := config.ReadProjectFile(root); err != nil {
			continue
		}
		attr, err := Attribute(c.Dirs, root)
		if err != nil {
			// Another project's broken tickets must not fail this project's run.
			continue
		}
		a.attrs = append(a.attrs, attr)
	}
	a.built = true
	return a.attrs
}

// ClaudeCollectResult reports what one tick did.
type ClaudeCollectResult struct {
	// FilesRead is how many transcripts were read.
	FilesRead int
}

// CollectClaude writes the responses of every changed transcript to the spend
// store, with the same reconciliation and attribution as the backfill. A record
// keeps the group it got at first sight of its session; the store merges copies
// of one response to the earliest time and the larger output. Coverage still
// goes to the corrected JSON store: the span since the checkpoint is observed
// when it is within three intervals and a gap otherwise, and the gap stays until
// a later observation covers it.
func CollectClaude(c ClaudeCollect) (ClaudeCollectResult, error) {
	var res ClaudeCollectResult
	store := tokenledger.OpenClaude(c.StateDir)
	home, err := c.Dirs.Home()
	if err != nil {
		return res, err
	}
	cm := tokenledger.ClaudeCommit{Store: home, Progress: map[string]string{ClaudeCollectedKey: c.Now.Format(time.RFC3339Nano)}}
	last, ok, err := store.Progress(ClaudeCollectedKey)
	if err != nil {
		return res, err
	}
	if t, perr := time.Parse(time.RFC3339Nano, last); ok && perr == nil && c.Now.After(t) {
		span := tokenledger.Interval{Start: t, End: c.Now}
		if c.Now.Sub(t) <= 3*c.Interval {
			cm.Observed = []tokenledger.Interval{span}
		} else {
			cm.Gaps = []tokenledger.Interval{span}
		}
	}
	if c.Unchanged && !c.Full && ok && len(cm.Gaps) == 0 && sameLocalDay(last, c.Now) {
		return res, store.Commit(cm)
	}
	spend, err := spendstore.Open(filepath.Join(c.StateDir, spendstore.FileName))
	if err != nil {
		return res, err
	}
	defer spend.Close()
	gaps, n, err := collectClaudeFiles(c, home, spend)
	if err != nil {
		return res, err
	}
	res.FilesRead = n
	cm.Gaps = append(cm.Gaps, gaps...)
	if err := store.Commit(cm); err != nil {
		return res, err
	}
	return res, mirrorCoverage(store, home, spend, append(append([]tokenledger.Interval{}, cm.Observed...), cm.Gaps...))
}

// sameLocalDay reports whether the RFC 3339 stamp last falls on the local day of now.
func sameLocalDay(last string, now time.Time) bool {
	t, err := time.Parse(time.RFC3339Nano, last)
	return err == nil && t.In(time.Local).Format(tokenledger.DayLayout) == now.In(time.Local).Format(tokenledger.DayLayout)
}

// mirrorCoverage copies the JSON ledger's coverage of the days the spans touch
// into the spend store, which the Stats read uses.
func mirrorCoverage(store *tokenledger.ClaudeLedger, home string, spend *spendstore.Store, spans []tokenledger.Interval) error {
	for _, sp := range spans {
		from := sp.Start.In(time.Local).Format(tokenledger.DayLayout)
		to := sp.End.In(time.Local).Format(tokenledger.DayLayout)
		days, err := store.Range(home, from, to, time.Local)
		if err != nil {
			return err
		}
		for _, d := range days {
			// The JSON ledger holds only what the collector saw since the import,
			// so its "unavailable" must not overwrite a day the import stored.
			if d.Coverage == tokenledger.CoverageUnavailable {
				continue
			}
			if err := spend.SetCoverage(spendstore.HarnessClaude, d.Day, d.Coverage); err != nil {
				return err
			}
		}
	}
	return nil
}

// changedClaudeFile is a transcript to read and the checkpoint to store once
// its responses are written. The checkpoint comes from the stat taken before
// the read, so an append during the read is read again next tick.
type changedClaudeFile struct {
	path     string
	progress spendstore.FileProgress
}

func changedClaudeFiles(c ClaudeCollect, home string, spend *spendstore.Store) ([]changedClaudeFile, error) {
	var out []changedClaudeFile
	var known map[string]spendstore.FileProgress
	if !c.Full {
		var err error
		if known, err = spend.Progresses(); err != nil {
			return nil, err
		}
	}
	err := filepath.WalkDir(filepath.Join(home, ".claude", "projects"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".jsonl") {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return nil
		}
		if !c.Since.IsZero() && fi.ModTime().Before(c.Since) {
			return nil
		}
		cur := spendstore.FileProgress{Size: fi.Size(), ModTime: fi.ModTime()}
		if old, ok := known[path]; ok && old.Size == cur.Size && old.ModTime.Equal(cur.ModTime) {
			return nil
		}
		out = append(out, changedClaudeFile{path, cur})
		return nil
	})
	return out, err
}

// collectClaudeFiles reads the changed transcripts, upserts their responses
// and returns the incomplete-day gaps they showed and the files read.
func collectClaudeFiles(c ClaudeCollect, home string, spend *spendstore.Store) ([]tokenledger.Interval, int, error) {
	files, err := changedClaudeFiles(c, home, spend)
	if err != nil || len(files) == 0 {
		return nil, 0, err
	}
	gaps, err := upsertClaudeFiles(c, home, spend, files)
	return gaps, len(files), err
}

// upsertClaudeFiles stores the responses of files, then their checkpoints.
func upsertClaudeFiles(c ClaudeCollect, home string, spend *spendstore.Store, files []changedClaudeFile) ([]tokenledger.Interval, error) {
	var obs []metrics.ClaudeObservation
	for _, f := range files {
		o, err := metrics.ClaudeFileObservations(home, f.path)
		if err != nil {
			return nil, err
		}
		obs = append(obs, o...)
	}
	rec := metrics.ReconcileClaudeResponses(obs, time.Local)
	// Attribution globs every transcript per project, so it is built only when
	// a response belongs to a session the store has not grouped yet.
	cache := c.attrs
	if cache == nil {
		cache = &attributionCache{}
	}
	attrsOf := func() ([]Attributions, error) { return cache.get(c), nil }
	for _, r := range rec.Responses {
		if r.Day == "" {
			continue
		}
		root := ""
		if r.Lineage() == metrics.LineageRoot {
			root = r.Roots[0]
		}
		group, project, reason, err := claudeGroupOf(spend, attrsOf, r, root)
		if err != nil {
			return nil, err
		}
		u := r.Usage
		err = spend.Upsert(spendstore.Record{
			ID: r.RequestID + "/" + r.MessageID, Harness: spendstore.HarnessClaude,
			At: r.At, Day: r.Day, Root: root, Project: project, Group: group, Reason: reason, Model: "",
			Input: int64(u.InputTokens), Output: int64(u.OutputTokens),
			CacheRead: int64(u.CacheReadInputTokens), CacheWrite: int64(u.CacheCreationInputTokens),
			Dollars: r.CostUSD,
		})
		if err != nil {
			return nil, err
		}
	}
	for _, f := range files {
		if err := spend.SetProgress(f.path, f.progress); err != nil {
			return nil, err
		}
	}
	return incompleteGaps(rec)
}

// claudeGroupOf is the group, project and Other reason of a response: what the
// store already holds for its session, else what the project data says now.
func claudeGroupOf(spend *spendstore.Store, attrsOf func() ([]Attributions, error), r metrics.ClaudeResponse, root string) (string, string, string, error) {
	if root != "" {
		g, p, ok, err := spend.RootGroup(root)
		if err != nil || ok {
			if err != nil {
				return "", "", "", err
			}
			reason, err := spend.RootReason(root)
			return g, p, reason, err
		}
	}
	day := []metrics.SessionDay{claudeResponseDay(r)}
	attrs, err := attrsOf()
	if err != nil {
		return "", "", "", err
	}
	if len(attrs) == 0 {
		c := claudeContributions(Attributions{}, day)[0]
		return c.Group, c.Project, string(c.Reason), nil
	}
	// A project that only knows the session as Other must not hide the project
	// whose ticket owns it.
	first := claudeContributions(attrs[0], day)[0]
	named := first
	for _, a := range attrs {
		c := claudeContributions(a, day)[0]
		if c.Project != "" && c.Group != tokenledger.GroupOther {
			return c.Group, c.Project, string(c.Reason), nil
		}
		if named.Project == "" && c.Project != "" {
			named = c
		}
	}
	return named.Group, named.Project, string(named.Reason), nil
}
