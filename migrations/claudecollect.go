package migrations

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/designstats"
	"github.com/elentok/gx/migrations/attrsig"
	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/rootgroup"
	"github.com/elentok/gx/spendcollect"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/tickets/schema"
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
	// OnDesignScan is a test hook called with the root of each Design scanned
	// for Claim check and Spec grilling evidence.
	OnDesignScan func(root string)
	// OnSliceRewrite is a test hook called with each session id whose stored
	// records the Slice step rewrite looks at.
	OnSliceRewrite func(session string)
	// OnRead is a test hook called with each transcript read and the byte
	// offset the read started at.
	OnRead func(path string, from int64)
	// Cache, when set, keeps the evidence across collections.
	Cache *EvidenceCache
	// Designs, when set, keeps the parsed Design transcripts across collections.
	Designs *designstats.Cache
	// run is shared by every step of one run, so a backfill that stores files
	// one at a time reads the ticket stores and builds the attribution once.
	// upsertClaudeFiles needs it set; see withCaches.
	run *evidenceRun
}

// EvidenceCache keeps the attribution entries and the Slice tickets of the
// ticket stores across collections, until attrsig says an input changed. The
// transcript list and each session's classification are never kept: a new
// session missing from a stale list would be stored as Other for good. One
// goroutine at a time uses it.
type EvidenceCache struct {
	// OnBuild is a test hook called with each build: "attribution" or "slices".
	OnBuild func(kind string)

	signer  attrsig.Signer
	sig     string
	entries []map[string]*attrEntry // one per project; nil until built
	retry   bool

	// The Slice read: the tickets, the step key of each of their session ids,
	// and why the read failed.
	tks       []sliceTicket
	steps     map[string]string // nil until built
	slicesErr error
}

// Refresh drops what was built from inputs that have changed since, and
// returns the signature of the current ones. It comes before a build, so a
// change during one is seen next time.
func (e *EvidenceCache) Refresh(dirs config.Dirs, roots []string) string {
	sig := e.signer.Sign(dirs, roots)
	if sig != e.sig || e.retry {
		e.sig, e.entries, e.retry = sig, nil, false
		e.tks, e.steps, e.slicesErr = nil, nil, nil
	}
	return sig
}

// built notes a build. A broken file is signed, so what failed on it is kept;
// a failed read is not, so that build is made again.
func (e *EvidenceCache) built(kind string, err error) {
	_, unread := errors.AsType[*fs.PathError](err)
	e.retry = e.retry || unread
	if e.OnBuild != nil {
		e.OnBuild(kind)
	}
}

func (e *EvidenceCache) attribution(c ClaudeCollect) []map[string]*attrEntry {
	if e.entries != nil {
		return e.entries
	}
	e.entries = []map[string]*attrEntry{}
	var errs []error
	for _, root := range c.Roots {
		if _, err := config.ReadProjectFile(root); err != nil {
			continue
		}
		entries, err := attributionEntries(c.Dirs, root)
		if err != nil {
			// Another project's broken tickets must not fail this project's run.
			errs = append(errs, err)
			continue
		}
		e.entries = append(e.entries, entries)
	}
	e.built("attribution", errors.Join(errs...))
	return e.entries
}

// evidenceRun is one collection's view of an EvidenceCache: the inputs are
// checked once, at the first read, which follows the transcript reads.
type evidenceRun struct {
	cache   *EvidenceCache
	current bool
	// attrs is the attribution of every project, the same for the whole run.
	attrs []Attributions
	built bool // attrs is built
}

// newEvidenceRun reads through cache; nil gives the run a cache of its own.
func newEvidenceRun(cache *EvidenceCache) *evidenceRun {
	if cache == nil {
		return &evidenceRun{cache: &EvidenceCache{}, current: true}
	}
	return &evidenceRun{cache: cache}
}

func (r *evidenceRun) of(c ClaudeCollect) *EvidenceCache {
	if !r.current {
		r.cache.Refresh(c.Dirs, c.Roots)
		r.current = true
	}
	return r.cache
}

func (r *evidenceRun) attributions(c ClaudeCollect) []Attributions {
	if r.built {
		return r.attrs
	}
	projects := r.of(c).attribution(c)
	home, err := c.Dirs.Home()
	if err != nil {
		return nil
	}
	// One glob serves every project.
	roots, err := claudeRoots(home)
	if err != nil {
		return nil
	}
	for _, entries := range projects {
		r.attrs = append(r.attrs, newAttributions(entries, home, roots))
	}
	r.built = true
	return r.attrs
}

// withCaches returns c with its run created, unless it has one.
func (c ClaudeCollect) withCaches() ClaudeCollect {
	if c.run == nil {
		c.run = newEvidenceRun(c.Cache)
	}
	return c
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
	c = c.withCaches()
	gaps, n, err := collectClaudeFiles(c, home, spend)
	if err != nil {
		return res, err
	}
	if err := restepSlices(c, spend); err != nil {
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
// its responses are written. Size and mtime come from the stat taken before
// the read, so an append during the read is seen next tick. The offset is where
// to read from, and after the read where the next one starts.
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
		if old, ok := known[path]; ok {
			if old.Size == cur.Size && old.ModTime.Equal(cur.ModTime) {
				return nil
			}
			cur.Offset = old.Offset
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
	var roots []string
	for i := range files {
		f := &files[i]
		o, read, err := metrics.ClaudeFileObservationsFrom(home, f.path, f.progress.Offset)
		if err != nil {
			return nil, err
		}
		obs = append(obs, o...)
		f.progress.Offset = read.To
		if c.OnRead != nil {
			c.OnRead(f.path, read.From)
		}
		if root, _, ok := metrics.ClaudeFileRoot(home, f.path); ok {
			roots = append(roots, root)
		}
	}
	rec := metrics.ReconcileClaudeResponses(obs, time.Local)
	// Attribution globs every transcript per project, so it is built only when
	// a response belongs to a session the store has not grouped yet.
	attrsOf := func() ([]Attributions, error) { return c.run.attributions(c), nil }
	if err := promoteOtherRoots(spend, attrsOf, roots); err != nil {
		return nil, err
	}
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
		step, err := stepOfResponse(c, spend, r, group)
		if err != nil {
			return nil, err
		}
		u := r.Usage
		err = spend.Upsert(spendstore.Record{
			ID: r.RequestID + "/" + r.MessageID, Harness: spendstore.HarnessClaude,
			At: r.At, Day: r.Day, Root: root, Project: project, Group: group, Reason: reason, Model: u.Model, Step: step,
			Subagent: subagentOf(home, r.Sources),
			Input:    int64(u.InputTokens), Output: int64(u.OutputTokens),
			CacheRead: int64(u.CacheReadInputTokens), CacheWrite: int64(u.CacheCreationInputTokens),
			Dollars: r.CostUSD,
		})
		if err != nil {
			return nil, err
		}
	}
	if err := restepDesigns(c, spend, files); err != nil {
		return nil, err
	}
	for _, f := range files {
		if err := spend.SetProgress(f.path, f.progress); err != nil {
			return nil, err
		}
	}
	return incompleteGaps(rec)
}

// subagentOf says whether only subagent transcripts held a response in this
// read. spendstore keeps an earlier no.
func subagentOf(home string, sources []string) string {
	for _, src := range sources {
		if _, child, ok := metrics.ClaudeFileRoot(home, src); ok && !child {
			return spendstore.SubagentNo
		}
	}
	return spendstore.SubagentYes
}

// stepOfResponse is the Design step or the Slice step of a response. A subagent
// response has its parent session's root, so it takes the parent's step.
func stepOfResponse(c ClaudeCollect, spend *spendstore.Store, r metrics.ClaudeResponse, group string) (string, error) {
	if len(r.Roots) == 0 {
		return spendstore.StepNone, nil
	}
	if group == tokenledger.GroupDesign {
		return spendcollect.DesignStepAt(spend, r.Roots[0], r.At)
	}
	_, steps, err := c.run.sliceTickets(c)
	if err != nil {
		return "", err
	}
	return steps[r.Roots[0]], nil
}

// restepDesigns moves stored Design records into the Claim check or Spec
// grilling their transcripts show. Only a Design with a grown transcript is
// scanned, and one reported at branch or done only when a spec writer run grew:
// the last run is the last evidence that can still appear.
func restepDesigns(c ClaudeCollect, spend *spendstore.Store, files []changedClaudeFile) error {
	grown := map[string]bool{} // main transcript path -> a spec writer run grew
	for _, f := range files {
		main, sub := f.path, false
		if dir := filepath.Dir(f.path); filepath.Base(dir) == "subagents" {
			main, sub = filepath.Dir(dir)+".jsonl", true
		}
		grown[main] = grown[main] || sub && designstats.IsSpecAgent(f.path)
	}
	for main, specGrew := range grown {
		root := strings.TrimSuffix(filepath.Base(main), ".jsonl")
		group, _, ok, err := spend.RootGroup(root)
		if err != nil {
			return err
		}
		if !ok || group != tokenledger.GroupDesign {
			continue
		}
		settled, err := spendcollect.DesignSettled(spend, root, c.Now)
		if err != nil {
			return err
		}
		if settled && !specGrew {
			continue
		}
		if c.OnDesignScan != nil {
			c.OnDesignScan(root)
		}
		if err := restepDesign(c.Designs, spend, main, root); err != nil {
			return err
		}
	}
	return nil
}

func restepDesign(cache *designstats.Cache, spend *spendstore.Store, main, root string) error {
	steps, err := cache.SessionSteps(main)
	if err != nil {
		return err
	}
	return spend.SetRootSteps(root, false, func(r spendstore.RootRecord) string {
		switch {
		case steps.ClaimResponses[r.ID]:
			return schema.KeyClaimCheck
		case steps.GrillAt(r.At):
			return schema.KeySpecGrilling
		}
		return ""
	})
}

// promoteOtherRoots moves a stored Other root to the group an exact launch now
// names. Opening evidence and groups from other sources never move a root. The
// attribution is built only when one of roots is stored as Other. The roots are
// those of the changed files, not of the responses read: the appended lines may
// hold none.
func promoteOtherRoots(spend *spendstore.Store, attrsOf func() ([]Attributions, error), roots []string) error {
	done := map[string]bool{}
	for _, root := range roots {
		if done[root] {
			continue
		}
		done[root] = true
		g, _, ok, err := spend.RootGroup(root)
		if err != nil {
			return err
		}
		if !ok || g != tokenledger.GroupOther {
			continue
		}
		attrs, err := attrsOf()
		if err != nil {
			return err
		}
		// A project that only knows the session as Other must not hide the project
		// whose launch names it.
		for _, a := range attrs {
			// Without a launch, Of would read the transcript's opening for nothing.
			if !a.launches(root) {
				continue
			}
			at := a.Of(root)
			if at.Source == rootgroup.SourceLaunch && at.Group != tokenledger.GroupOther {
				if _, err := spend.RewriteGroup(root, at.Group); err != nil {
					return err
				}
				break
			}
		}
	}
	return nil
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
