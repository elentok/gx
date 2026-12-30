package brief

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/elentok/gx/brief/argnames"
	"github.com/elentok/gx/brief/gooutput"
	"github.com/elentok/gx/brief/gopkgs"
	"github.com/elentok/gx/brief/hangwatch"
)

// defaultTimeout replaces go's 10m: ./server alone outlasts that under the
// GOMAXPROCS cap on a busy machine.
const defaultTimeout = "-timeout=30m"

// serverPkg tests mostly wait (debounces, polls, git), so the GOMAXPROCS cap
// alone leaves slots idle. Its -parallel is serverParallelFactor times the cap.
const (
	serverPkg            = "./server"
	serverParallelFactor = 2
)

// procCapScript is relative to the directory go test runs in.
const procCapScript = "scripts/proc-cap"

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

// GoTest wraps `go test`.
type GoTest struct{}

func (GoTest) Name() string { return "go-test" }

// Plan adds -json once and drops the caller's -v: next to -json it replaces
// -test.v=test2json, and then no event says which lines are a test's error.
// Flags after -args pass through. It caps GOMAXPROCS (see goTestProcs) unless
// env sets it.
func (GoTest) Plan(env []string, dir string, args []string) (Invocation, error) {
	exe, err := LookPath(env, "go")
	if err != nil {
		return Invocation{}, errors.New("go not found on PATH")
	}
	rest, tail := splitArgs(args)
	rest, _ = stripFlag(rest, false, "json", "v")
	argv := []string{"test", "-json"}
	// A test binary that re-runs itself (a missing TestMain hook) fork-storms;
	// proc-cap makes that fail instead of taking the machine down.
	if _, has := stripFlag(rest, true, "exec"); !has {
		if procCap := filepath.Join(dir, procCapScript); fileExists(procCap) {
			argv = append(argv, "-exec", procCap)
		}
	}
	if _, has := stripFlag(rest, true, "timeout"); !has {
		argv = append(argv, defaultTimeout)
	}
	procs := goTestProcs(runtime.NumCPU(), env)
	if _, has := stripFlag(rest, true, "parallel"); !has && slices.Contains(rest, serverPkg) {
		argv = append(argv, "-parallel="+strconv.Itoa(procs*serverParallelFactor))
	}
	argv = append(argv, rest...)
	return Invocation{Bin: exe, Argv: append(argv, tail...), Env: []string{"GOMAXPROCS=" + strconv.Itoa(procs)}}, nil
}

// goTestProcs is the GOMAXPROCS cap of one go test run, so parallel runs do not
// saturate the machine: two fifths of the CPU budget, which is half the cores
// (all on 4 or fewer) unless GX_TEST_CPUS in env sets it, as scripts/test.sh.
func goTestProcs(cores int, env []string) int {
	budget := cores
	if cores > 4 {
		budget = cores / 2
	}
	if v, ok := envValue(env, "GX_TEST_CPUS"); ok {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			budget = n
		}
	}
	return max(1, budget*2/5)
}

type goTestEvent struct {
	Action      string
	Package     string
	Test        string
	Output      string
	OutputType  string  // "error" and "error-continue" mark t.Error and t.Fatal
	ImportPath  string  // build-output and build-fail events
	FailedBuild string  // package fail event of a package that did not build
	Elapsed     float64 // seconds
	HangKill    string  // the limit, on the hang watcher's appended events
}

type goPkg struct {
	name        string
	output      []string // package-level output
	failedBuild string
	failed      bool
	ended       bool     // go reported a result for the package
	open        []string // tests whose latest run or cont has no later result or pause
	tests       []string // failed tests, in failure order
	testOutput  map[string][]string
	// testErrors and testLogs split testOutput by whether a line is part of a
	// t.Error or t.Fatal message.
	testErrors map[string][]string
	testLogs   map[string][]string
	// firstFailed holds the text of a test's first failing run, saved when the
	// test runs again and the three maps above start over.
	firstFailed map[string]goTestText
	// timeout holds every output line from go's "panic: test timed out" on.
	// The panic text is attributed to a test or to the package depending on the
	// Go version, so all lines count.
	timeout []string
	// dump holds, in a hang-killed run, every output line from a SIGQUIT dump's
	// first one on, and no test's text or the package's does.
	dump               []string
	hungTest, hungLine string
}

type goTestText struct{ output, errors, logs []string }

// setOpen records that test runs (on) or stopped, finished or paused (off).
func (p *goPkg) setOpen(test string, on bool) {
	if test == "" {
		return
	}
	p.open = slices.DeleteFunc(p.open, func(t string) bool { return t == test })
	if on {
		p.open = append(p.open, test)
	}
}

// unfinished names the tests that started and never finished, a parent only
// when none of its subtests is listed.
func (p *goPkg) unfinished() string {
	return strings.Join(slices.DeleteFunc(slices.Clone(p.open), func(t string) bool { return hasFailingSubtest(p.open, t) }), ", ")
}

// cutOff reports whether the hang kill of a test in package hung ended p before
// it could finish. A package with no open test counts only when the kill's dump
// shows or go never reported it, so that its own failure keeps its report.
func (p *goPkg) cutOff(hung string) bool {
	switch {
	case hung == "" || p.failedBuild != "":
		return false
	case len(p.open) > 0:
		return true
	case p.name == hung:
		return false
	}
	return !p.ended || p.failed && p.dump != nil
}

func (p *goPkg) text(test string) goTestText {
	return goTestText{p.testOutput[test], p.testErrors[test], p.testLogs[test]}
}

const goTimeoutPanic = gooutput.TimeoutPanic

// Parse counts finished tests and packages from the -json stream and collects
// the failure units; lines that are not JSON are ignored.
func (GoTest) Parse(out []byte, _ int) Outcome {
	tests, skipped := 0, 0
	var skippedTests []gooutput.Skip
	var ran []string
	var durations map[string]int64
	var parents []string
	pkgs := map[string]*goPkg{}
	var order []*goPkg
	pkg := func(name string) *goPkg {
		p := pkgs[name]
		if p == nil {
			p = &goPkg{name: name, testOutput: map[string][]string{}, testErrors: map[string][]string{}, testLogs: map[string][]string{}, firstFailed: map[string]goTestText{}}
			pkgs[name] = p
			order = append(order, p)
		}
		return p
	}
	buildText := map[string][]string{}
	finished := map[string]bool{}
	var logs []Unit
	// Apart from order, which follows each package's first test or output.
	var started []string
	hungPkg, cutOffLine := "", ""
	// Without a hang kill, a printed quit line is ordinary text.
	killed := hangwatch.Killed(out)
	addLogs := func(p *goPkg, test string) {
		if l := p.testLogs[test]; len(l) > 0 {
			logs = append(logs, Unit{Location: p.name, Name: test, Text: joinCollapsed(l)})
		}
	}
	for _, line := range bytes.Split(out, []byte("\n")) {
		var ev goTestEvent
		if len(line) == 0 || line[0] != '{' || json.Unmarshal(line, &ev) != nil {
			continue
		}
		switch ev.Action {
		case "start":
			started = append(started, ev.Package)
		case "build-output":
			buildText[ev.ImportPath] = append(buildText[ev.ImportPath], strings.TrimRight(ev.Output, "\n"))
		case "run":
			// -count=N runs a test N times. The maps hold the latest run, which a
			// timeout shows; a failure keeps its first failing run's text. Saving
			// here and not at the fail event keeps lines that follow that event.
			p := pkg(ev.Package)
			p.setOpen(ev.Test, true)
			if _, saved := p.firstFailed[ev.Test]; !saved && slices.Contains(p.tests, ev.Test) {
				p.firstFailed[ev.Test] = p.text(ev.Test)
			}
			delete(p.testOutput, ev.Test)
			delete(p.testErrors, ev.Test)
			delete(p.testLogs, ev.Test)
		case "output":
			p := pkg(ev.Package)
			l := strings.TrimRight(ev.Output, "\n")
			if p.timeout != nil || strings.HasPrefix(l, goTimeoutPanic) {
				p.timeout = append(p.timeout, l)
			}
			if ev.HangKill != "" {
				p.hungTest, p.hungLine = ev.Test, l
			} else if killed && (p.dump != nil || strings.HasPrefix(l, gooutput.QuitDump)) {
				p.dump = append(p.dump, l)
				continue
			}
			if ev.Test == "" {
				p.output = append(p.output, l)
			} else if !isGoTestNoise(l) {
				p.testOutput[ev.Test] = append(p.testOutput[ev.Test], l)
				lines := p.testLogs
				if strings.HasPrefix(ev.OutputType, "error") {
					lines = p.testErrors
				}
				lines[ev.Test] = append(lines[ev.Test], l)
			}
		case "skip":
			// A skip with no test is a package without test files.
			if ev.Test == "" {
				pkg(ev.Package).ended = true
			} else {
				skipped++
				skippedTests = append(skippedTests, gooutput.NewSkip(ev.Package, ev.Test, DropNoise(pkg(ev.Package).testOutput[ev.Test])))
				pkg(ev.Package).setOpen(ev.Test, false)
				addLogs(pkg(ev.Package), ev.Test)
			}
		case "pause", "cont":
			pkg(ev.Package).setOpen(ev.Test, ev.Action == "cont")
		case "pass", "fail":
			p := pkg(ev.Package)
			p.setOpen(ev.Test, false)
			if ev.HangKill != "" {
				hungPkg = ev.Package
				cutOffLine = cutOffPrefix + "the run was killed when " + Unit{Location: ev.Package, Name: ev.Test}.String() + " ran longer than " + ev.HangKill
				// A hung subtest's parents run only through it.
				for a := parentTest(ev.Test); a != ""; a = parentTest(a) {
					p.setOpen(a, false)
				}
			}
			if ev.Test == "" {
				p.ended = true
				finished[ev.Package] = true
				if ev.Action == "fail" {
					p.failed = true
					p.failedBuild = ev.FailedBuild
				}
				continue
			}
			tests++
			addLogs(p, ev.Test)
			name := Unit{Location: ev.Package, Name: ev.Test}.String()
			ran = append(ran, name)
			if durations == nil {
				durations = map[string]int64{}
			}
			durations[name] = int64(math.Round(ev.Elapsed * 1000))
			if i := strings.LastIndex(ev.Test, "/"); i >= 0 {
				parents = append(parents, Unit{Location: ev.Package, Name: ev.Test[:i]}.String())
			}
			if ev.Action == "fail" {
				p.tests = append(p.tests, ev.Test)
			}
		}
	}

	for _, parent := range parents {
		delete(durations, parent)
	}

	// A package killed before its first test has only its start event.
	if hungPkg != "" {
		for _, name := range started {
			pkg(name)
		}
	}

	var failures []Unit
	var timedOut []string
	timeoutFailures := 0
	for _, p := range order {
		before := len(failures)
		var stuck []Unit
		for _, s := range gooutput.StuckTests(p.timeout, p.testOutput, DropNoise) {
			stuck = append(stuck, Unit{Location: p.name, Name: s.Test, Text: joinCollapsed(s.Text)})
		}
		leaves := len(stuck)
		failures = append(failures, stuck...)
		for _, t := range p.tests {
			if hasFailingSubtest(p.tests, t) || slices.ContainsFunc(stuck, func(u Unit) bool { return u.Name == t }) {
				continue
			}
			leaves++
			text, ok := p.firstFailed[t]
			if !ok {
				text = p.text(t)
			}
			u := goFailure(p.name, t, text)
			if t == p.hungTest {
				hung := gooutput.HungText(p.hungLine, t, p.dump, p.testOutput[t], DropNoise)
				u = Unit{Location: p.name, Name: t, Text: joinCollapsed(hung)}
			} else if isSilent(text.output) {
				// A subtest that printed nothing (it called its parent's t) shows
				// the output of its nearest ancestor that has some.
				for a := parentTest(t); a != ""; a = parentTest(a) {
					at, ok := p.firstFailed[a]
					if !ok {
						at = p.text(a)
					}
					if !isSilent(at.output) {
						u = goFailure(p.name, t, at)
						u.OutputOf = a
						break
					}
				}
			}
			failures = append(failures, u)
		}
		switch {
		case p.failedBuild != "":
			failures = append(failures, Unit{Location: p.name, Name: p.name, Text: joinCollapsed(buildText[p.failedBuild]), Kind: KindBuildFailed})
		case p.cutOff(hungPkg):
			failures = append(failures, Unit{Location: p.name, Name: p.name, Text: joinCollapsed(p.output), Kind: KindPackageFailed, Detail: Detail{CutOff: cutOffLine, Unfinished: p.unfinished()}})
		case p.failed && leaves == 0:
			// The package failed without a failing test, such as a panic in TestMain.
			failures = append(failures, Unit{Location: p.name, Name: p.name, Text: joinCollapsed(p.output), Kind: KindPackageFailed, Unfinished: p.unfinished()})
		}
		if p.failed && p.timeout != nil {
			timedOut = append(timedOut, p.name+" timed out after "+strings.TrimPrefix(p.timeout[0], goTimeoutPanic+" after "))
			// Without a stuck test, the package's own unit stands for the timeout.
			explained := len(stuck)
			if explained == 0 && len(failures) > before {
				explained = 1
			}
			timeoutFailures += explained
		}
	}
	return Outcome{
		Units:        tests,
		Summary:      fmt.Sprintf("%d tests in %d packages", tests, len(finished)),
		Failures:     failures,
		Tests:        ran,
		Skipped:      skipped,
		SkippedTests: skippedTests,

		TimedOut:      strings.Join(timedOut, ", "),
		OtherFailures: len(failures) - timeoutFailures,

		TestDurations: durations,
		Logs:          logs,
	}
}

func goFailure(pkg, test string, text goTestText) Unit {
	u := Unit{Location: pkg, Name: test, Text: joinCollapsed(text.output)}
	if len(text.errors) > 0 {
		u.Text, u.Rest, u.ErrorLed = joinCollapsed(text.errors), joinCollapsed(text.logs), true
	}
	return u
}

// isSilent reports whether nothing is left of a test's output after server-log
// and go test framing lines are dropped.
func isSilent(output []string) bool {
	return !slices.ContainsFunc(DropNoise(output), func(l string) bool { return strings.TrimSpace(l) != "" })
}

// parentTest is the name of the test that runs t, or "" for a top-level test.
func parentTest(t string) string {
	if i := strings.LastIndex(t, "/"); i >= 0 {
		return t[:i]
	}
	return ""
}

// joinCollapsed joins lines, writing consecutive repeats once with a count.
func joinCollapsed(lines []string) string {
	var out []string
	for i := 0; i < len(lines); {
		n := 1
		for i+n < len(lines) && lines[i+n] == lines[i] && strings.TrimSpace(lines[i]) != "" {
			n++
		}
		l := lines[i]
		if n > 1 {
			l += fmt.Sprintf(" (x%d)", n)
		}
		out = append(out, l)
		i += n
	}
	return strings.Join(out, "\n")
}

// isGoTestNoise reports the framing lines go test -v prints around a test's
// output: "=== RUN" and "--- PASS" and the like.
func isGoTestNoise(l string) bool {
	l = strings.TrimSpace(l)
	return strings.HasPrefix(l, "=== ") || strings.HasPrefix(l, "--- ")
}

func hasFailingSubtest(failed []string, name string) bool {
	return slices.ContainsFunc(failed, func(t string) bool { return strings.HasPrefix(t, name+"/") })
}

// RerunArgs keeps the caller's flags, replaces its packages with the ones that
// hold failures, drops any -run and adds an anchored one covering the
// top-level tests of all failures.
//
// A package that failed with no test to name runs whole: the line then has no
// generated -run, keeps the caller's own, and lists every failing package. So
// does a cut-off package, whose tests that had not started never ran.
func (GoTest) RerunArgs(args []string, failures []Unit) []string {
	var names, pkgs []string
	whole := false
	addTop := func(test string) {
		top, _, _ := strings.Cut(test, "/")
		if !slices.Contains(names, top) {
			names = append(names, regexp.QuoteMeta(top))
		}
	}
	for _, u := range failures {
		switch {
		case u.Kind == KindTest:
			addTop(u.Name)
		case u.Kind == KindPackageFailed && u.Unfinished != "" && u.CutOff == "":
			for _, t := range strings.Split(u.Unfinished, ", ") {
				addTop(t)
			}
		case u.Kind == KindPackageFailed:
			whole = true
		default:
			continue
		}
		if !slices.Contains(pkgs, u.Location) {
			pkgs = append(pkgs, u.Location)
		}
	}
	if len(pkgs) == 0 {
		return nil
	}
	rest, tail := splitArgs(args)
	rest = append(append(withoutPositionals(rest, gopkgs.ValueFlags), pkgs...), tail...)
	if whole {
		return rest
	}
	return withRunPattern(rest, "^("+strings.Join(names, "|")+")$")
}

// withoutPositionals drops the arguments that are neither flags nor a flag's
// value (for go test, the packages).
func withoutPositionals(args []string, valueFlags []string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") {
			continue
		}
		out = append(out, a)
		name, _, hasValue := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if !hasValue && slices.Contains(valueFlags, name) && i+1 < len(args) {
			i++
			out = append(out, args[i])
		}
	}
	return out
}

// goTestNameRe: a Go package path can hold dots, so the test name is found by
// its prefix.
var goTestNameRe = regexp.MustCompile(`^(.*?)\.((?:Test|Fuzz|Example|Benchmark).*)$`)

func (GoTest) SplitTestName(name string) (string, string) { return splitByRe(goTestNameRe, name) }

// NarrowArgs runs one test; a subtest name `Top/sub` gets one anchored
// pattern per level, as -run splits its pattern on slashes.
func (GoTest) NarrowArgs(args []string, test string) []string {
	levels := strings.Split(test, "/")
	for i, l := range levels {
		levels[i] = "^" + regexp.QuoteMeta(l) + "$"
	}
	return withRunPattern(args, strings.Join(levels, "/"))
}

func (GoTest) RunFilter(args []string) string {
	rest, _ := splitArgs(args)
	pattern := ""
	for i := 0; i < len(rest); i++ {
		name, val, hasValue := strings.Cut(strings.TrimLeft(rest[i], "-"), "=")
		if !strings.HasPrefix(rest[i], "-") || name != "run" {
			continue
		}
		if !hasValue && i+1 < len(rest) {
			i++
			val = rest[i]
		}
		pattern = val
	}
	return pattern
}

// A fresh checkout is all go test needs.
func (GoTest) prepareBase(Options) error { return nil }

// MissingOnBase names packages, not test files: go test args hold no files.
// A missing package is dropped from the run, as go test cannot be handed it.
func (GoTest) MissingOnBase(callerDir, baseDir string, args []string) argnames.Absent {
	names, all := gopkgs.MissingOnBase(callerDir, baseDir, args)
	return argnames.Absent{Names: names, All: all, Message: newOnBranchMessage, Args: gopkgs.Drop(args, names)}
}

func (g GoTest) ArgNames(args []string) []string { return TestNames(g.RunFilter(args)) }

func (g GoTest) FailedNames(failures []Unit) []string {
	var names []string
	for _, u := range failures {
		_, test := g.SplitTestName(u.String())
		names = append(names, TestNames(test)...)
	}
	return names
}

var testNameRe = regexp.MustCompile(`^(Test|Fuzz|Example)\w+$`)

// TestNames reads the top-level test names a -run pattern spells out, such as
// TestX in `^TestX$` or both names in `^(TestX|TestY)$`.
func TestNames(pattern string) []string {
	var names []string
	for _, alt := range strings.Split(pattern, "|") {
		top, _, _ := strings.Cut(alt, "/")
		if name := strings.Trim(top, "^$()"); testNameRe.MatchString(name) {
			names = append(names, name)
		}
	}
	return names
}

func (GoTest) FreshArgs(args []string) []string {
	rest, tail := splitArgs(args)
	if _, has := stripFlag(rest, true, "count"); has {
		return args
	}
	return append(append([]string{"-count=1"}, rest...), tail...)
}

func withRunPattern(args []string, pattern string) []string {
	rest, tail := splitArgs(args)
	re, _ := stripFlag(rest, true, "run")
	re = append(re, "-run", pattern)
	return append(re, tail...)
}
