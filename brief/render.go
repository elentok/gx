package brief

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// Limits shared by every tool's failure report.
const (
	maxUnitLines = 10  // lines of text shown per failure unit
	maxLineChars = 300 // longer lines are cut
	maxFullUnits = 5   // units shown with text; the rest are listed by name
	maxNamedOnly = 20  // units listed by name only; the rest are counted
	// maxJSFirstLineChars cuts the first line of a JS failure, which holds the
	// whole asserted value.
	maxJSFirstLineChars = 2000
)

// UnitKind says what failed. The zero value is a failing test.
type UnitKind int

const (
	KindTest          UnitKind = iota
	KindBuildFailed            // a package that fails to build
	KindPackageFailed          // a package that fails without a failing test
	KindFileFailed             // a file that fails without a failing test
)

// label is the heading of a unit that is not a test; tests use their name.
func (k UnitKind) label() string {
	switch k {
	case KindBuildFailed:
		return "build failed"
	case KindPackageFailed:
		return "package failed"
	case KindFileFailed:
		return "file failed"
	}
	return ""
}

// Unit is one failure: a failing test, or a package or file that fails as a whole.
// Field order is the display order: location, name, text.
type Unit struct {
	Location string // package (or file, for tools that report files)
	Name     string // test name; the location again for a non-test kind
	Text     string
	Kind     UnitKind
	// Step and FailLine are apart from Text so the line cap cannot drop them.
	Step        string // source line that failed, as the tool marks it
	FailLine    string // "file:line" of the failure in the test's own file
	Blocker     string // last call-log line that says why an action was blocked
	ContextPath string // error-context file this run names, relative to the run dir
	// ErrorLed says that Text holds only what the tool marks as the test's error
	// messages, and Rest the other output of the test.
	ErrorLed bool
	Rest     string
}

// FullText is everything the failure holds, what says it failed first.
func (u Unit) FullText() string {
	if u.Rest == "" {
		return u.Text
	}
	return u.Text + "\n" + u.Rest
}

// FirstErrorLine is FirstErrorLine of the text, except that an error-led text
// starts with its first error and needs no search.
func (u Unit) FirstErrorLine() string {
	if u.ErrorLed {
		return firstLine(u.Text)
	}
	return FirstErrorLine(u.Text)
}

// String names the failure on one line: `package.TestName` for a test, the
// location and what failed otherwise.
func (u Unit) String() string {
	if u.Kind != KindTest {
		return u.Location + " " + u.Kind.label()
	}
	return u.Location + "." + u.Name
}

// renderUnits prints the units under their location. Units of one location
// must be adjacent.
func renderUnits(w io.Writer, units []Unit) { renderUnitsMax(w, units, maxFullUnits) }

// renderUnitsMax is renderUnits with the number of units shown with text
// chosen by the caller.
func renderUnitsMax(w io.Writer, units []Unit, maxFull int) {
	renderUnitsWith(w, units, maxFull, func(Unit) string { return "" }, nil)
}

// renderUnitsWith is renderUnitsMax that also calls after(unit) right below the
// text of each unit shown with text. Units listed by name only get no call.
// Every cut notice of a unit names hint(unit), where its full text is.
func renderUnitsWith(w io.Writer, units []Unit, maxFull int, hint func(Unit) string, after func(Unit)) {
	dumpUnder := map[string]string{} // message to the first test that failed with it
	renderUnitsText(w, units, maxFull, after, func(u Unit) []string {
		log := hint(u)
		if u.ErrorLed {
			return errorText(u, log)
		}
		message, dump := splitDOMDump(u)
		out := limitText(message, log)
		first := 0
		if len(out) > 1 && strings.HasPrefix(out[0], stepTitlePrefix) {
			first = 1
		}
		if len(out) > 0 {
			out[first] = u.CutFirstLine(out[first], log)
		}
		if dump == nil {
			return out
		}
		if first, ok := dumpUnder[message]; ok {
			return append(out, "[same message: DOM dump under "+first+"]")
		}
		dumpUnder[message] = u.String()
		for _, l := range dump[:min(len(dump), maxDumpLines)] {
			out = append(out, cutLine(l, log))
		}
		if n := len(dump) - maxDumpLines; n > 0 {
			out = append(out, cutNotice(n, "lines", log))
		}
		return out
	})
}

// CutFirstLine cuts l, the first line of u's failure, when u is a JS or TS one.
// Other tools' first lines stay whole.
func (u Unit) CutFirstLine(l, log string) string {
	if !jsFile.MatchString(u.Location) {
		return l
	}
	return cutLineAt(l, maxJSFirstLineChars, log)
}

// errorText is limitText for an error-led unit: its error lines from the first
// one on, so an earlier assertion is never dropped for a later line.
func errorText(u Unit, log string) []string {
	lines := strings.Split(u.Text, "\n")
	shown := min(len(lines), 1+maxContextLines)
	out := []string{lines[0]}
	for _, l := range lines[1:shown] {
		out = append(out, cutLine(l, log))
	}
	cut := len(lines) - shown
	if u.Rest != "" {
		cut += len(DropNoise(strings.Split(u.Rest, "\n")))
	}
	if cut > 0 {
		out = append(out, cutNotice(cut, "lines", log))
	}
	return out
}

// domDumpStart matches the first line of the DOM that Testing Library appends to
// its message. A `<body />` in its list of roles is not one.
var domDumpStart = regexp.MustCompile(`(?m)^\s*(Ignored nodes:.*|<body>?)$`)

// jsFile matches the location of a test that can fail with a DOM dump.
var jsFile = regexp.MustCompile(`\.[cm]?[jt]sx?$`)

// splitDOMDump splits a failure's text into its message and the lines of the DOM
// dump after it. Without a dump, or a message before it, the message is the whole
// text.
func splitDOMDump(u Unit) (message string, dump []string) {
	loc := domDumpStart.FindStringIndex(u.Text)
	if loc == nil || !jsFile.MatchString(u.Location) {
		return u.Text, nil
	}
	message = strings.TrimSpace(u.Text[:loc[0]])
	if message == "" {
		return u.Text, nil
	}
	return message, strings.Split(strings.TrimLeft(u.Text[loc[0]:], "\n"), "\n")
}

// StripANSI removes color codes from s.
func StripANSI(s string) string { return ansiEscape.ReplaceAllString(s, "") }

// stripANSI removes color codes from the text of what a tool found.
func stripANSI(o *Outcome) {
	strip := func(s *string) { *s = StripANSI(*s) }
	strip(&o.Unhandled)
	for i := range o.Failures {
		u := &o.Failures[i]
		strip(&u.Text)
		strip(&u.Rest)
		strip(&u.Step)
		strip(&u.Blocker)
	}
	for i := range o.Logs {
		strip(&o.Logs[i].Text)
	}
}

// cutNotice is the bracketed note where text was cut: it says how much, and
// where the full text is.
func cutNotice(n int, what, log string) string {
	if log == "" {
		return fmt.Sprintf("[%d more %s cut, search the log]", n, what)
	}
	return fmt.Sprintf("[%d more %s cut, search the log: %s]", n, what, log)
}

// sharedCause returns one of the units, when there are more units than fit with
// text and they all fail alike: same text at the same step.
func sharedCause(units []Unit, maxFull int) (Unit, bool) {
	if len(units) <= maxFull || units[0].Text == "" {
		return Unit{}, false
	}
	for _, u := range units {
		if u.Text != units[0].Text || u.Step != units[0].Step || u.Kind != KindTest {
			return Unit{}, false
		}
	}
	return units[0], true
}

// renderUnitsText is renderUnitsWith with the text lines of a unit chosen by
// the caller; gx brief failures passes an untrimmed one.
func renderUnitsText(w io.Writer, units []Unit, maxFull int, after func(Unit), text func(Unit) []string) {
	grouped, counts := collapseUnits(units)
	// Repeats with a failing line count once, so a repeated flow keeps its name.
	alike := units
	if len(units) > 0 && units[0].FailLine != "" {
		alike = grouped
	}
	if cause, ok := sharedCause(alike, maxFull); ok {
		fmt.Fprintf(w, "%d tests failed with the same cause:\n", len(alike))
		for _, l := range text(cause) {
			fmt.Fprintf(w, "  %s\n", l)
		}
		renderStep(w, "  ", cause)
		return
	}
	units = grouped
	prev := ""
	for i, u := range units[:min(len(units), maxFull+maxNamedOnly)] {
		if i == 0 || u.Location != prev {
			fmt.Fprintln(w, u.Location)
			prev = u.Location
		}
		head := u.Name
		if u.Kind != KindTest {
			head = u.Kind.label()
		}
		if counts[i] > 1 {
			head += fmt.Sprintf(" (x%d)", counts[i])
		}
		// With its text printed, only a test unit takes it: a timeout's first
		// file:line is an earlier log line, not where the test stuck.
		named := i >= maxFull
		if named || u.Kind == KindTest && !strings.HasPrefix(u.Text, goTimeoutPanic) {
			if loc := unitFileLine(u); loc != "" {
				head += " " + loc
			}
		}
		fmt.Fprintf(w, "  %s\n", head)
		if named {
			continue
		}
		for _, l := range text(u) {
			fmt.Fprintf(w, "    %s\n", l)
		}
		renderStep(w, "    ", u)
		if after != nil {
			after(u)
		}
	}
	switch more := len(units) - maxFull; {
	case more > maxNamedOnly:
		fmt.Fprintf(w, "%d more failures: %d listed by name only, %d not listed; see the log for their text\n", more, maxNamedOnly, more-maxNamedOnly)
	case more > 0:
		fmt.Fprintf(w, "%d more failures are listed by name only; see the log for their text\n", more)
	}
}

// unitFileLine is the file:line a unit's head line shows; empty when its text
// holds none.
func unitFileLine(u Unit) string {
	re := goFileLine
	if u.Kind == KindBuildFailed {
		re = goBuildFileLine
	}
	src := u.Text
	if l := u.FirstErrorLine(); u.Kind == KindTest && re.MatchString(l) {
		src = l
	}
	return re.FindString(src)
}

func renderStep(w io.Writer, indent string, u Unit) {
	if u.Step != "" {
		fmt.Fprintf(w, "%sstep: %s\n", indent, u.Step)
	}
	if r := []rune(u.Blocker); len(r) > maxLineChars {
		// The ending names the blocker, so the middle goes.
		keep := maxLineChars - 1
		u.Blocker = string(r[:keep/2]) + "…" + string(r[len(r)-(keep-keep/2):])
	}
	if u.Blocker != "" {
		fmt.Fprintf(w, "%sblocked by: %s\n", indent, u.Blocker)
	}
}

// maxSlowest is how many of the slowest tests renderSlowest prints.
const maxSlowest = 5

// renderSlowest prints the slowest tests, one `<seconds>s  <name>` line each,
// or `x<runs>, max <seconds>s  <name>` for a test that ran more than once.
// Playwright lists them on every run, go test on a failed or -v one, where it
// also marks the failed tests (the names in failed). It prints nothing when
// there are no durations.
func renderSlowest(tool Tool, w io.Writer, o Outcome, failed []string, goList bool) {
	// The ContextReader check is a stand-in for "is playwright".
	_, playwright := tool.(ContextReader)
	_, goTest := tool.(GoTest)
	if !playwright && !(goTest && goList) {
		return
	}
	durations := o.TestDurations
	names := slices.SortedFunc(maps.Keys(durations), func(a, b string) int {
		return cmp.Or(cmp.Compare(durations[b], durations[a]), cmp.Compare(a, b))
	})
	for _, n := range names[:min(maxSlowest, len(names))] {
		if runs := o.TestRuns[n]; runs > 1 {
			fmt.Fprintf(w, "x%d, max ", runs)
		}
		mark := ""
		if goTest && slices.Contains(failed, n) {
			mark = "  FAIL"
		}
		fmt.Fprintf(w, "%.1fs  %s%s\n", float64(durations[n])/1000, n, mark)
	}
}

// Limits of the t.Log output of a -v run.
const (
	maxLogLines = maxUnitLines // per test
	maxAllLogs  = 6 * maxUnitLines
)

// renderLogs prints what each test logged, for a -v run.
func renderLogs(w io.Writer, logs []Unit, log string) {
	left := maxAllLogs
	for i, u := range logs {
		if left == 0 {
			fmt.Fprintln(w, cutNotice(len(logs)-i, "tests with logs", log))
			return
		}
		fmt.Fprintln(w, u.String())
		lines := strings.Split(u.Text, "\n")
		shown := min(len(lines), maxLogLines, left)
		for _, l := range lines[:shown] {
			fmt.Fprintf(w, "  %s\n", cutLine(l, log))
		}
		if shown < len(lines) {
			fmt.Fprintf(w, "  %s\n", cutNotice(len(lines)-shown, "lines", log))
		}
		left -= shown
	}
}

// renderSnapshot prints where u failed (the failing line, else the line that
// declares the test), then an excerpt of its page snapshot, if it has one.
func renderSnapshot(w io.Writer, o Outcome, u Unit) {
	key := contextKey(u.Location, u.Name)
	ref := o.Refs[key]
	// Without a path of its own, a block falls back to the name's single file.
	if p, ok := matchContextPath(ref.Paths, u.ContextPath); ok {
		ref.Context, key = p, p
	}
	switch {
	case u.FailLine != "":
		fmt.Fprintf(w, "  failed at: %s\n", u.FailLine)
	case ref.Line != "":
		fmt.Fprintf(w, "  at: %s\n", ref.Line)
	}
	if ref.Context != "" {
		fmt.Fprintf(w, "  error-context: %s\n", ref.Context)
	}
	lines := snapshotExcerpt(u.Text, o.Contexts[key])
	if len(lines) == 0 {
		return
	}
	fmt.Fprintf(w, "  snapshot for %s:\n", u.Name)
	for _, l := range lines {
		fmt.Fprintf(w, "    %s\n", l)
	}
}

// matchContextPath finds the absolute report path a block's relative one names.
func matchContextPath(paths []string, printed string) (string, bool) {
	i := slices.IndexFunc(paths, func(p string) bool { return printed != "" && strings.HasSuffix(p, "/"+printed) })
	if i < 0 {
		return "", false
	}
	return paths[i], true
}

// goFileLine finds the first file:line of a Go test failure in its output.
var goFileLine = regexp.MustCompile(`[\w.-]+_test\.go:\d+`)

// goBuildFileLine finds the first file:line of a compiler error, which can be
// in any .go file, not only a test file.
var goBuildFileLine = regexp.MustCompile(`[\w.-]+\.go:\d+`)

// repeats reports whether b is another occurrence of a. A unit with a step and
// a failing line is one by test, line and step: its text can differ per run (ids
// in an error). Any other unit must be equal.
func repeats(a, b Unit) bool {
	b.Blocker = a.Blocker
	b.ContextPath = a.ContextPath
	if a.Step != "" && a.FailLine != "" {
		b.Text = a.Text
	}
	return a == b
}

// collapseUnits merges repeated units, as -count=N and --repeat-each make them,
// and returns how many times each kept unit occurred. A repeat joins the first
// occurrence, so units of one location stay adjacent.
func collapseUnits(units []Unit) ([]Unit, []int) {
	var out []Unit
	var counts []int
	for _, u := range units {
		if i := slices.IndexFunc(out, func(first Unit) bool { return repeats(first, u) }); i >= 0 {
			counts[i]++
			continue
		}
		out = append(out, u)
		counts = append(counts, 1)
	}
	return out, counts
}

// assertionLine matches the line that says what a test asserted: a Go
// file_test.go:NN: line, or a vitest assertion error or Expected/Received line.
var assertionLine = regexp.MustCompile(`[\w.-]+_test\.go:\d+:|AssertionError|^\s*(Expected|Received)\b`)

// actWarningStart and actWarningEnd bracket the React act() warning block,
// which spans blank lines and a code sample.
const (
	actWarningStart = "not wrapped in act("
	actWarningEnd   = "wrap-tests-with-act"
)

// goTestAssertion starts a message go test attributes to a test line. A
// compiler error has a column after the line number, so it does not match.
var goTestAssertion = regexp.MustCompile(`^\s*[\w.-]+_test\.go:\d+:(\s|$)`)

// goLogPrefix is the position t.Log puts before a message.
var goLogPrefix = regexp.MustCompile(`^[\w.-]+\.go:\d+: `)

// isJSONLogLine reports whether l is a structured server-log line, also one a
// test logged behind its own file:line.
func isJSONLogLine(l string) bool {
	l = goLogPrefix.ReplaceAllString(strings.TrimSpace(l), "")
	return strings.HasPrefix(l, `{"`) && (strings.Contains(l, `"level"`) || strings.Contains(l, `"msg"`))
}

// DropNoise removes server-log JSON lines and React act() warning blocks,
// which bury the failing assertion. The full text stays in the log.
func DropNoise(lines []string) []string {
	var out []string
	inAct := false
	for _, l := range lines {
		switch {
		case inAct:
			inAct = !strings.Contains(l, actWarningEnd)
		case strings.Contains(l, actWarningStart):
			inAct = !strings.Contains(l, actWarningEnd)
		case isJSONLogLine(l):
		default:
			out = append(out, l)
		}
	}
	return out
}

// maxContextLines is how many lines follow the assertion line.
const maxContextLines = 3

// focus drops log noise and starts at the assertion line when there is one: the
// last go test message, since earlier ones are often t.Log lines, else the
// first assertion. A timeout unit is already short and is kept whole.
func focus(lines []string) (_ []string, found bool) {
	lines = DropNoise(lines)
	if len(lines) > 0 && strings.HasPrefix(lines[0], goTimeoutPanic) {
		return lines, false
	}
	for i, l := range slices.Backward(lines) {
		if goTestAssertion.MatchString(l) {
			return lines[i:], true
		}
	}
	if i := slices.IndexFunc(lines, assertionLine.MatchString); i >= 0 {
		return lines[i:], true
	}
	return lines, false
}

// TrimTail applies the failure-report trimming to the last lines of a log:
// noise goes, and a tail that holds an assertion line shrinks to it plus
// maxContextLines. Any other tail keeps all its lines.
func TrimTail(lines []string) []string {
	lines, found := focus(lines)
	if found {
		lines = lines[:min(len(lines), 1+maxContextLines)]
	}
	return lines
}

// DiagnosticLines keeps the first line of each compiler diagnostic: `info:`
// lines and indented continuations go, and each line is cut at maxLineChars.
func DiagnosticLines(lines []string) []string {
	var out []string
	for _, l := range lines {
		if strings.TrimSpace(l) == "" || l[0] == ' ' || l[0] == '\t' || strings.HasPrefix(l, "info:") {
			continue
		}
		if r := []rune(l); len(r) > maxLineChars {
			l = string(r[:maxLineChars-1]) + "…"
		}
		out = append(out, l)
	}
	return out
}

// FirstErrorLine is the line of a failure's text that says what failed: the
// assertion line, else the first non-blank line after log noise. Empty when
// there is none.
func FirstErrorLine(text string) string {
	lines, _ := focus(strings.Split(text, "\n"))
	for _, l := range lines {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return ""
}

// stepTitlePrefix starts the text line that names a failed Playwright test.step.
const stepTitlePrefix = "in step: "

// limitText drops log noise, then returns the assertion line and at most
// maxContextLines after it. Text without an assertion line gets its first
// maxUnitLines. Each line is cut at maxLineChars, with a notice line wherever
// text was cut.
func limitText(text, log string) []string {
	if text == "" {
		return nil
	}
	// focus would drop the step title above an Expected line.
	if title, rest, _ := strings.Cut(text, "\n"); strings.HasPrefix(title, stepTitlePrefix) {
		return append([]string{title}, limitText(rest, log)...)
	}
	lines, found := focus(strings.Split(text, "\n"))
	limit := maxUnitLines
	if found {
		limit = 1 + maxContextLines
	}
	var out []string
	for i, l := range lines {
		if i == limit {
			out = append(out, cutNotice(len(lines)-limit, "lines", log))
			break
		}
		// The first line is the assertion or error, the message the reader
		// needs (a guard's whole finding); only the lines after it are cut.
		if i > 0 {
			l = cutLine(l, log)
		}
		out = append(out, l)
	}
	return out
}

// maxDumpLines is how many lines of a DOM dump a report shows.
const maxDumpLines = 4

// cutLine cuts a line at maxLineChars, with a notice where it was cut.
func cutLine(l, log string) string { return cutLineAt(l, maxLineChars, log) }

// cutLineAt is cutLine with the limit chosen by the caller.
func cutLineAt(l string, limit int, log string) string {
	if r := []rune(l); len(r) > limit {
		return string(r[:limit]) + cutNotice(len(r)-limit, "chars", log)
	}
	return l
}

var (
	ansiEscape = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)
	// buildNoise matches vite output that buries the error: asset sizes,
	// chunk-size warnings and their hints.
	buildNoise = regexp.MustCompile(`^(dist/|\(!\)|- |\s*$)`)
	errorLine  = regexp.MustCompile(`(?i)\berror\b|\bfailed\b|\bFAIL\b|✘|×|Expected|Received|Test timeout`)
)

// rawHead prints the part of unparsed output that matters: from the first
// error line on, or the last lines when none looks like an error. ANSI codes
// and build noise are dropped first.
func rawHead(w io.Writer, out []byte, log string) {
	var lines []string
	for l := range strings.SplitSeq(ansiEscape.ReplaceAllString(string(out), ""), "\n") {
		if !buildNoise.MatchString(strings.TrimRight(l, "\r")) {
			lines = append(lines, l)
		}
	}
	if i := slices.IndexFunc(lines, errorLine.MatchString); i >= 0 {
		lines = lines[i:]
	} else if len(lines) > maxUnitLines {
		lines = lines[len(lines)-maxUnitLines:]
	}
	for _, l := range limitText(strings.Join(lines, "\n"), log) {
		fmt.Fprintln(w, l)
	}
}

// maxRerunChars caps the rerun command; a run with many failures would
// otherwise print a name filter of thousands of characters.
const maxRerunChars = 1000

// printRerun prints the copy-ready command that re-runs only the failures.
// Past the cap it re-runs the largest prefix of failures that fits, since the
// long part is one name-filter argument that cannot be sliced.
func printRerun(w io.Writer, tool Tool, cDir string, baseArgs, callerArgs []string, failures []Unit) {
	build := func(n int) string {
		re := tool.RerunArgs(callerArgs, failures[:n])
		if re == nil {
			return ""
		}
		return rerunLine(tool.Name(), cDir, slices.Concat(baseArgs, re))
	}
	line := build(len(failures))
	if line == "" || len(line) <= maxRerunChars {
		if line != "" {
			fmt.Fprintln(w, line)
		}
		return
	}
	n := sort.Search(len(failures), func(i int) bool { return len(build(i+1)) > maxRerunChars })
	if n == 0 {
		fmt.Fprintln(w, "too many failing tests to list a re-run command; use `gx brief failures <log> <test>` for one")
		return
	}
	fmt.Fprintf(w, "%s\n(first %d of %d failing tests; use `gx brief failures <log> <test>` for the rest)\n", build(n), n, len(failures))
}

// rerunLine builds the copy-ready command for the given rerun args.
func rerunLine(tool string, cDir string, args []string) string {
	return "re-run only the failing tests: " + CommandLine(tool, cDir, args)
}

// CommandLine is a `gx brief` call quoted for the shell.
func CommandLine(tool string, cDir string, args []string) string {
	parts := []string{"gx", "brief"}
	if cDir != "" {
		parts = append(parts, "-C", shellQuote(cDir))
	}
	parts = append(parts, tool)
	for _, a := range args {
		parts = append(parts, shellQuote(a))
	}
	return strings.Join(parts, " ")
}

func shellQuote(s string) string {
	if s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_./=:,@%+") == "" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
