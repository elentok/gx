package brief

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const playwrightConfig = "e2e/playwright.config.ts"

const playwrightUsage = `usage: gx brief -C webui playwright [file.e2e.ts[:line]] [flow numbers...] [playwright test flags]
  gx brief -C webui playwright disk.e2e.ts 76 77   run flows 76 and 77 of disk.e2e.ts
  gx brief -C webui playwright disk.e2e.ts:148     run the flow at that line
  A number selects the tests whose own title, or a test.describe title around
  them, starts with "N. "; a number that matches no test is refused.
  Do not mix numbers with -g.
  Select a flow by title with -g; other bare text is refused.
  List flow titles: gx brief -C webui playwright --list disk.e2e.ts
  A run that names no test file is refused; --all runs the whole suite.`

// buildWeb builds the web UI. It is a variable so tests do not run make.
var buildWeb = func(env []string, root string, stop <-chan struct{}) error {
	cmd := exec.Command("make", "web-build")
	cmd.Dir = root
	cmd.Env = envOrEmpty(env)
	return runQuiet(cmd, "make web-build", stop)
}

// listTests runs `playwright test --list`, whose JSON reporter writes to
// report. It is a variable so tests do not run Playwright.
var listTests = func(env []string, dir, bin string, argv []string, report string) error {
	cmd := exec.Command(bin, argv...)
	cmd.Dir = dir
	cmd.Env = append(envOrEmpty(env), "PLAYWRIGHT_JSON_OUTPUT_NAME="+report)
	return runQuiet(cmd, "playwright test --list", nil)
}

// buildMissingDist builds the web UI when dir has no dist/index.html. The gx
// binary embeds webui/dist, and the global setup rebuilds a stale dist, so
// building here only covers a missing one.
func buildMissingDist(env []string, dir string, stop <-chan struct{}) error {
	if _, err := os.Stat(filepath.Join(dir, "dist", "index.html")); err == nil {
		return nil
	}
	root, err := GitRoot(dir)
	if err != nil {
		return err
	}
	return buildWeb(env, root, stop)
}

func hasConfigFlag(args []string) bool {
	return slices.ContainsFunc(args, func(a string) bool {
		return a == "-c" || a == "--config" || strings.HasPrefix(a, "--config=")
	})
}

// playwrightRunDir returns the directory a run from dir happens in: from the
// repo root the binary, config and dist live under webui/. redirected reports
// that it is not dir.
func playwrightRunDir(dir string, args []string) (runDir string, redirected bool) {
	if hasConfigFlag(args) {
		return dir, false
	}
	if _, err := os.Stat(filepath.Join(dir, playwrightConfig)); err == nil {
		return dir, false
	}
	web := filepath.Join(dir, "webui")
	if _, err := os.Stat(filepath.Join(web, playwrightConfig)); err != nil {
		return dir, false
	}
	return web, true
}

// Playwright wraps `playwright test`.
type Playwright struct{}

func (Playwright) Name() string { return "playwright" }

// Plan finds the binary, adds the e2e config unless the caller gave one, runs
// the line reporter and builds a missing web UI.
func (Playwright) Plan(env []string, dir string, args []string) (Invocation, error) {
	if slices.ContainsFunc(args, func(a string) bool { return a == "--help" || a == "-h" }) {
		return Invocation{}, errors.New(playwrightUsage)
	}
	runDir := ""
	if web, redirected := playwrightRunDir(dir, args); redirected {
		dir, runDir = web, web
	}
	if err := refuseBareText(args); err != nil {
		return Invocation{}, err
	}
	all := slices.Contains(args, "--all")
	if !all && !slices.Contains(args, "--list") && !slices.ContainsFunc(args, playwrightFileArg.MatchString) {
		return Invocation{}, errors.New("brief: name a test file (gx brief -C webui playwright disk.e2e.ts 76), or pass --all to run the whole suite")
	}
	args = slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == "--all" })
	bin, err := findNodeBin(dir, "playwright")
	if err != nil {
		return Invocation{}, err
	}
	rest, replaced := stripFlag(args, true, "reporter")
	note := ""
	if replaced {
		note = "brief: --reporter replaced with line"
	}
	var config []string
	if !hasConfigFlag(rest) {
		if _, err := os.Stat(filepath.Join(dir, playwrightConfig)); err != nil {
			return Invocation{}, fmt.Errorf("no %s under %s; run brief with -C webui", playwrightConfig, dir)
		}
		config = []string{"-c", playwrightConfig}
	}
	rest, err = flowNumbersToGrep(rest, func(others []string) ([]reportSpec, error) {
		argv := append([]string{"test", "--list", "--reporter=json"}, config...)
		// The caller's own --list is already there.
		others = slices.DeleteFunc(slices.Clone(others), func(a string) bool { return a == "--list" })
		return listFlows(env, dir, bin, append(argv, others...))
	})
	if err != nil {
		return Invocation{}, err
	}
	// The json reporter writes to a file, so the line report on stdout is
	// unchanged. Playwright creates the file; the run reads and removes it.
	report := reportPath("run")
	argv := append([]string{"test", "--reporter=line,json"}, config...)
	if err := buildMissingDist(env, dir, nil); err != nil {
		return Invocation{}, err
	}
	return Invocation{
		Bin: bin, Argv: append(argv, rest...), Note: note,
		Env: []string{"PLAYWRIGHT_JSON_OUTPUT_NAME=" + report}, ReportFile: report, Dir: runDir,
	}, nil
}

// ReadReport returns, for each test in the JSON report at path and keyed like
// Outcome.Tests, the milliseconds of its longest single result and the number
// of its results (repeats and retries). A missing or unreadable report yields
// nils.
func (Playwright) ReadReport(path string) (durations map[string]int64, runs map[string]int) {
	for _, sp := range readSpecs(path) {
		if durations == nil {
			durations, runs = map[string]int64{}, map[string]int{}
		}
		durations[sp.key] = max(durations[sp.key], int64(math.Round(sp.ms)))
		runs[sp.key] += sp.runs
	}
	return durations, runs
}

// ReadContexts returns the text of each failing test's error-context.md,
// keyed like Outcome.Tests, found through the attachments the JSON report
// lists for the test's results, keyed by file path, and by test name when the
// test has exactly one (a name cannot tell a repeated test's runs apart).
func (Playwright) ReadContexts(path string) map[string]string {
	var out map[string]string
	count := map[string]int{}
	specs := readSpecs(path)
	for _, sp := range specs {
		count[contextKey(sp.file, sp.name)] += len(sp.attachments)
	}
	for _, sp := range specs {
		key := contextKey(sp.file, sp.name)
		for _, a := range sp.attachments {
			data, err := os.ReadFile(a)
			if err != nil {
				continue
			}
			if out == nil {
				out = map[string]string{}
			}
			out[a] = string(data)
			if count[key] == 1 {
				out[key] = string(data)
			}
		}
	}
	return out
}

// ReadRefs returns each failing test's "file:line" and the path of its
// error-context.md, as the JSON report lists them, keyed like Outcome.Tests.
// Context is set only for a test with exactly one file.
func (Playwright) ReadRefs(path string) map[string]FailureRef {
	var out map[string]FailureRef
	for _, sp := range readSpecs(path) {
		if out == nil {
			out = map[string]FailureRef{}
		}
		key := contextKey(sp.file, sp.name)
		ref := out[key]
		// A passed repeat has only a line: it must not hide a failed one's file.
		if ref.Line == "" && sp.line > 0 {
			ref.Line = fmt.Sprintf("%s:%d", sp.file, sp.line)
		}
		ref.Paths = append(ref.Paths, sp.attachments...)
		out[key] = ref
	}
	for k, ref := range out {
		if len(ref.Paths) == 1 {
			ref.Context = ref.Paths[0]
			out[k] = ref
		}
	}
	return out
}

// contextKey names a test for snapshot lookup by file base name: the line
// reporter prints the file relative to the config dir ("e2e/a.e2e.ts"), the
// JSON report relative to the test dir ("a.e2e.ts").
func contextKey(file, name string) string { return filepath.Base(file) + "." + name }

type reportSpec struct {
	file, name  string
	titles      []string // the describe titles and the test's own, outermost first
	key         string
	line        int
	ms          float64  // the longest single result
	runs        int      // results
	attachments []string // paths of error-context.md files
}

// readSpecs lists the tests of the JSON report at path; a missing or
// unreadable report yields nil.
func readSpecs(path string) []reportSpec {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	type suite struct {
		Title  string
		File   string
		Suites []suite
		Specs  []struct {
			Title string
			File  string
			Line  int
			Tests []struct {
				Results []struct {
					Duration    float64
					Attachments []struct{ Name, Path string }
				}
			}
		}
	}
	var rep struct{ Suites []suite }
	if json.Unmarshal(data, &rep) != nil {
		return nil
	}
	var specs []reportSpec
	var walk func(s suite, titles []string)
	walk = func(s suite, titles []string) {
		for _, sp := range s.Specs {
			parts := append(slices.Clone(titles), sp.Title)
			name := strings.Join(parts, " › ")
			r := reportSpec{file: sp.File, line: sp.Line, name: name, titles: parts, key: Unit{Location: sp.File, Name: name}.String()}
			for _, t := range sp.Tests {
				for _, res := range t.Results {
					r.ms = max(r.ms, res.Duration)
					r.runs++
					for _, a := range res.Attachments {
						if a.Name == "error-context" && a.Path != "" {
							r.attachments = append(r.attachments, a.Path)
						}
					}
				}
			}
			specs = append(specs, r)
		}
		for _, c := range s.Suites {
			walk(c, append(slices.Clone(titles), c.Title))
		}
	}
	// A top-level suite is the file; its title is not part of a test's name.
	for _, file := range rep.Suites {
		walk(file, nil)
	}
	return specs
}

// locatorQuoted finds the quoted strings of a failure's Locator line.
var locatorQuoted = regexp.MustCompile(`'([^']{2,})'|"([^"]{2,})"`)

// snapshotExcerpt returns the lines of an error-context.md worth printing:
// first those that contain a string quoted in the failure's Locator line, then
// the cause lines (see snapshotCause), up to maxUnitLines. When no line of the
// page snapshot matches the locator (a regex locator has no quoted string), it
// returns the start of the page (see pageHead) and its cause lines instead.
func snapshotExcerpt(failure, context string) []string {
	if context == "" {
		return nil
	}
	var terms []string
	for l := range strings.SplitSeq(failure, "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(l), "Locator:"); ok {
			for _, m := range locatorQuoted.FindAllStringSubmatch(rest, -1) {
				terms = append(terms, strings.ToLower(m[1]+m[2]))
			}
		}
	}
	var out []string
	add := func(lines []string, limit int, match func(low string) bool) {
		for _, l := range lines {
			if len(out) >= limit {
				return
			}
			if match(strings.ToLower(l)) && !slices.Contains(out, l) {
				out = append(out, l)
			}
		}
	}
	named := func(low string) bool {
		return slices.ContainsFunc(terms, func(t string) bool { return strings.Contains(low, t) })
	}
	var all []string
	for l := range strings.SplitSeq(context, "\n") {
		all = append(all, strings.TrimRight(l, " \r"))
	}
	// The error details repeat the locator, so only the page can say whether it
	// matched.
	page := pageSnapshot(all)
	if slices.ContainsFunc(page, func(l string) bool { return named(strings.ToLower(l)) }) {
		add(all, maxUnitLines, named)
		add(all, maxUnitLines, snapshotCause.MatchString)
		return out
	}
	out = slices.Clone(pageHead(page))
	add(page, len(out)+maxUnitLines, snapshotCause.MatchString)
	return out
}

// pageSnapshot is the content of the yaml block of an error-context.md, or all
// of lines when it has none.
func pageSnapshot(lines []string) []string {
	start := slices.Index(lines, "```yaml")
	if start < 0 {
		return lines
	}
	lines = lines[start+1:]
	if end := slices.Index(lines, "```"); end >= 0 {
		lines = lines[:end]
	}
	return lines
}

// mainBlock matches the line that opens the main landmark of a page snapshot.
var mainBlock = regexp.MustCompile(`^\s*- '?main\b`)

// pageHead returns up to maxUnitLines lines of the page's main block, or of the
// whole page when it has no main block.
func pageHead(page []string) []string {
	if start := slices.IndexFunc(page, mainBlock.MatchString); start >= 0 {
		page = page[start:]
		indent := indentOf(page[0])
		if end := slices.IndexFunc(page[1:], func(l string) bool { return indentOf(l) <= indent }); end >= 0 {
			page = page[:end+1]
		}
	}
	return page[:min(len(page), maxUnitLines)]
}

func indentOf(l string) int { return len(l) - len(strings.TrimLeft(l, " ")) }

// snapshotCause matches a snapshot line that says why a flow failed even when
// the locator does not name it: an alert or status text such as "Saving
// stopped: ...". Lowercase, as it is matched against lowered lines.
var snapshotCause = regexp.MustCompile(`\b(alert|stopped|failed|error|cannot|unable)\b`)

// splitFlowNumbers separates the bare flow numbers of args from the rest.
// A number after a value flag is that flag's value (`--workers 2`) and stays;
// a number after a boolean flag (`--headed 69`) is a flow. Mixing bare numbers
// with a caller's -g/--grep is an error rather than a second -g.
func splitFlowNumbers(args []string) (others, nums []string, err error) {
	for i, a := range args {
		if isDigits(a) && (i == 0 || !takesValue(args[i-1])) {
			nums = append(nums, a)
			continue
		}
		others = append(others, a)
	}
	if len(nums) > 0 && slices.ContainsFunc(args, isGrepFlag) {
		return nil, nil, fmt.Errorf("brief: bare flow numbers %s cannot be mixed with -g/--grep; use one or the other", strings.Join(nums, " "))
	}
	return others, nums, nil
}

// flowNumbersToGrep replaces bare flow numbers (`disk.e2e.ts 69 70`) with one
// -g pattern of the full names of the tests they name. list returns the tests
// the other args select. A number names a test when its title, or a describe
// title around it, starts with "N. ". No -g regex can tell that from a space
// inside a title, hence the listing.
func flowNumbersToGrep(args []string, list func([]string) ([]reportSpec, error)) ([]string, error) {
	others, nums, err := splitFlowNumbers(args)
	if err != nil {
		return nil, err
	}
	if len(nums) == 0 {
		return args, nil
	}
	specs, err := list(others)
	if err != nil {
		return nil, err
	}
	var names []string
	matched := map[string]bool{}
	for _, sp := range specs {
		for _, n := range nums {
			if !slices.ContainsFunc(sp.titles, func(t string) bool { return strings.HasPrefix(t, n+". ") }) {
				continue
			}
			matched[n] = true
			if !slices.Contains(names, sp.name) {
				names = append(names, sp.name)
			}
		}
	}
	if unmatched := slices.DeleteFunc(nums, func(n string) bool { return matched[n] }); len(unmatched) > 0 {
		return nil, fmt.Errorf("no test or describe title in the listed files match flow number %s", strings.Join(unmatched, " "))
	}
	return append(others, "-g", titlePattern(names...)), nil
}

// listFlows returns the tests that argv, the `playwright test` args up to the
// caller's, selects.
func listFlows(env []string, dir, bin string, argv []string) ([]reportSpec, error) {
	report := reportPath("list")
	defer os.Remove(report)
	if err := listTests(env, dir, bin, argv, report); err != nil {
		return nil, err
	}
	return readSpecs(report), nil
}

// reportPath names a new temp file for the JSON reporter.
func reportPath(kind string) string {
	return filepath.Join(os.TempDir(), fmt.Sprintf("gx-brief-playwright-%s-%d-%d.json", kind, os.Getpid(), time.Now().UnixNano()))
}

// titleAnchor precedes a test title in the string -g is matched against: the
// project, file and titles joined by spaces, or by " › " in some versions, and
// never with ":line:col". A "^" anchor on the title never matches, and a plain
// "› " misses the space form. A title that merely contains "; 158. x" is not
// preceded by either.
const titleAnchor = `(?:\.tsx?|›) `

// playwrightBoolFlags are the `playwright test` flags that take no value, so a
// number after one is not its value. `--debug` counts: its optional mode is a
// word, never a number. Pinned against `playwright test --help`; update it
// when the Playwright version adds a flag.
var playwrightBoolFlags = []string{
	"--debug", "--fail-on-flaky-tests", "--forbid-only", "--fully-parallel", "--headed",
	"--ignore-snapshots", "--last-failed", "--list", "--no-deps", "--pass-with-no-tests",
	"--quiet", "--ui",
}

// takesValue reports whether a number after arg is arg's value.
func takesValue(arg string) bool {
	return strings.HasPrefix(arg, "-") && !slices.Contains(playwrightBoolFlags, arg)
}

// playwrightFileArg matches a test file filter, alone or with ":line[:column]".
var playwrightFileArg = regexp.MustCompile(`\.e2e\.ts(:\d+){0,2}$`)

// refuseBareText rejects a positional argument that is no test file or flow
// number: Playwright reads it as one more file filter, so a bare title runs
// unrelated flows.
func refuseBareText(args []string) error {
	for i, a := range args {
		if strings.HasPrefix(a, "-") || isDigits(a) || playwrightFileArg.MatchString(a) {
			continue
		}
		if i > 0 {
			prev := args[i-1]
			// --debug is in playwrightBoolFlags but has an optional word mode.
			if prev == "--debug" && (a == "inspector" || a == "cli") {
				continue
			}
			// --all is brief's own flag, so playwrightBoolFlags lacks it.
			if takesValue(prev) && prev != "--all" && !strings.Contains(prev, "=") {
				continue
			}
		}
		return fmt.Errorf(`brief: %q is not a test file or flow number; to select flows by title use -g "<title regex>"`, a)
	}
	return nil
}

func isGrepFlag(a string) bool {
	return a == "-g" || a == "--grep" || strings.HasPrefix(a, "--grep=")
}

func isDigits(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

// listedTest is a test line of the list under "N failed" or "N flaky".
type listedTest struct {
	file, pos, name string // pos is "line:column"
	failed          bool
}

// nameAsListed gives each failure block's unit the name the list uses: inside
// test.step the block heading also ends in the step title, which moves to the
// top of the text. at holds each unit's heading position. A listed failure with
// no block is added.
func nameAsListed(units []Unit, at []string, listed []listedTest) []Unit {
	for i := range units {
		u := &units[i]
		name, step := "", ""
		for _, t := range listed {
			// Generated tests share a position, so the longest name that fits wins.
			if t.file != u.Location || t.pos != at[i] || len(t.name) <= len(name) {
				continue
			}
			if rest, ok := strings.CutPrefix(u.Name, t.name); ok && (rest == "" || strings.HasPrefix(rest, " › ")) {
				name, step = t.name, strings.TrimPrefix(rest, " › ")
			}
		}
		if name == "" {
			continue
		}
		u.Name = name
		if step != "" {
			u.Text = strings.TrimSpace(stepTitlePrefix + step + "\n" + u.Text)
		}
	}
	for _, t := range listed {
		if t.failed && !slices.ContainsFunc(units, func(u Unit) bool { return u.Location == t.file && u.Name == t.name }) {
			units = append(units, Unit{Location: t.file, Name: t.name})
		}
	}
	return units
}

var (
	// playwrightFailure matches the heading of a failure block, such as
	// `  1) [chromium] › epics.e2e.ts:12:5 › 2. Epic looks right ───`.
	playwrightFailure = regexp.MustCompile(`^\s+\d+\) (?:\[[^\]]+\] › )?(\S+?):(\d+:\d+) › (.*?)(?: ─+)?\s*$`)
	// playwrightTotals matches the counts that follow the failure blocks.
	playwrightTotals = regexp.MustCompile(`^\s+(\d+) (failed|passed|flaky|skipped|did not run)\b`)
	playwrightCode   = regexp.MustCompile(`^\s*>?\s*\d+ \|`)
	// playwrightMarked captures the line number of the code frame's `>` line.
	playwrightMarked = regexp.MustCompile(`^>\s*(\d+) \|`)
	// playwrightStack captures the file and line of a stack frame, with or
	// without a function name.
	playwrightStack = regexp.MustCompile(`^at (?:.*\()?(.+?):(\d+):\d+\)?$`)
	// playwrightBlocker matches a call-log line that says why an action could
	// not run. "waiting for element to be visible" is not one.
	playwrightBlocker = regexp.MustCompile(`intercepts pointer events|element (?:is not (?:visible|enabled|stable|editable)|is outside of the viewport|was detached)`)
	// playwrightClassAttr is dropped from element tags so the blocker words stay
	// inside the line cap.
	playwrightClassAttr = regexp.MustCompile(` class="[^"]*"`)
	// playwrightListed matches a test line of the list under "N failed", such
	// as `    [chromium] › epics.e2e.ts:12:5 › 2. Epic looks right`.
	playwrightListed = regexp.MustCompile(`^\s+(?:\[[^\]]+\] › )?(\S+?):(\d+:\d+) › (.+?)(?: ─+)?\s*$`)
)

// Parse reads the failure blocks and the counts from the line reporter. Each
// failure keeps only its first error: the text stops at the call log, the code
// frame or the first stack line.
func (Playwright) Parse(out []byte, _ int) Outcome {
	var failures []Unit
	var cur *Unit
	var lines, at []string
	var listed []listedTest
	pos, section := "", "" // of cur's heading, and the last count line
	// marked is the line number of the code frame, stack that of the first frame
	// in the flow file. A code frame can show a helper file, so it counts only
	// when the failure has no stack frame at all.
	marked, stack, anyStack := "", "", false
	closeUnit := func() {
		if cur != nil {
			cur.Text = strings.TrimSpace(strings.Join(lines, "\n"))
			if !anyStack {
				stack = marked
			}
			if stack != "" {
				cur.FailLine = cur.Location + ":" + stack
			}
			failures = append(failures, *cur)
			at = append(at, pos)
			cur = nil
		}
	}
	cut := false
	passed, failed := 0, 0
	listMode := bytes.HasPrefix(out, []byte("Listing tests:"))
	var flows []string
	for l := range strings.SplitSeq(string(bytes.TrimRight(out, "\n")), "\n") {
		l = strings.TrimRight(l, "\r")
		if listMode {
			if m := playwrightListed.FindStringSubmatch(l); m != nil {
				flows = append(flows, m[3])
			}
			continue
		}
		if m := playwrightFailure.FindStringSubmatch(l); m != nil {
			closeUnit()
			cur, lines, cut, section = &Unit{Location: m[1], Name: m[3]}, nil, false, ""
			pos, marked, stack, anyStack = m[2], "", "", false
			continue
		}
		if m := playwrightTotals.FindStringSubmatch(l); m != nil {
			closeUnit()
			n, _ := strconv.Atoi(m[1])
			section = m[2]
			switch section {
			case "passed":
				passed = n
			case "failed":
				failed = n
			}
			continue
		}
		if m := playwrightListed.FindStringSubmatch(l); m != nil && (section == "failed" || section == "flaky") {
			listed = append(listed, listedTest{file: m[1], pos: m[2], name: m[3], failed: section == "failed"})
			continue
		}
		if cur == nil {
			continue
		}
		t := strings.TrimSpace(l)
		// The code frame's marked line names the failing step. It and the stack
		// come after the call log, so both are looked for past the cut too.
		if m := playwrightMarked.FindStringSubmatch(t); cur.Step == "" && m != nil {
			cur.Step, marked = t, m[1]
		}
		// The path comes after the stack: the first one is the shown error's.
		if p, ok := strings.CutPrefix(t, "Error Context: "); ok && cur.ContextPath == "" {
			cur.ContextPath = strings.TrimSpace(p)
		}
		if playwrightBlocker.MatchString(t) {
			cur.Blocker = playwrightClassAttr.ReplaceAllString(strings.TrimPrefix(t, "- "), "")
		}
		if m := playwrightStack.FindStringSubmatch(t); m != nil {
			anyStack = true
			if stack == "" && filepath.Base(m[1]) == filepath.Base(cur.Location) {
				stack = m[2]
			}
		}
		if cut {
			continue
		}
		if t == "Call log:" || strings.HasPrefix(t, "at ") || playwrightCode.MatchString(l) {
			cut = true
			continue
		}
		lines = append(lines, strings.TrimPrefix(l, "    "))
	}
	closeUnit()
	failures = nameAsListed(failures, at, listed)
	if len(flows) > 0 {
		return Outcome{Listing: flows}
	}
	if passed+failed == 0 && len(failures) == 0 {
		return Outcome{}
	}
	// The line reporter names only the failing tests.
	var ran []string
	for _, u := range failures {
		ran = append(ran, u.String())
	}
	return Outcome{Units: passed + failed, Summary: fmt.Sprintf("%d tests", passed+failed), Failures: failures, Tests: ran}
}

// RerunArgs keeps the caller's flags and replaces every filter (files, flow
// numbers, -g) with the failing files and one -g of the failing titles.
func (Playwright) RerunArgs(args []string, failures []Unit) []string {
	var names, files []string
	for _, u := range failures {
		if u.Kind != KindTest {
			continue
		}
		if !slices.Contains(names, u.Name) {
			names = append(names, u.Name)
		}
		if !slices.Contains(files, u.Location) {
			files = append(files, u.Location)
		}
	}
	if len(names) == 0 {
		return nil
	}
	args, _ = stripFlag(args, true, "g", "grep")
	// With every -g gone, there is no mix to refuse.
	others, _, _ := splitFlowNumbers(args)
	var kept []string
	for _, a := range others {
		if a != "--all" && !playwrightFileArg.MatchString(a) {
			kept = append(kept, a)
		}
	}
	return append(append(kept, files...), "-g", titlePattern(names...))
}

// titlePattern matches exactly the named tests, as the line reporter names
// them. It ends at the title with `$` but has no `^`: see titleAnchor for what
// -g is matched against. A describe title is followed by " › " in a name
// and by a space in some versions' match string.
func titlePattern(names ...string) string {
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = strings.ReplaceAll(regexp.QuoteMeta(n), " › ", "(?: | › )")
	}
	alt := strings.Join(quoted, "|")
	if len(quoted) > 1 {
		alt = "(" + alt + ")"
	}
	return titleAnchor + alt + "$"
}

func (Playwright) SplitTestName(name string) (string, string) {
	return splitByRe(nodeTestNameRe, name)
}

const playwrightFileMarker = ".e2e."

// The web UI is built here, not left to Plan, so that a signal ends the build.
func (Playwright) prepareBase(o Options) error {
	dir, _ := playwrightRunDir(o.Dir, o.Args)
	if err := installDeps(dir, o); err != nil {
		return err
	}
	return buildMissingDist(o.Env, dir, o.Stop)
}

func (Playwright) MissingOnBase(callerDir, baseDir string, args []string) ([]string, bool) {
	callerDir, _ = playwrightRunDir(callerDir, args)
	baseDir, _ = playwrightRunDir(baseDir, args)
	// A playwright file may be named relative to the test dir.
	return missingFiles(callerDir, baseDir, testFileArgs(args, playwrightFileMarker), "", "e2e")
}

func (Playwright) ArgNames(args []string) []string {
	return nodeArgNames(args, []string{playwrightFileMarker}, "-g", "--grep")
}

func (Playwright) FailedNames(failures []Unit) []string { return nodeFailedNames(failures) }

// NarrowArgs runs one test. Bare flow numbers become a -g first, then every
// -g is replaced.
func (Playwright) NarrowArgs(args []string, test string) []string {
	args, _, err := splitFlowNumbers(args)
	if err != nil {
		return nil
	}
	re, _ := stripFlag(args, true, "g", "grep")
	return append(re, "-g", titlePattern(test))
}
