// Package brief runs a developer tool (go test, ...) and prints a short
// report instead of its full output. A Tool builds the command line and
// parses the output; this core owns the log, the index, exit codes and the
// final line.
package brief

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/brief/childproc"
	"github.com/elentok/gx/brief/machine"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/gocachegate"
)

// Exit codes of a brief run.
const (
	ExitPass    = 0
	ExitFail    = 1
	ExitCantRun = 2
)

// Tool is one wrapped command.
type Tool interface {
	Name() string
	// Plan finds the executable and builds its arguments for the caller's
	// args. env is the environment the run uses: executables are looked up on
	// its PATH, and children start with it. An error exits 2.
	Plan(env []string, dir string, args []string) (Invocation, error)
	// Parse reads the raw output of a run that exited with the given code.
	Parse(out []byte, exit int) Outcome
	// RerunArgs returns the caller's args changed to run only the failing
	// tests, or nil when the failures cannot be re-run on their own.
	RerunArgs(args []string, failures []Unit) []string
	// NarrowArgs returns the caller's args changed to run only the named test
	// (without its package), or nil when the tool cannot narrow to one test.
	NarrowArgs(args []string, test string) []string
	// SplitTestName splits a test's index name (a key of Outcome.TestDurations)
	// into its location and test name; the test is empty when the tool does
	// not name tests that way.
	SplitTestName(name string) (loc, test string)
}

// tools lists the wrapped tools by name.
var tools = map[string]Tool{}

func init() {
	for _, t := range []Tool{GoTest{}, GoBuild{}, GoVet{}, Vitest{}, Tsc{}, Biome{}, Playwright{}, WebBuild{}} {
		tools[t.Name()] = t
	}
}

// ToolNames lists the wrapped tools' subcommand names, sorted.
func ToolNames() []string { return slices.Sorted(maps.Keys(tools)) }

// ToolByName finds a wrapped tool by its subcommand name.
func ToolByName(name string) (Tool, bool) {
	t, ok := tools[name]
	return t, ok
}

// splitByRe splits name with a two-group regexp; no match gives an empty test.
func splitByRe(re *regexp.Regexp, name string) (loc, test string) {
	if m := re.FindStringSubmatch(name); m != nil {
		return m[1], m[2]
	}
	return "", ""
}

// noSplit is for the tools that report no per-test names.
func noSplit(string) (string, string) { return "", "" }

// Invocation is the command a tool plans to run.
type Invocation struct {
	Bin  string
	Argv []string
	// Note is printed before the result when not empty.
	Note string
	// Env holds KEY=VALUE defaults added to the child's environment. A
	// variable the caller's environment already sets keeps the caller's value.
	Env []string
	// ReportFile is a file the run writes besides its output. After the run a
	// tool that is a ReportReader reads it for test durations; the file is
	// then removed.
	ReportFile string
	// Dir is the child's working directory when the tool chose one other than
	// the directory it was planned for; empty keeps that directory.
	Dir string
}

// ExitReader is a Tool whose parsed report can change the exit code of its
// process. Tools without it keep the process's own exit code.
type ExitReader interface {
	ExitFromOutcome(exit int, o Outcome) int
}

// FreshRunner is a Tool that can be told to skip its own result cache, so each
// run of `--repeat` really executes.
type FreshRunner interface {
	FreshArgs(args []string) []string
}

// ReportReader is a Tool that times its tests from Invocation.ReportFile.
type ReportReader interface {
	ReadReport(path string) (durations map[string]int64, runs map[string]int)
}

// ContextReader is a Tool that also reads a page snapshot for each failing
// test from Invocation.ReportFile.
type ContextReader interface {
	ReadContexts(path string) map[string]string
	// ReadRefs maps a failing test to where to look: its source line and the
	// path of its error-context.md.
	ReadRefs(path string) map[string]FailureRef
}

// FailureRef locates a failing test: Line is "file:line" of the flow, Context
// the path of its error-context.md, set only when the test has exactly one.
// Paths lists every error-context.md the test's results have.
type FailureRef struct {
	Line, Context string
	Paths         []string
}

// Outcome is what a tool found in the output of one run.
type Outcome struct {
	// Units counts what ran (tests, files, ...). Zero means nothing ran.
	Units int
	// Summary is the noun phrase for a pass, such as "12 tests in 3 packages".
	Summary string
	// Failures are the failure units of a failing run, grouped by location.
	Failures []Unit
	// Tests names the tests that ran, passed and failed, as `location.name`. A
	// tool that cannot list the passing ones names the failing ones only.
	Tests []string
	// TestDurations maps a test name (as in Tests) to its duration in
	// milliseconds. A tool that does not time its tests leaves it nil.
	TestDurations map[string]int64
	// TestRuns maps a test name to how many results its duration is the longest
	// of. Only a ReportReader fills it.
	TestRuns map[string]int
	// Contexts maps a failing test name (as in Tests) to its page snapshot, when
	// the test has exactly one. Each snapshot is also keyed by its file path.
	Contexts map[string]string
	// Refs maps a failing test name (as in Tests) to its source line and
	// error-context.md path.
	Refs map[string]FailureRef
	// Listing holds one line per test of a list-only run. It is printed in
	// place of "no tests ran".
	Listing []string
	// Unhandled describes errors outside any test (vitest's unhandled errors)
	// that fail a run whose tests all passed: a count line, then the first
	// message and frame. Empty when there are none.
	Unhandled string
	// Skipped counts the tests that skipped themselves; Units leaves them out.
	Skipped int
	// TimedOut names the packages that hit their time limit, such as
	// "pkg timed out after 1m0s". Empty when none did.
	TimedOut string
	// OtherFailures counts the Failures that no timeout explains.
	OtherFailures int
	// LogPath is the run's log file; empty when none was created.
	LogPath string
	// Err is why the run could not execute, or under --against why it gives no
	// verdict (both exit 2); empty otherwise.
	Err string
	// Logs holds what each test printed besides its error messages, one unit per
	// test. Only go test fills it, and only a -v report prints it.
	Logs []Unit
}

// Options configure one run.
type Options struct {
	Dir     string // working directory of the tool
	CDir    string // the -C value as the caller gave it, for the re-run line
	Args    []string
	DataDir string // gx data dir; logs and the index live under it
	Out     io.Writer
	// Env is the child's whole environment; empty means none, never the
	// process's.
	Env []string
	// CheckRun and CheckKind tag the index line with the `gx check` run (and
	// the kind of it) that started this one.
	CheckRun  string
	CheckKind string
	// StateDir holds the Go cache gate lock. Go tools hold it shared while the
	// child runs; empty means no gate.
	StateDir string
	// Attempt is the number of this try on this tree; zero means compute it
	// from the index.
	Attempt int
	// Sample reads the machine load and process count; nil means
	// machine.SystemSample.
	Sample machine.SampleFunc
	// BaseRef is the --base or --against ref of a run in a base checkout, empty
	// otherwise.
	BaseRef string
	// Against says that the checkout holds the caller's changed tests
	// (--against), so a test it lacks is not one the base is too old for.
	Against bool
	// Stop, once closed, interrupts the running child and its process group and
	// starts no further run; nil never does.
	Stop <-chan struct{}
}

// EnvCheckRun and EnvCheckKind carry a `gx check` run and kind to its children.
const (
	EnvCheckRun  = "GX_CHECK_RUN"
	EnvCheckKind = "GX_CHECK_KIND"
	// EnvCheckHang is the hang limit as a Go duration. `gx brief go-test` kills
	// the run when a test runs longer; unset means nothing is watched.
	EnvCheckHang = "GX_CHECK_HANG"
	// EnvKeepReport set to 1 keeps the report of a failing run next to its
	// log as <log stem>.json. Off by default to spare the data dir.
	EnvKeepReport = "GX_BRIEF_KEEP_REPORT"
	// EnvArtifactPrefix is the run's log path without ".log". A Go test keeps
	// a file of a failure under that prefix, so the sweep removes it with the
	// log.
	EnvArtifactPrefix = "GX_BRIEF_ARTIFACT_PREFIX"
)

// IndexEntry is one line of index.jsonl.
type IndexEntry = indexEntry

type indexEntry struct {
	Time       string   `json:"time"`
	Tool       string   `json:"tool"`
	Args       []string `json:"args"`
	Dir        string   `json:"dir"`
	Exit       int      `json:"exit"`
	Units      int      `json:"units"`
	DurationMS int64    `json:"duration_ms"`
	Log        string   `json:"log"`
	Tests      []string `json:"tests"`
	Failed     []string `json:"failed,omitempty"`
	Branch     string   `json:"branch,omitempty"`
	TreeID     string   `json:"tree_id,omitempty"`
	CheckRun   string   `json:"check_run,omitempty"`
	CheckKind  string   `json:"check_kind,omitempty"`
	// Attempt is the try number on this tree; old lines lack it (read as 1).
	Attempt    int     `json:"attempt,omitempty"`
	Signature  string  `json:"signature,omitempty"`
	LoadStart  float64 `json:"load_start"`
	LoadEnd    float64 `json:"load_end"`
	ProcsStart int     `json:"procs_start"`
	ProcsEnd   int     `json:"procs_end"`
	Origin     string  `json:"origin,omitempty"`
	// CDir, BaseArgs and BaseDir let `gx brief failures` print the run's own
	// re-run line. BaseDir is the symlink-resolved base checkout, recorded here
	// because the checkout is gone when it is read. Old lines lack all three.
	CDir     string   `json:"c_dir,omitempty"`
	BaseArgs []string `json:"base_args,omitempty"`
	BaseDir  string   `json:"base_dir,omitempty"`
	// TestDurations is in milliseconds, keyed like Tests. Old lines lack it.
	TestDurations map[string]int64 `json:"test_durations,omitempty"`
	// testRuns is renamed with TestDurations and stays out of the index.
	testRuns map[string]int
}

// unhandledTestName is the failed entry of a vitest run that exits non-zero
// with every test green.
const unhandledTestName = "vitest unhandled errors"

// StableName is the index name of a test: the same on every run and in every
// worktree. A vitest name loses the run directory from its file path, a
// playwright name loses the `e2e/` prefix, and any name loses the trailing
// ` ───` rule the line reporter prints. Every index field that names a test
// goes through it.
func StableName(tool, dir, name string) string {
	name = strings.TrimRight(name, " ")
	name = strings.TrimRight(name, "─")
	name = strings.TrimRight(name, " ")
	switch tool {
	case "vitest":
		if dir != "" {
			name = strings.TrimPrefix(name, strings.TrimSuffix(dir, "/")+"/")
		}
	case "playwright":
		name = strings.TrimPrefix(name, "e2e/")
	}
	return name
}

// nameTests rewrites Tests, Failed and the keys of TestDurations and testRuns
// with StableName.
func (e *indexEntry) nameTests(tool, dir string) {
	rename := func(names []string) []string {
		for i, n := range names {
			names[i] = StableName(tool, dir, n)
		}
		return names
	}
	rename(e.Tests)
	rename(e.Failed)
	if e.TestDurations != nil {
		named := make(map[string]int64, len(e.TestDurations))
		for n, ms := range e.TestDurations {
			key := StableName(tool, dir, n)
			named[key] = max(named[key], ms)
		}
		e.TestDurations = named
	}
	if e.testRuns != nil {
		named := make(map[string]int, len(e.testRuns))
		for n, runs := range e.testRuns {
			named[StableName(tool, dir, n)] += runs
		}
		e.testRuns = named
	}
}

// ReadIndex returns the lines of the index under dataDir, oldest first. A
// missing index is empty; a line that does not decode is skipped.
func ReadIndex(dataDir string) ([]IndexEntry, error) {
	data, err := os.ReadFile(filepath.Join(dataDir, "brief", indexName))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return parseIndex(data), nil
}

func parseIndex(data []byte) []IndexEntry {
	var entries []IndexEntry
	for line := range bytes.Lines(data) {
		var e IndexEntry
		if json.Unmarshal(line, &e) == nil {
			entries = append(entries, e)
		}
	}
	return entries
}

// Run executes the tool and prints its report to o.Out. It returns the exit
// code for the process.
func Run(tool Tool, o Options) int {
	exit, _ := RunOutcome(tool, o)
	return exit
}

// RunOutcome is Run that also returns what the tool found, for callers that
// name the failures themselves. When the run could not execute (exit 2) the
// Outcome holds only Err and LogPath.
func RunOutcome(tool Tool, o Options) (int, Outcome) {
	var logPath string
	fail := func(msg string) (int, Outcome) {
		return CantRun(o.Out, msg), Outcome{LogPath: logPath, Err: msg}
	}
	select {
	case <-o.Stop:
		return fail("interrupted")
	default:
	}
	dir, err := filepath.Abs(o.Dir)
	if err != nil {
		return fail(err.Error())
	}
	plan, err := tool.Plan(o.Env, dir, o.Args)
	if err != nil {
		return fail(err.Error())
	}
	if plan.Note != "" {
		fmt.Fprintln(o.Out, plan.Note)
	}
	runDir := dir
	if plan.Dir != "" {
		runDir = plan.Dir
		if rel, err := filepath.Rel(dir, runDir); err == nil {
			o.CDir = filepath.Join(o.CDir, rel)
		}
	}

	start := time.Now()
	logDir := filepath.Join(o.DataDir, "brief")
	logFile, logPath, err := createLog(logDir, start.UTC().Format("20060102T150405.000000000")+"-"+tool.Name())
	if err != nil {
		// createLog also returns the path it failed to open.
		logPath = ""
		return fail("cannot write log: " + err.Error())
	}
	defer logFile.Close()
	sweep(logDir, start)

	// Outside a git repo both stay empty.
	branch, _ := git.CurrentBranch(dir)
	treeID, _ := history.TreeID(dir)

	sample := o.Sample
	if sample == nil {
		sample = machine.SystemSample
	}
	indexPath := filepath.Join(logDir, "index.jsonl")
	attempt := o.Attempt
	if attempt == 0 {
		attempt = nextAttempt(indexPath, tool.Name(), treeID, o.Args)
	}
	before := sample()

	hang := hangLimit(tool, o.Env)
	run := func() ([]byte, int, error) {
		releaseGate := registerGoBuild(tool, o.StateDir)
		defer releaseGate()
		env := withDefaults(o.Env, plan.Env)
		if isGoTool(tool) {
			// The last value wins, over an outer run's.
			env = append(env, EnvArtifactPrefix+"="+strings.TrimSuffix(logPath, ".log"))
		}
		return execute(plan.Bin, plan.Argv, runDir, env, logFile, hang, o.Stop)
	}
	out, exit, err := run()
	cacheLost := false
	if err == nil && exit != 0 && isGoTool(tool) && lostCache(out) {
		// Another process cleaned the Go build cache mid-run. One retry
		// rebuilds it; both runs share one log and one index line.
		out, exit, err = run()
		cacheLost = err == nil && exit != 0 && lostCache(out)
	}
	if err != nil {
		return fail(err.Error())
	}
	if cacheLost {
		fmt.Fprintln(o.Out, lostCacheMessage)
	}
	elapsed := time.Since(start)
	after := sample()

	outcome := tool.Parse(out, exit)
	stripANSI(&outcome)
	outcome.LogPath = logPath
	if er, ok := tool.(ExitReader); ok {
		exit = er.ExitFromOutcome(exit, outcome)
	}
	if rr, ok := tool.(ReportReader); ok && plan.ReportFile != "" {
		outcome.TestDurations, outcome.TestRuns = rr.ReadReport(plan.ReportFile)
		if cr, ok := tool.(ContextReader); ok && exit != 0 {
			outcome.Contexts = cr.ReadContexts(plan.ReportFile)
			outcome.Refs = cr.ReadRefs(plan.ReportFile)
		}
		if keep, _ := envValue(o.Env, EnvKeepReport); keep == "1" && exit != 0 {
			_ = os.Rename(plan.ReportFile, strings.TrimSuffix(logPath, ".log")+".json")
		}
		os.Remove(plan.ReportFile)
	}
	if exit != 0 {
		outcome.Units = len(outcome.Failures)
	}
	entry := indexEntry{
		Time:       start.Format(time.RFC3339),
		Tool:       tool.Name(),
		Args:       append([]string{}, o.Args...),
		Dir:        dir,
		Exit:       exit,
		Units:      outcome.Units,
		DurationMS: elapsed.Milliseconds(),
		Log:        logPath,
		Tests:      append([]string{}, outcome.Tests...),
		Branch:     branch,
		TreeID:     treeID,
		CheckRun:   o.CheckRun,
		CheckKind:  o.CheckKind,
		Attempt:    attempt,
		Signature:  signatureOf(exit, outcome, out),
		LoadStart:  before.Load,
		LoadEnd:    after.Load,
		ProcsStart: before.Procs,
		ProcsEnd:   after.Procs,
		Origin:     originOf(o.Env),
		CDir:       o.CDir,
		BaseArgs:   o.baseArgs(),

		TestDurations: outcome.TestDurations,
		testRuns:      outcome.TestRuns,
	}
	for _, u := range outcome.Failures {
		entry.Failed = append(entry.Failed, u.String())
	}
	if len(outcome.Failures) == 0 && outcome.Unhandled != "" {
		entry.Failed = append(entry.Failed, unhandledTestName)
	}
	entry.nameTests(tool.Name(), runDir)
	outcome.Tests = slices.Clone(entry.Tests)
	outcome.TestDurations, outcome.TestRuns = entry.TestDurations, entry.testRuns
	if o.BaseRef != "" {
		entry.BaseDir = resolvedDir(o.Dir)
	}
	if err := appendIndex(indexPath, entry); err != nil {
		return fail("cannot write index: " + err.Error())
	}
	// Exit 1 under --against reads as "the test fails on the old code", so a run
	// that proved nothing must not return it.
	if o.Against && exit == 0 && len(outcome.Listing) == 0 && outcome.Units == 0 {
		outcome.Err = noTestsRan(tool, o, outcome)
	}
	return report(tool, o, outcome, out, entry), outcome
}

func noTestsRan(tool Tool, o Options, outcome Outcome) string {
	if filter := runFilter(tool, o.Args); filter != "" && outcome.Skipped == 0 {
		return fmt.Sprintf("-run '%s' matched no tests", filter)
	}
	return "no tests ran" + skipNote(outcome)
}

// hangLimit is the hang limit of a run; zero means nothing is watched. Only
// go test is watched: it is the one tool whose stream shows each test start.
func hangLimit(tool Tool, env []string) time.Duration {
	v, ok := envValue(env, EnvCheckHang)
	if _, isGo := tool.(GoTest); !ok || !isGo {
		return 0
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < 0 {
		return 0
	}
	return d
}

func isGoTool(tool Tool) bool { return strings.HasPrefix(tool.Name(), "go-") }

// NotOnBaseMessage says that a named test is newer than the --base commit.
const NotOnBaseMessage = "brief: the test does not exist on the base"

// resolvedDir is dir with its symlinks resolved, as tools print paths. A dir
// that cannot be resolved, such as a removed one, stays as it is.
func resolvedDir(dir string) string {
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		return resolved
	}
	return dir
}

// relativeTo makes the file locations under dir relative to it, for a re-run
// line that outlives the checkout in dir.
func relativeTo(dir string, units []Unit) []Unit {
	dir = resolvedDir(dir)
	out := slices.Clone(units)
	for i, u := range out {
		out[i].Location = strings.TrimPrefix(u.Location, dir+string(filepath.Separator))
	}
	return out
}

const lostCacheMessage = "brief: the Go build cache was lost (deleted while the build ran), twice. This is not a code error: run the command again."

// lostCacheRe matches `could not import <pkg> (open <GOCACHE>/..-d: no such
// file or directory)`.
var lostCacheRe = regexp.MustCompile(`could not import [^\n]*\(open [^\n]*go-build[^\n]*: no such file or directory\)`)

func lostCache(out []byte) bool { return lostCacheRe.Match(out) }

// registerGoBuild holds the cache gate shared for a Go tool's run. Other tools
// and an empty stateDir take no lock. The gate never fails a build: a state dir
// that cannot be made leaves the run unregistered.
func registerGoBuild(tool Tool, stateDir string) (release func()) {
	if stateDir == "" || !isGoTool(tool) {
		return func() {}
	}
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		log.Printf("gocachegate: build runs unregistered: %v", err)
		return func() {}
	}
	return gocachegate.Register(stateDir)
}

// execute runs the command and returns its combined output and exit code. The
// output is also written to logFile as it arrives, so a killed run keeps its
// partial log.
//
// A positive hang makes it watch the `go test -json` stream and interrupt the
// run when a test runs longer; the hung test is then appended as a failed one.
// Closing interrupt (may be nil) interrupts the run too.
func execute(exe string, argv []string, dir string, env []string, logFile io.Writer, hang time.Duration, interrupt <-chan struct{}) (out []byte, exit int, err error) {
	var buf bytes.Buffer
	w := io.MultiWriter(&buf, logFile)
	stop := interrupt
	var watcher *hangWatcher
	if hang > 0 {
		watcher = newHangWatcher(hang)
		done := make(chan struct{})
		defer close(done)
		go watcher.watch(done)
		stop = eitherClosed(watcher.stop, interrupt, done)
		w = io.MultiWriter(w, watcher)
	}
	cmd := exec.Command(exe, argv...)
	cmd.Dir = dir
	cmd.Env = envOrEmpty(env)
	cmd.Stdout = w
	cmd.Stderr = w
	if watcher != nil {
		defer func() {
			if extra := watcher.killedLines(); extra != nil {
				buf.Write(extra)
				logFile.Write(extra)
				out, exit = buf.Bytes(), ExitFail
			}
		}()
	}
	if err := childproc.RunForwardingSignals(cmd, stop); err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			return nil, 0, fmt.Errorf("cannot run %s: %v", exe, err)
		}
		exit = ee.ExitCode()
		if exit < 0 { // killed by a signal
			exit = ExitFail
		}
	}
	return buf.Bytes(), exit, nil
}

// eitherClosed returns a channel closed once a or b is (a nil one never is).
// Closing done ends the wait.
func eitherClosed(a, b, done <-chan struct{}) <-chan struct{} {
	if b == nil {
		return a
	}
	either := make(chan struct{})
	go func() {
		select {
		case <-a:
		case <-b:
		case <-done:
			return
		}
		close(either)
	}()
	return either
}

// report prints the final lines of a run and returns the process exit code.
func report(tool Tool, o Options, outcome Outcome, out []byte, e indexEntry) int {
	dur := (time.Duration(e.DurationMS) * time.Millisecond).Round(10 * time.Millisecond)
	flags, _ := splitArgs(o.Args)
	_, verbose := stripFlag(flags, false, "v")
	details := func(failed bool) {
		if verbose {
			renderLogs(o.Out, outcome.Logs, logHint(tool, e.Log))
		}
		renderSlowest(tool, o.Out, outcome, e.Failed, failed || verbose)
	}
	switch {
	case e.Exit != 0:
		if len(outcome.Failures) == 0 && outcome.Unhandled != "" {
			count, detail, _ := strings.Cut(outcome.Unhandled, "\n")
			fmt.Fprintf(o.Out, "FAIL %s: tests passed, %s in %s\n%s\n", tool.Name(), count, dur, detail)
		} else if len(outcome.Failures) == 0 {
			fmt.Fprintf(o.Out, "FAIL %s: exit %d in %s\n", tool.Name(), e.Exit, dur)
			rawHead(o.Out, out, logHint(tool, e.Log))
			if o.CDir != "" && bytes.Contains(out, []byte("No tests found")) {
				fmt.Fprintf(o.Out, "hint: test paths are relative to the -C directory (%s), not the repo root\n", o.CDir)
			}
		} else {
			summary := fmt.Sprintf("%d failed", len(outcome.Failures))
			if outcome.TimedOut != "" {
				summary = outcome.TimedOut
				if outcome.OtherFailures > 0 {
					summary += fmt.Sprintf(", %d other failed", outcome.OtherFailures)
				}
			}
			fmt.Fprintf(o.Out, "FAIL %s: %s in %s\n", tool.Name(), summary, dur)
			renderUnitsWith(o.Out, outcome.Failures, maxFullUnits, failureHint(e.Log), func(u Unit) { renderSnapshot(o.Out, outcome, u) })
			rerun := outcome.Failures
			if o.BaseRef != "" {
				rerun = relativeTo(o.Dir, rerun)
			}
			printRerun(o.Out, tool, o.CDir, o.baseArgs(), o.Args, rerun)
		}
		details(true)
		fmt.Fprintln(o.Out, e.Log)
		return ExitFail
	case len(outcome.Listing) > 0:
		fmt.Fprintf(o.Out, "LIST %s: %d tests\n%s\n%s\n", tool.Name(), len(outcome.Listing), strings.Join(outcome.Listing, "\n"), e.Log)
	case outcome.Err != "":
		fmt.Fprintf(o.Out, "NO VERDICT %s: %s in %s, this is not a red run\n%s\n", tool.Name(), outcome.Err, dur, e.Log)
		return ExitCantRun
	case outcome.Units == 0 && outcome.Skipped == 0 && runFilter(tool, o.Args) != "":
		fmt.Fprintf(o.Out, "FAIL %s: -run '%s' matched no tests in %s\n", tool.Name(), runFilter(tool, o.Args), dur)
		if o.baseOnly() {
			fmt.Fprintln(o.Out, NotOnBaseMessage)
		}
		fmt.Fprintln(o.Out, e.Log)
		return ExitFail
	case outcome.Units == 0:
		// A `go test` that ran nothing is usually a wrong package or a swallowed
		// flag. gx check is exempt: it tests changed packages that may have no
		// tests.
		result, code := "PASS", ExitPass
		if _, isGo := tool.(GoTest); isGo && o.CheckRun == "" {
			result, code = "FAIL", ExitFail
		}
		fmt.Fprintf(o.Out, "%s %s: no tests ran%s in %s\n%s\n", result, tool.Name(), skipNote(outcome), dur, e.Log)
		return code
	default:
		fmt.Fprintf(o.Out, "PASS %s: %s%s in %s\n", tool.Name(), outcome.Summary, skipNote(outcome), dur)
		details(false)
		fmt.Fprintln(o.Out, e.Log)
	}
	return ExitPass
}

func skipNote(o Outcome) string {
	if o.Skipped == 0 {
		return ""
	}
	return fmt.Sprintf(", %d skipped", o.Skipped)
}

// failureHint points the cut notice of a parsed failure at the command that
// prints it whole.
func failureHint(log string) func(Unit) string {
	return func(u Unit) string { return CommandLine("failures", "", []string{log, u.String()}) }
}

// logHint is how a cut notice of unparsed output points at the log: a go test
// log is JSON, so its notice names the command that searches it.
func logHint(tool Tool, log string) string {
	if _, ok := tool.(GoTest); ok {
		return "gx brief log --grep <text> " + log
	}
	return log
}

// RunFilterer is a Tool whose -run filter that matches nothing is a failure
// instead of "no tests ran".
type RunFilterer interface {
	// RunFilter returns the caller's -run pattern, or "" when there is none.
	RunFilter(args []string) string
}

func runFilter(tool Tool, args []string) string {
	if rf, ok := tool.(RunFilterer); ok {
		return rf.RunFilter(args)
	}
	return ""
}

// CantRun prints why a command could not run and returns ExitCantRun.
func CantRun(w io.Writer, msg string) int {
	fmt.Fprintln(w, cantRunLine(msg))
	return ExitCantRun
}

func cantRunLine(msg string) string { return "brief: " + msg }

// createLog never reuses a name: two runs of one tool can start in the same
// nanosecond (parallel `make test` units), so a taken name gets a counter.
func createLog(dir, stem string) (*os.File, string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, "", err
	}
	name := stem + ".log"
	for n := 2; ; n++ {
		path := filepath.Join(dir, name)
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if !errors.Is(err, os.ErrExist) {
			return f, path, err
		}
		name = fmt.Sprintf("%s-%d.log", stem, n)
	}
}

// appendIndex writes the whole line in one O_APPEND write so concurrent runs
// never interleave.
func appendIndex(path string, e indexEntry) error {
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	unlock, err := lockIndex(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer unlock()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(line, '\n'))
	return err
}
