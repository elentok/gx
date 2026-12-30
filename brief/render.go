package brief

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/elentok/gx/brief/failname"
	"github.com/elentok/gx/brief/gooutput"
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
	maxGoFirstLineChars = 800 // a longer Go message keeps its head and tail
	goHeadChars         = 500
	goTailChars         = 300
	maxExpectLines      = 40 // lines a Playwright failure keeps after its assertion line
)

// UnitKind says what failed. The zero value is a failing test.
type UnitKind int

const (
	KindTest          UnitKind = iota
	KindBuildFailed            // a package that fails to build
	KindPackageFailed          // a package that fails without a failing test
	KindFileFailed             // a file that fails without a failing test
)

func (k UnitKind) label() string {
	return [...]string{KindBuildFailed: failname.BuildFailed, KindPackageFailed: failname.PackageFailed, KindFileFailed: failname.FileFailed}[k]
}

// Unit is one failure: a failing test, or a package or file that fails as a whole.
// Field order is the display order: location, name, text.
type Unit struct {
	Location string // package (or file, for tools that report files)
	Name     string // test name; the location again for a non-test kind
	Text     string
	Kind     UnitKind
	// Step and FailLine are apart from Text so the line cap cannot drop them.
	Step     string // source line that failed, as the tool marks it
	FailLine string // "file:line" of the failure in the test's own file
	Blocker  string // last call-log line that says why an action was blocked
	// ErrorLed says that Text holds only what the tool marks as the test's error
	// messages, and Rest the other output of the test.
	ErrorLed bool
	Rest     string
	// Tool, Count and HeadLoc come from a gx check log heading: the tool of its
	// FAIL section, the (xN) repeat count and the file:line after the name.
	Tool    string
	Count   int
	HeadLoc string
	LogPath string // per-tool brief log the check log names after the unit's section
	Detail
}

// Detail is what only some failures carry.
type Detail struct {
	ContextPath string // error-context file this run names, relative to the run dir
	OutputOf    string // ancestor test whose output Text holds, for a subtest that printed none
	// Unfinished names the tests a failed package started and never finished,
	// joined by ", ". It is apart from Text so the line cap cannot drop it.
	Unfinished string
	CutOff     string // report line naming the hang kill that ended the package
	Finding    bool   // a file's type or lint findings, not a test
}

// NoteLines are the report lines under a failed package's heading.
func (u Unit) NoteLines() []string {
	var lines []string
	if u.CutOff != "" {
		lines = append(lines, u.CutOff)
	}
	if u.Unfinished != "" {
		lines = append(lines, unfinishedPrefix+u.Unfinished)
	}
	return lines
}

const (
	unfinishedPrefix = "started and never finished: "
	cutOffPrefix     = "cut off: "
)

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

func (u Unit) String() string {
	if u.Kind != KindTest {
		return u.Location + " " + u.Kind.label()
	}
	if u.Location == "" { // a failure that no test carries
		return u.Name
	}
	return u.Location + "." + u.Name
}

// renderUnits needs the units of one location adjacent.
func renderUnits(w io.Writer, units []Unit) { renderUnitsMax(w, units, maxFullUnits) }

func renderUnitsMax(w io.Writer, units []Unit, maxFull int) {
	renderUnitsWith(w, units, maxFull, func(Unit) string { return "" }, nil)
}

// renderOpts choose how renderUnitsText prints units.
type renderOpts struct {
	maxFull int // units shown with text
	// hint names where a unit's full text is, for its cut notices.
	hint func(Unit) string
	// allHint is the command that prints every failure's text, named when units
	// are listed by name only; empty says to see the log.
	allHint string
	// after is called below the text of each unit shown with text.
	after   func(Unit)
	context int // lines kept after the assertion line; 0 means maxContextLines
	// text gives the text lines of a unit; gx brief failures passes an untrimmed one.
	text func(Unit) []string
}

// renderUnitsWith is renderUnitsMax that also calls after(unit) below the text
// of each unit shown with text. A cut notice names hint(unit), where the full
// text is.
func renderUnitsWith(w io.Writer, units []Unit, maxFull int, hint func(Unit) string, after func(Unit)) {
	renderUnitsTrimmed(w, units, renderOpts{maxFull: maxFull, hint: hint, after: after})
}

// renderUnitsTrimmed is renderUnitsWith with the options chosen by the caller;
// o.text is set here.
func renderUnitsTrimmed(w io.Writer, units []Unit, o renderOpts) {
	seen := map[string]string{} // message and step to the first test that failed with them
	o.text = func(u Unit) []string {
		log := o.hint(u)
		message, dump := u.Text, []string(nil)
		var out []string
		if u.ErrorLed {
			out = errorText(u, log)
		} else {
			message, dump = splitDOMDump(u)
			out = limitText(message, log, cmp.Or(o.context, maxContextLines))
		}
		first := 0
		if len(out) > 1 && strings.HasPrefix(out[0], stepTitlePrefix) {
			first = 1
		}
		if len(out) > 0 {
			out[first] = u.CutFirstLine(out[first], log)
		}
		switch {
		case dump == nil:
		case fitsNotice(strings.Join(dump, "\n"), len(dump), "DOM dump lines", log):
			out = append(out, dump...)
		default:
			out = append(out, cutNotice(len(dump), "DOM dump lines", log))
		}
		if u.Kind != KindTest || u.Finding || message == "" {
			return out
		}
		key := goPosition.ReplaceAllString(message, "") + "\x00" + u.Step
		if firstTest, ok := seen[key]; ok {
			same := "[same message as " + firstTest + "]"
			if utf8.RuneCountInString(strings.Join(out, "\n")) > utf8.RuneCountInString(same) {
				return []string{same}
			}
		} else {
			seen[key] = u.String()
		}
		return out
	}
	renderUnitsText(w, units, o)
}

var goPosition = regexp.MustCompile(`^\s*[\w.-]+_test\.go:\d+:\s*`)

// CutFirstLine cuts l, the first line of u's failure: a JS one at its end, a Go
// test message from its middle.
func (u Unit) CutFirstLine(l, log string) string {
	if jsFile.MatchString(u.Location) {
		return cutLineAt(l, maxJSFirstLineChars, log)
	}
	r := []rune(l)
	if len(r) <= maxGoFirstLineChars || !goTestAssertion.MatchString(l) {
		return l
	}
	hidden := r[goHeadChars : len(r)-goTailChars]
	if fitsNotice(string(hidden), len(hidden), "chars", log) {
		return l
	}
	return string(r[:goHeadChars]) + cutNotice(len(hidden), "chars", log) + string(r[len(r)-goTailChars:])
}

// errorText is limitText for an error-led unit: its error lines from the first
// one on, so an earlier assertion is never dropped for a later line.
func errorText(u Unit, log string) []string {
	lines := strings.Split(u.Text, "\n")
	shown := min(len(lines), 1+maxContextLines)
	var rest []string
	if u.Rest != "" {
		rest = DropNoise(strings.Split(u.Rest, "\n"))
	}
	hidden := slices.Concat(lines[shown:], rest)
	if fitsLines(hidden, log) {
		lines, hidden = slices.Concat(lines, rest), nil
		shown = len(lines)
	}
	out := []string{lines[0]}
	for _, l := range lines[1:shown] {
		out = append(out, cutLine(l, log))
	}
	if len(hidden) > 0 {
		out = append(out, cutNotice(len(hidden), "lines", log))
	}
	return out
}

// domDumpStart matches the first line of the DOM that Testing Library appends to
// its message. A `<body />` in its list of roles is not one.
var domDumpStart = regexp.MustCompile(`(?m)^\s*(Ignored nodes:.*|<body>?)$`)

var jsFile = regexp.MustCompile(`\.[cm]?[jt]sx?$`)

// splitDOMDump splits a failure's text into its message and the DOM dump lines
// after it. Without a dump, or a message before it, the message is the text.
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

// cutNotice is the bracketed note where text was cut.
func cutNotice(n int, what, log string) string {
	if log == "" {
		return fmt.Sprintf("[%d more %s cut, search the log]", n, what)
	}
	return fmt.Sprintf("[%d more %s cut, search the log: %s]", n, what, log)
}

// fitsNotice reports whether the hidden text is no longer than its notice.
func fitsNotice(hidden string, n int, what, log string) bool {
	return utf8.RuneCountInString(hidden) <= utf8.RuneCountInString(cutNotice(n, what, log))
}

// fitsLines is fitsNotice for hidden lines.
func fitsLines(hidden []string, log string) bool {
	return fitsNotice(strings.Join(hidden, "\n"), len(hidden), "lines", log)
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

// renderUnitsText prints units with the text lines o.text gives.
func renderUnitsText(w io.Writer, units []Unit, o renderOpts) {
	maxFull, text, after := o.maxFull, o.text, o.after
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
		if n := max(counts[i], u.Count); n > 1 {
			head += fmt.Sprintf(" (x%d)", n)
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
		for _, l := range u.NoteLines() {
			fmt.Fprintf(w, "    %s\n", l)
		}
		if named {
			continue
		}
		if u.OutputOf != "" {
			fmt.Fprintf(w, "    (output of parent %s)\n", u.OutputOf)
		}
		for _, l := range text(u) {
			fmt.Fprintf(w, "    %s\n", l)
		}
		renderStep(w, "    ", u)
		if after != nil {
			after(u)
		}
	}
	forText := "see the log for their text"
	if o.allHint != "" {
		forText = "run `" + o.allHint + "` for their text"
	}
	switch more := len(units) - maxFull; {
	case more > maxNamedOnly:
		fmt.Fprintf(w, "%d more failures: %d listed by name only, %d not listed; %s\n", more, maxNamedOnly, more-maxNamedOnly, forText)
	case more > 0:
		fmt.Fprintf(w, "%d more failures are listed by name only; %s\n", more, forText)
	}
}

// unitFileLine is the file:line a unit's head line shows, if its text has one.
func unitFileLine(u Unit) string {
	if u.HeadLoc != "" {
		return u.HeadLoc
	}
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

const maxSlowest = 5

// renderSlowest prints the slowest tests, one `<seconds>s  <name>` line each,
// or `x<runs>, max <seconds>s  <name>` for a repeated test. Playwright lists
// them on every run, go test on a failed or -v one, and marks the tests named
// in failed. A nil tool (Repeat's merged outcome) lists them for any tool.
func renderSlowest(tool Tool, w io.Writer, o Outcome, failed []string, goList bool) {
	_, playwright := tool.(ContextReader)
	_, goTest := tool.(GoTest)
	if tool != nil && !playwright && !(goTest && goList) {
		return
	}
	durations := o.TestDurations
	names := slices.SortedFunc(maps.Keys(durations), func(a, b string) int {
		return cmp.Or(cmp.Compare(durations[b], durations[a]), cmp.Compare(a, b))
	})
	if len(names) > 0 {
		fmt.Fprintln(w, "slowest tests:")
	}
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
		if fitsLines(lines[shown:], log) {
			shown = len(lines)
		}
		for _, l := range lines[:shown] {
			fmt.Fprintf(w, "  %s\n", cutLine(l, log))
		}
		if shown < len(lines) {
			fmt.Fprintf(w, "  %s\n", cutNotice(len(lines)-shown, "lines", log))
		}
		left = max(0, left-shown)
	}
}

// renderSnapshot prints where u failed (the failing line, else the line that
// declares the test), then, for a locator timeout or when force is set, an
// excerpt of its page snapshot, if it has one.
func renderSnapshot(w io.Writer, o Outcome, u Unit, force bool) {
	key := contextKey(u.Location, u.Name)
	ref := o.Refs[key]
	// Without a path of its own, a block falls back to the name's single file.
	snapshots := o.Contexts
	if i := slices.IndexFunc(ref.Paths, func(p string) bool { return u.ContextPath != "" && strings.HasSuffix(p, "/"+u.ContextPath) }); i >= 0 {
		ref.Context, key, snapshots = ref.Paths[i], ref.Paths[i], o.PathContexts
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
	lines := snapshotExcerpt(u.Text, snapshots[key])
	if len(lines) == 0 || !force && !locatorTimeout.MatchString(u.Text) {
		return
	}
	fmt.Fprintf(w, "  snapshot for %s:\n", u.Name)
	for _, l := range lines {
		fmt.Fprintf(w, "    %s\n", l)
	}
}

var (
	locatorTimeout = regexp.MustCompile(`(?m)^\s*Locator:|waiting for|Test timeout`)
	goFileLine     = regexp.MustCompile(`[\w.-]+_test\.go:\d+`)
)

// goBuildFileLine finds the first file:line of a compiler error in any .go file.
var goBuildFileLine = regexp.MustCompile(`[\w.-]+\.go:\d+`)

// repeats reports whether b is another occurrence of a. A unit with a step and
// a failing line is one by test, line and step, as its text can differ per run
// (ids in an error); any other unit must be equal.
func repeats(a, b Unit) bool {
	b.Blocker = a.Blocker
	b.ContextPath = a.ContextPath
	if a.Step != "" && a.FailLine != "" {
		b.Text = a.Text
	}
	return a == b
}

// collapseUnits merges repeated units, as -count=N and --repeat-each make them,
// and returns how often each kept unit occurred. A repeat joins the first
// occurrence, keeping units of one location adjacent.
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

// actWarningStart and actWarningEnd bracket the React act() warning block.
const (
	actWarningStart = "not wrapped in act("
	actWarningEnd   = "wrap-tests-with-act"
)

// goTestAssertion starts a message go test attributes to a test line. A
// compiler error has a column after the line number, so it does not match.
var goTestAssertion = regexp.MustCompile(`^\s*[\w.-]+_test\.go:\d+:(\s|$)`)

// isJSONLogLine reports whether l is a server-log JSON line, even behind a file:line.
func isJSONLogLine(l string) bool {
	l = gooutput.LogPrefix.ReplaceAllString(strings.TrimSpace(l), "")
	return strings.HasPrefix(l, `{"`) && (strings.Contains(l, `"level"`) || strings.Contains(l, `"msg"`))
}

// DropNoise removes server-log JSON lines and React act() warning blocks.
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

const maxContextLines = 3

// focus drops log noise and starts at the assertion line when there is one: the
// last go test message, since earlier ones are often t.Log lines, else the
// first assertion. A timeout or hung unit is already short and is kept whole.
func focus(lines []string) (_ []string, found bool) {
	lines = DropNoise(lines)
	if len(lines) > 0 && (strings.HasPrefix(lines[0], goTimeoutPanic) || strings.HasPrefix(lines[0], gooutput.HungPrefix)) {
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

// TrimTail trims the last lines of a log like a failure report: noise goes, and
// a tail with an assertion line shrinks to it plus maxContextLines.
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
// assertion line, else the first non-blank line after log noise.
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
// context lines after it, or the first maxUnitLines when there is none. Lines
// are cut at maxLineChars, with a notice wherever text was cut.
func limitText(text, log string, context int) []string {
	if text == "" {
		return nil
	}
	if title, rest, _ := strings.Cut(text, "\n"); strings.HasPrefix(title, stepTitlePrefix) {
		return append([]string{title}, limitText(rest, log, context)...)
	}
	lines, found := focus(strings.Split(text, "\n"))
	limit := maxUnitLines
	if found {
		limit = 1 + context
	}
	// The frames of the stuck step are the point of a hung unit.
	if len(lines) > 0 && strings.HasPrefix(lines[0], gooutput.HungPrefix) {
		limit = len(lines)
	}
	if len(lines) > limit && fitsLines(lines[limit:], log) {
		limit = len(lines)
	}
	var out []string
	for i, l := range lines {
		if i == limit {
			out = append(out, cutNotice(len(lines)-limit, "lines", log))
			break
		}
		// The caller cuts the first line (Unit.CutFirstLine).
		if i > 0 {
			l = cutLine(l, log)
		}
		out = append(out, l)
	}
	return out
}

func cutLine(l, log string) string { return cutLineAt(l, maxLineChars, log) }

func cutLineAt(l string, limit int, log string) string {
	if r := []rune(l); len(r) > limit && !fitsNotice(string(r[limit:]), len(r)-limit, "chars", log) {
		return string(r[:limit]) + cutNotice(len(r)-limit, "chars", log)
	}
	return l
}

var (
	ansiEscape = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)
	// buildNoise is vite output that buries the error: asset sizes and warnings.
	buildNoise = regexp.MustCompile(`^(dist/|\(!\)|- |\s*$)`)
	errorLine  = regexp.MustCompile(`(?i)\berror\b|\bfailed\b|\bFAIL\b|✘|×|Expected|Received|Test timeout`)
)

// rawHead prints output from the first error line, else its end, without noise.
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
	for _, l := range limitText(strings.Join(lines, "\n"), log, maxContextLines) {
		fmt.Fprintln(w, l)
	}
}

// maxRerunChars caps the rerun command: many failures make a huge name filter.
const maxRerunChars = 1000

// printRerun prints the copy-ready command that re-runs only the failures.
// Past the cap it re-runs the largest prefix of failures that fits, since the
// long part is one name-filter argument that cannot be sliced. A vitest prefix
// past vitestRerunByFileAbove lists whole files, so the note counts every
// failing test those files hold.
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
	// The line does not only grow with n: the vitest form changes at its switch.
	n := len(failures)
	for n > 0 && len(build(n)) > maxRerunChars {
		n--
	}
	if n == 0 {
		fmt.Fprintln(w, "too many failing tests to list a re-run command; use `gx brief failures <log> <test>` for one")
		return
	}
	held := n
	if _, ok := tool.(Vitest); ok && n > vitestRerunByFileAbove {
		held = 0
		for _, u := range failures {
			if slices.ContainsFunc(failures[:n], func(p Unit) bool { return p.Location == u.Location }) {
				held++
			}
		}
	}
	fmt.Fprintf(w, "%s\n(first %d of %d failing tests; use `gx brief failures <log> <test>` for the rest)\n", build(n), held, len(failures))
}

func rerunLine(tool string, cDir string, args []string) string {
	return "re-run only the failing tests: " + CommandLine(tool, cDir, args)
}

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
