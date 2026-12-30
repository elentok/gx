package check

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/brief/machine"
	"github.com/elentok/gx/check/checklock"
	"github.com/elentok/gx/git/history"
)

// Exit codes of a run.
const (
	ExitPass    = 0
	ExitFail    = 1
	ExitCantRun = 2 // invalid config, not a git repo, bad ref, bad flags
	ExitNone    = 3 // no applicable checks
)

// DefaultArgLimit is the most bytes one expanded command may have. It stays
// under the single-argument cap of `sh -c <cmd>` on Linux (128 KiB).
const DefaultArgLimit = 100_000

// tailLines is how many log lines a failing kind prints.
const tailLines = 20

// SkipGuardsFailed and SkipLintFailed are why a changed or since run skips
// test; guards win when both are red. The finish gate matches them in a record.
const (
	SkipGuardsFailed = "guards failed"
	SkipLintFailed   = "lint failed"
)

// Status is one kind's outcome.
type Status string

const (
	StatusPass Status = "pass"
	StatusFail Status = "fail"
	StatusSkip Status = "skip"
)

// Options configure a run.
type Options struct {
	Dir     string // any directory inside the repo or worktree
	DataDir string // logs go to <DataDir>/check/<run>/
	// StateDir holds the Go cache gate lock the Go step holds while it runs.
	StateDir string
	// Wait receives the line printed while a full run waits for the check lock;
	// nil prints none.
	Wait io.Writer
	// OnLockWait is called with true when the check lock is found held, and
	// with false and the waited time once it is taken; nil is ignored. It is
	// not called when no lock is taken.
	OnLockWait func(waiting bool, waited time.Duration)
	Mode       Mode
	Since      string   // the ref for ModeSince
	Kinds      []string // empty means all
	// TestsOnRedGuards runs test although guards or lint failed; the run still
	// fails.
	TestsOnRedGuards bool
	// ArgLimit overrides DefaultArgLimit; a test sets it small to force batches.
	ArgLimit int
	// ProjectChecks supplies the project.json fallback config. It is called only
	// when the repo has no checks of its own (see RepoChecks).
	ProjectChecks func() (json.RawMessage, error)
	// TicketStore is the ticket store's root, where a run record finds its
	// project and the trunk. Empty means no store.
	TicketStore string
	// ProjectFor names the project a run record is filed under; nil means
	// ProjectIn the TicketStore.
	ProjectFor func(dir string) string
	// Env is the environment every command a run starts gets, and the PATH
	// tools are looked up on. Empty means none, never the process env.
	Env []string
	// LoadAvg reads the 1-minute load average; nil means SystemLoad. Tests inject it.
	LoadAvg func() float64
	// Affected selects files as ModeSince does and lets the test kind fall back
	// to its full command (see fallbackReason).
	Affected bool
	// Auto marks the run as a --auto run; its record then counts as a baseline
	// for the next one.
	Auto bool
	// OnFull is called once, when the run is full (ModeFull, or an affected run
	// that fell back), before the exclusive lock. A non-empty return refuses the
	// run: Run returns it as an error.
	OnFull func() string
	// Progress receives the `affected:` line of an --affected run as soon as the
	// pick is known, before the first test step starts; nil prints none. The line
	// stays in the summary too.
	Progress io.Writer
}

// forKind is the runner a kind runs on: the full-file one for the test kind
// when a fallback applies, r otherwise.
func (r *runner) forKind(kind string) *runner {
	if kind == kindTest && r.fullRunner != nil {
		return r.fullRunner
	}
	return r
}

// shareTree gives the full-file runner the tree r recorded.
func (r *runner) shareTree() {
	if r.fullRunner != nil {
		r.fullRunner.treeID, r.fullRunner.treeErr = r.treeID, r.treeErr
	}
}

// KindResult is one kind's line of the result.
type KindResult struct {
	Kind     string
	Status   Status
	Duration time.Duration
	Reason   string   // why a kind was skipped
	Log      string   // set when the kind ran
	Tail     []string // last lines of the log, set when the kind failed
	// Report is what failed guards commands found; it is printed as it is, and
	// stands in for Failures and Tail.
	Report []string
	// Failures name the failing tests of a failing gx default as brief renders
	// them (`package.TestName`).
	Failures []string
	// Unfinished maps a failure's name to the note lines under it, such as its
	// started-and-never-finished tests, joined by newlines.
	Unfinished map[string]string
	// Causes are the first error lines of the failures; Render prints the
	// most common one when many tests fail.
	Causes []string
	// SlowTests name the tests that passed the kind's slow limit.
	SlowTests []string
	// Flaky names the tests that failed and then passed when re-run alone. They
	// are not failures: the record leaves them out of Failed.
	Flaky []string
	// Notes are lines printed under the kind: a skipped row of a gx default,
	// what format rewrote.
	Notes []string
	// Warnings are limits that were exceeded without failing the kind.
	Warnings []string
	// cmdFailed is set when the test kind's commands exited non-zero, before the
	// re-runs and limits change Status.
	cmdFailed bool
}

// Result is the outcome of a run.
type Result struct {
	Summary string // path of the summary file
	Kinds   []KindResult
	Exit    int
	// Warnings are the config keys this gx ignored, from a newer gx's config.
	Warnings []string
	// Affected is the `affected:` line of an --affected run; empty otherwise.
	Affected string
}

// Run selects files, runs the configured kinds and writes the logs and the
// summary. An error means gx could not run (exit 2).
func Run(opts Options) (Result, error) {
	root, err := repoRoot(opts.Dir)
	if err != nil {
		return Result{}, err
	}
	kinds := opts.Kinds
	if len(kinds) == 0 {
		kinds = Kinds
	}
	for _, k := range kinds {
		if !slices.Contains(Kinds, k) {
			return Result{}, fmt.Errorf("unknown kind %q (want %s)", k, strings.Join(Kinds, ", "))
		}
	}
	cfg, extra, err := loadParsed(root, opts.ProjectChecks)
	if err != nil {
		return Result{}, err
	}
	files, err := selectFiles(root, opts.Mode, opts.Since)
	if err != nil {
		return Result{}, err
	}
	// Only a run of the test kind locks: shared, or exclusive when it is full.
	// The lock is taken before started is read, so the wait is not part of any
	// duration.
	testRuns := slices.Contains(kinds, kindTest) && !cfg[kindTest].Off
	fallback, fallbackFile := "", ""
	if opts.Affected && testRuns {
		fallback, fallbackFile = fallbackReason(cfg[kindTest], root, files, opts.Env)
	}
	full := opts.Mode == ModeFull || fallback != ""
	if full && opts.OnFull != nil {
		if msg := opts.OnFull(); msg != "" {
			return Result{}, errors.New(msg)
		}
	}
	var lock *checklock.FullLock
	if testRuns && opts.StateDir != "" && !brief.Marked(opts.Env) {
		mode := checklock.LockShared
		if full {
			mode = checklock.LockExclusive
		}
		var onBusy func()
		if opts.OnLockWait != nil {
			onBusy = func() { opts.OnLockWait(true, 0) }
		}
		if lock, err = checklock.AcquireFullLockOnBusy(opts.StateDir, root, mode, opts.Wait, onBusy); err != nil {
			return Result{}, err
		}
		if opts.OnLockWait != nil {
			opts.OnLockWait(false, lock.Waited)
		}
		defer lock.Release()
	}
	started := time.Now()
	runID := started.UTC().Format("20060102T150405.000000000")
	if lock != nil {
		lock.SetRun(runID)
	}
	runDir := filepath.Join(opts.DataDir, "check", runID)
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		return Result{}, err
	}
	loadAvg, limit := opts.LoadAvg, opts.ArgLimit
	if loadAvg == nil {
		loadAvg = machine.SystemLoad
	}
	if limit <= 0 {
		limit = DefaultArgLimit
	}
	newRunner := func(files []string, mode Mode) *runner {
		return &runner{root: root, runDir: runDir, runID: runID, dataDir: opts.DataDir, stateDir: opts.StateDir, files: files, mode: mode, since: opts.Since, cfg: cfg, checksIn: extra.where, limit: limit, env: opts.Env, ticketStore: opts.TicketStore, installs: map[string]*installEntry{}, loadAvg: loadAvg}
	}
	r := newRunner(files, opts.Mode)
	r.affected = opts.Affected
	r.progress = opts.Progress
	if fallback != "" && opts.Progress != nil {
		fmt.Fprintln(opts.Progress, affectedSummary(testRuns, fallback, nil, nil))
	}
	r.fallback, r.fallbackFile = fallback, fallbackFile
	r.loadStart = r.loadAvg()
	if fallback != "" {
		all, err := selectFiles(root, ModeFull, "")
		if err != nil {
			return Result{}, err
		}
		r.fullRunner = newRunner(all, ModeFull)
	}
	runKind := func(k string) KindResult { return r.forKind(k).runKind(k) }

	// Kinds in Kinds order, whatever order --kind named them.
	var ordered []string
	for _, k := range Kinds {
		if slices.Contains(kinds, k) {
			ordered = append(ordered, k)
		}
	}
	results := make([]KindResult, len(ordered))
	var wg sync.WaitGroup
	for i, k := range ordered {
		if k == "format" {
			results[i] = r.runKind(k)
		}
	}
	// The tree after format ran is the one the other kinds check.
	if r.treeID, err = history.TreeID(root); err != nil {
		r.treeErr = err.Error()
	}
	r.shareTree()
	// Guards and lint take seconds and tests minutes, so an incremental run
	// finishes them before it spends time on tests.
	incremental := opts.Mode == ModeChanged || opts.Mode == ModeSince
	gate := func(k string) bool { return incremental && (k == kindGuards || k == kindLint) }
	for i, k := range ordered {
		if gate(k) {
			wg.Go(func() { results[i] = runKind(k) })
		}
	}
	wg.Wait()
	if !opts.TestsOnRedGuards {
		failed := func(kind string) bool {
			i := slices.Index(ordered, kind)
			return gate(kind) && i >= 0 && results[i].Status == StatusFail
		}
		switch {
		case failed(kindGuards):
			r.skipTests = SkipGuardsFailed
		case failed(kindLint):
			r.skipTests = SkipLintFailed
		}
		if r.fullRunner != nil {
			r.fullRunner.skipTests = r.skipTests
		}
	}
	for i, k := range ordered {
		if k != "format" && !gate(k) {
			wg.Go(func() { results[i] = runKind(k) })
		}
	}
	wg.Wait()
	// A --kind run asked for those kinds only.
	if len(opts.Kinds) == 0 {
		size, err := checkFileSize(root, runDir, extra, opts.Mode, files)
		if err != nil {
			return Result{}, err
		}
		if size != nil {
			results = append(results, *size)
		}
	}
	took := time.Since(started)
	// An edit made while the kinds ran means treeID no longer describes what
	// was checked, so record no tree rather than a misleading one.
	if r.treeErr == "" {
		if after, err := history.TreeID(root); err != nil {
			r.treeID, r.treeErr = "", err.Error()
		} else if after != r.treeID {
			r.treeID, r.treeErr = "", "tree changed during run"
		}
	}
	r.loadEnd = r.loadAvg()

	res := Result{Summary: filepath.Join(runDir, "summary.txt"), Kinds: results, Exit: exitCode(results), Warnings: extra.warnings}
	if opts.Affected {
		res.Affected = affectedSummary(testRuns, fallback, r.affectedPkgs, r.binaryRuns)
	}
	if err := os.WriteFile(res.Summary, []byte(res.Render()), 0o644); err != nil {
		return Result{}, err
	}
	projectFor := opts.ProjectFor
	if projectFor == nil {
		projectFor = func(dir string) string { return ProjectIn(opts.TicketStore, dir) }
	}
	if err := appendRecord(opts.DataDir, projectFor(root), r.newRecord(opts, started, took, res, lock), started); err != nil {
		return Result{}, err
	}
	return res, nil
}

func exitCode(results []KindResult) int {
	ran := false
	for _, k := range results {
		switch k.Status {
		case StatusFail:
			return ExitFail
		case StatusPass:
			ran = true
		}
	}
	if !ran {
		return ExitNone
	}
	return ExitPass
}

// childEnv is the environment of a command a kind starts: the caller's, plus
// the run (and kind) that `gx brief` tags its index lines with.
func (r *runner) childEnv(kind string) []string {
	env := append(slices.Clone(r.env), brief.EnvCheckRun+"="+r.runID)
	if kind != "" {
		env = append(env, brief.EnvCheckKind+"="+kind)
	}
	if hang := r.cfg[strings.TrimSuffix(kind, RerunKindSuffix)].Limits.Hang; strings.TrimSuffix(kind, RerunKindSuffix) == kindTest && hang > 0 {
		env = append(env, brief.EnvCheckHang+"="+hang.String())
	}
	return env
}

type runner struct {
	root, runDir, dataDir string
	stateDir              string
	runID, treeID         string
	treeErr               string // why treeID is empty; recorded so flake detection can say it skipped the run
	files                 []string
	mode                  Mode
	since                 string // the ref of a ModeSince run
	cfg                   Config
	checksIn              string // where the checks in force are, for messages
	limit                 int
	env                   []string
	ticketStore           string
	loadAvg               func() float64
	reruns                map[rerunKey]rerunResult
	loadStart, loadEnd    float64
	skipTests             string     // why test is skipped; set before the parallel kinds start
	affected              bool       // an --affected run: the test kind runs its affected command
	progress              io.Writer  // receives the affected pick before the tests run
	affectedPkgs          []string   // the packages (and vitest files) the affected default picked
	binaryRuns            [][]string // the binary-tests argv the Go affected default ran
	fallback              string     // why an --affected run ran the full test command
	fallbackFile          string     // the changed file behind fallback, when one is
	// fullRunner runs the test kind on every tracked file when a fallback applies;
	// nil otherwise. The other kinds stay on files.
	fullRunner *runner

	groupsOnce sync.Once
	grp        *groups

	installMu sync.Mutex // guards the installs map only, never an install itself
	installs  map[string]*installEntry
}

func (r *runner) runKind(kind string) KindResult {
	res := KindResult{Kind: kind}
	skip := func(reason string) KindResult {
		res.Status, res.Reason = StatusSkip, reason
		return res
	}
	c, ok := r.cfg[kind]
	if ok && c.Off {
		return skip("off")
	}
	cmd := c.Full
	if r.mode != ModeFull {
		if len(r.files) == 0 {
			return skip("no changed files")
		}
		cmd = c.Changed
		if r.affected && kind == kindTest {
			cmd = c.Affected
		}
	}
	if kind == kindTest && r.skipTests != "" {
		cmd := "gx check --tests-on-red-guards"
		if r.since != "" {
			cmd += " --since " + r.since
		}
		red := "guard"
		if r.skipTests == SkipLintFailed {
			red = "lint"
		}
		res.Notes = append(res.Notes, "tests were skipped because "+r.skipTests+"; fix the "+red+" first if the red is yours, otherwise run: "+cmd)
		return skip(r.skipTests)
	}
	useDefault := !ok || cmd == ""

	res.Log = filepath.Join(r.runDir, kind+".log")
	start := time.Now()
	res.Status = StatusPass
	logFile, err := os.Create(res.Log)
	if err != nil {
		res.Status, res.Tail = StatusFail, []string{err.Error()}
		return res
	}
	defer logFile.Close()
	var before map[string]string
	if kind == "format" {
		before = hashFiles(r.root, r.files)
	}
	if useDefault {
		r.runDefault(kind, logFile, &res)
		if res.Status == StatusSkip {
			logFile.Close()
			os.Remove(res.Log)
			res.Log = ""
			return res
		}
	} else {
		r.announceAffected(kind)
		for _, batch := range expandBatches(cmd, r.files, r.limit) {
			r.runShell(kind, batch, logFile, &res)
		}
	}
	if r.mode != ModeFull {
		for _, e := range c.Always {
			if e.appliesTo(r.files) {
				r.runShell(kind, e.Command, logFile, &res)
			}
		}
	}
	res.Duration = time.Since(start)
	if res.Status == StatusFail && len(res.Failures) == 0 && res.Report == nil {
		units := checkLogUnits(res.Log)
		for _, u := range units {
			res.Failures = append(res.Failures, u.String())
		}
		res.Unfinished = withUnfinished(nil, units)
	}
	if kind == kindTest {
		res.cmdFailed = res.Status == StatusFail
		// Sampled once, on first need, so that both steps judge a test the same
		// way although the re-runs change the load.
		high := sync.OnceValue(func() bool { return HighLoad(r.loadAvg()) })
		r.retryFailures(&res, c.Limits.Slow, high)
		r.enforceSlow(&res, c.Limits.Slow, high)
		if r.mode == ModeFull {
			r.enforceSuite(&res, c.Limits.Suite)
			r.enforceBudget(&res)
		}
	}
	if before != nil {
		r.afterFormat(before, &res)
	}
	if res.Status == StatusFail && len(res.Failures) == 0 && res.Tail == nil && res.Report == nil {
		n := tailLines
		if kind == "typecheck" {
			n = math.MaxInt // Render drops info lines, so the window must not
		}
		res.Tail = lastLines(res.Log, n)
	}
	return res
}

// runShell runs one configured command, appending its output to the kind's log,
// and fails the kind when it exits non-zero.
func (r *runner) runShell(kind, cmd string, logFile io.Writer, res *KindResult) {
	sh := exec.Command("sh", "-c", cmd)
	sh.Dir = r.root
	sh.Env = r.childEnv(kind)
	sh.Stdout, sh.Stderr = logFile, logFile
	var from int64
	if info, err := os.Stat(res.Log); err == nil {
		from = info.Size()
	}
	var mark brief.IndexMark
	if kind == kindGuards {
		mark = brief.MarkIndex(r.dataDir)
	}
	if err := sh.Run(); err != nil {
		res.Status = StatusFail
		if kind == kindGuards {
			r.reportGuard(res, mark, from)
		}
	}
}

// enforceSlow fails the kind when a test timed by a `gx brief` call of this run
// took longer than its tool's slow limit.
func (r *runner) enforceSlow(res *KindResult, slow SlowLimits, high func() bool) {
	if len(slow) == 0 {
		return
	}
	// Collected before the loop below: a re-run appends to the index.
	var lines []brief.IndexEntry
	err := brief.ScanIndex(r.dataDir, r.runID, func(l brief.IndexEntry) {
		if l.CheckRun == r.runID && l.CheckKind == res.Kind {
			lines = append(lines, l)
		}
	})
	if err != nil {
		return
	}
	var msgs []string
	for _, l := range lines {
		limit := slow[l.Tool]
		if limit <= 0 {
			continue
		}
		for name, ms := range l.TestDurations {
			d := time.Duration(ms) * time.Millisecond
			if d <= limit {
				continue
			}
			msg := fmt.Sprintf("slow test %s took %.2fs, over the %s limit", name, d.Seconds(), limit)
			if high() && r.rerun(l, name).underLimit(limit) {
				note := "machine under high load; under the time limit when re-run alone"
				if res.Status == StatusFail && slices.Contains(l.Failed, name) && !slices.Contains(res.Flaky, name) {
					note += "; the failure still counts"
				}
				res.Warnings = append(res.Warnings, msg+" ("+note+")")
				continue
			}
			res.SlowTests = append(res.SlowTests, name)
			msgs = append(msgs, msg)
		}
	}
	if len(msgs) == 0 {
		return
	}
	slices.Sort(msgs)
	slices.Sort(res.SlowTests)
	slices.Sort(res.Warnings)
	res.Status = StatusFail
	res.Tail = append(res.Tail, msgs...)
	appendToLog(res.Log, msgs)
}

// appendToLog adds lines to a kind's log. The log is only for reading later, so
// a failed write does not fail the check.
func appendToLog(log string, lines []string) {
	if f, err := os.OpenFile(log, os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		fmt.Fprintln(f, strings.Join(lines, "\n"))
		f.Close()
	}
}

// checkLogUnits lists the failing tests a shell-run kind's log names, so the
// summary names them instead of showing the log's last lines.
func checkLogUnits(log string) []brief.Unit {
	data, err := os.ReadFile(log)
	if err != nil || !brief.IsCheckLog(data) {
		return nil
	}
	units, _ := brief.CheckFailures(data)
	return units
}

// withUnfinished adds to m (nil allowed) the note lines of each failure that has
// some, under the failure's name.
func withUnfinished(m map[string]string, units []brief.Unit) map[string]string {
	for _, u := range units {
		if lines := u.NoteLines(); lines != nil {
			if m == nil {
				m = map[string]string{}
			}
			m[u.String()] = strings.Join(lines, "\n")
		}
	}
	return m
}

// RerunKindSuffix marks the index line of a slow test's re-run: same check run
// (so the soak skips it like the run's own lines), a kind no result reads.
const RerunKindSuffix = "-rerun"

// enforceSuite fails a passing full test run that took longer than limit. On a
// loaded machine it only warns.
func (r *runner) enforceSuite(res *KindResult, limit time.Duration) {
	if limit <= 0 || res.Status != StatusPass || res.Duration <= limit {
		return
	}
	msg := fmt.Sprintf("suite took %.2fs, over the %s limit", res.Duration.Seconds(), limit)
	if HighLoad(r.loadAvg()) {
		res.Warnings = append(res.Warnings, msg+" (machine under high load)")
		return
	}
	res.Status, res.Tail = StatusFail, []string{msg}
}

func lastLines(path string, n int) []string {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return tailOf(data, n)
}

// tailOf is the last n lines of data.
func tailOf(data []byte, n int) []string {
	lines := strings.Split(string(bytes.TrimRight(data, "\n")), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}
