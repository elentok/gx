package mockcapture

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/elentok/gx/server/web"
	"github.com/elentok/gx/tickets/mockresults"
	"github.com/elentok/gx/tickets/mockreview"
)

//go:embed look.js
var lookScript string

//go:embed fixedtimes.js
var fixedTimesScript string

// LookRequest selects which states and parts to compare. Rows prints every
// row outside tolerance; without it each part shows its worst few.
type LookRequest struct {
	ShootRequest
	Rows bool
	// allowTouch lets the package's own browser tests compare a touch state on
	// a page that has no touch.
	allowTouch bool
}

type lookJob struct {
	URL     string            `json:"url"`
	File    string            `json:"file"`
	Headers map[string]string `json:"headers"`
	Width   int               `json:"width"`
	Height  int               `json:"height"`
	Section *int              `json:"section"`
	Parts   []lookPart        `json:"parts"`
	// Presence names parts to only look for on the built page. They are not in
	// Parts, whose names change what the script reads of the parts around them.
	Presence []string `json:"presence"`
	// Highlight keeps hover, focus and active highlights on both sides.
	Highlight bool `json:"highlight"`
	// Measure also returns the box of every element and a picture of each side.
	Measure bool `json:"measure"`
	// SettleMs is how long either page may keep changing.
	SettleMs int64 `json:"settleMs"`
}

type lookPart struct {
	Name string `json:"name"`
}

type lookReading struct {
	Status string            `json:"status"`
	Values map[string]string `json:"values"`
	Tree   []lookNode        `json:"tree"`
	// Moot names the values that cannot change the screen on this element.
	Moot []string `json:"moot"`
	// Sample is a part inside a data-mock-sample element.
	Sample bool `json:"sample"`
	// Live is a part inside a data-mock-live element: its content follows the
	// clock. Older mocks lack the mark, so either side's counts.
	Live bool `json:"live"`
	// Rect is where the element is on its side's picture.
	Rect mockreview.Box `json:"rect"`
}

// lookNode is a visible descendant of a hooked part that has a look of its own.
type lookNode struct {
	Tag    string            `json:"tag"`
	Values map[string]string `json:"values"`
	// Words is all the text the element shows, sample content left out.
	Words  string         `json:"words"`
	Sample bool           `json:"sample"`
	Moot   []string       `json:"moot"`
	Kids   []lookNode     `json:"kids"`
	Rect   mockreview.Box `json:"rect"`
}

// unseen reports an element that paints nothing: one side may lack it.
func unseen(values map[string]string) bool { return values["opacity"] == "0" }

// moot reports a property that changes nothing on either side.
func moot(name string, a, b []string) bool {
	return slices.Contains(a, name) && slices.Contains(b, name)
}

// comparison is how two readings of one property compare. Inside sample content
// the wording and the width say nothing, so ok false drops the row. An element
// whose wording differs only by age keeps its height alone too.
func comparison(name string, equal func(string, string) bool, sample, aged bool) (func(string, string) bool, bool) {
	switch {
	case name == "text" && sample:
		return nil, false
	case name == "box" && (sample || aged):
		return func(a, b string) bool {
			_, a, _ = strings.Cut(a, " ")
			_, b, _ = strings.Cut(b, " ")
			return equal(a, b)
		}, true
	}
	return equal, true
}

type lookPair struct {
	Mock  lookReading `json:"mock"`
	Built lookReading `json:"built"`
}

// lookBox is a scrolled box of the mock. Part is empty outside every part.
type lookBox struct {
	Part  string  `json:"part"`
	Index int     `json:"index"`
	Left  float64 `json:"left"`
	Top   float64 `json:"top"`
}

type lookResult struct {
	Parts map[string]lookPair `json:"parts"`
	// Absent are the Presence parts that the built page does not show.
	Absent []string `json:"absent"`
	// Repeated are the names that two or more shown parts of the built page share.
	Repeated []string `json:"repeated"`
	// Unmatched are the stored boxes the built page has no box for.
	Unmatched []lookBox `json:"unmatched"`
	// The pictures are set only for a job that measures.
	MockPNG  []byte `json:"mock_png"`
	BuiltPNG []byte `json:"built_png"`
}

// lookAt is where a row's element is on each side; zero where it is not.
type lookAt struct{ mock, built mockreview.Box }

// lookRow is one row outside tolerance.
type lookRow struct {
	state, part, property, verdict, line string
	expected, actual                     string
	at                                   lookAt
}

type lookReport struct {
	rows        strings.Builder
	differences []lookRow
	emptyStates []string
	counts      map[string]int
	matched     int
}

// refuseTouch refuses a touch state only where `gx tickets mock check` can take
// over: a project without the fixture has no other way to compare it.
func refuseTouch(dir string, states []State, allowTouch bool) error {
	i := slices.IndexFunc(states, func(s State) bool { return Touch(s.Width) })
	if i < 0 || allowTouch {
		return nil
	}
	has, _, err := mockresults.TrunkHasFixture(dir)
	if err != nil || !has {
		return err
	}
	return fmt.Errorf("state %q is %dpx wide, a touch state, and the open page has no touch: run `gx tickets mock check`", states[i].Name, states[i].Width)
}

// Look compares a mock with the built page in an open browser session.
// It writes look.tsv even when parts of the mock are missing, hidden or duplicated.
// The file keeps what earlier runs into req.Out wrote for states and parts that
// this run did not compare.
// State coverage rows have an empty first field, followed by "state", the state
// name, and its coverage. Comparison rows start with the state name.
func Look(b Browser, req LookRequest, w io.Writer) error {
	src, err := os.ReadFile(req.File)
	if err != nil {
		return err
	}
	states, err := Parse(src)
	if err != nil {
		return fmt.Errorf("%s: %w", req.File, err)
	}
	if stamp := readStamp(src); stamp != "" {
		fmt.Fprintf(w, "mock saved from %s\n", stamp)
	} else {
		fmt.Fprintln(w, "mock has no save stamp: it does not say which build it was saved from")
	}
	states, err = choose(states, req.States, req.Parts)
	if err != nil {
		return err
	}
	if err := refuseTouch(b.Dir, states, req.allowTouch); err != nil {
		return err
	}
	report := lookReport{counts: make(map[string]int)}
	report.rows.WriteString(lookHeader)
	coverage := "complete"
	if len(req.Parts) > 0 {
		coverage = "filtered"
	}
	var problems []error
	replaced := make(map[string][]string)
	for _, state := range states {
		name := lookEscape.Replace(state.Name)
		fmt.Fprintf(&report.rows, "\tstate\t%s\t%s\n", name, coverage)
		wanted := wantedParts(state, req.ShootRequest, states)
		replaced[name] = nil
		if len(req.Parts) > 0 {
			for _, part := range wanted {
				replaced[name] = append(replaced[name], lookEscape.Replace(part))
			}
		}
		read := func(parts []lookPart) (lookResult, error) { return readLookParts(b, req.File, state, parts) }
		bad, err := lookState(req, state, wanted, &report, read)
		if err != nil {
			return fmt.Errorf("state %q: %w", state.Name, err)
		}
		problems = append(problems, bad...)
	}
	if err := os.MkdirAll(req.Out, 0o755); err != nil {
		return err
	}
	path := filepath.Join(req.Out, "look.tsv")
	merged, err := mergeLookFile(path, report.rows.String(), replaced)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(merged), 0o644); err != nil {
		return err
	}
	_, err = io.WriteString(w, report.output(path, req.Rows))
	return errors.Join(append(problems, err)...)
}

// lookState adds one state's rows to the report. read measures the parts in a
// browser and is not called when the mock has none of them.
func lookState(req LookRequest, state State, wanted []string, report *lookReport,
	read func([]lookPart) (lookResult, error)) ([]error, error) {
	if len(state.Parts) == 0 {
		report.emptyStates = append(report.emptyStates, state.Name)
	}
	parts := unique(append(slices.Clone(state.Parts), wanted...))
	parts = slices.DeleteFunc(parts, func(name string) bool { return !slices.Contains(wanted, name) })
	var selected []lookPart
	for _, name := range parts {
		if count(state.Parts, name) == 1 {
			selected = append(selected, lookPart{Name: name})
		}
	}
	var result lookResult
	if len(selected) > 0 {
		var err error
		result, err = read(selected)
		if err != nil {
			return nil, err
		}
	}
	pairs := result.Parts
	for _, box := range result.Unmatched {
		name := box.Part
		switch {
		case name == "" && len(req.Parts) == 0:
			name = "page"
		case !slices.Contains(wanted, name):
			continue
		}
		report.add(state.Name, name, fmt.Sprintf("scroll[%d]", box.Index),
			fmt.Sprintf("%gpx %gpx", box.Left, box.Top), "absent", "missing",
			lookAt{pairs[name].Mock.Rect, pairs[name].Built.Rect})
	}
	var problems []error
	if missing := wrongPage(selected, pairs); len(missing) > 0 {
		problems = append(problems, &wrongPageError{state.Name, missing})
	}
	for _, name := range parts {
		pair := pairs[name]
		var status string
		switch count(state.Parts, name) {
		case 0:
			status = "missing"
		case 1:
			status = pair.Mock.Status
		default:
			status = "duplicated"
		}
		switch status {
		case "present":
			if err := report.compare(state.Name, name, pair); err != nil {
				return nil, err
			}
		case "missing", "hidden", "duplicated":
			report.add(state.Name, name, "mock-part", "present", status, "invalid-mock", lookAt{})
			problems = append(problems, fmt.Errorf("state %q: part %q is %s", state.Name, name, status))
		default:
			return nil, fmt.Errorf("browser returned invalid mock status %q for part %q", status, name)
		}
	}
	return problems, nil
}

// wrongPageError is a built page with none of the parts the mock shows.
type wrongPageError struct {
	state string
	parts []string
}

func (e *wrongPageError) Error() string {
	return fmt.Sprintf("state %q: wrong page: none of the listed parts is on the built page: %s",
		e.state, strings.Join(e.parts, ", "))
}

// wrongPage returns the parts the mock shows when the built page has none of them.
func wrongPage(selected []lookPart, pairs map[string]lookPair) []string {
	var missing []string
	for _, part := range selected {
		pair := pairs[part.Name]
		if pair.Mock.Status != "present" || unseen(pair.Mock.Values) {
			continue
		}
		if status := pair.Built.Status; status != "missing" && status != "hidden" {
			return nil
		}
		missing = append(missing, part.Name)
	}
	return missing
}

func readLookParts(b Browser, file string, state State, parts []lookPart) (lookResult, error) {
	var result lookResult
	job, cleanup, err := newLookJob(file, state, parts)
	if err != nil {
		return result, err
	}
	defer cleanup()
	code, err := job.script()
	if err != nil {
		return result, err
	}
	run := b.RunCode
	if len(code) > 64*1024 {
		run = b.RunCodeFile
	}
	err = run(code, &result)
	return result, err
}

// newLookJob builds the job for one state. cleanup removes the file it may
// write, so it must run after the script.
func newLookJob(file string, state State, parts []lookPart) (job lookJob, cleanup func(), err error) {
	job = lookJob{
		URL: "https://" + pageHost + "/", File: file,
		Headers: map[string]string{"content-security-policy": web.FileCSP(pageHost, nil)},
		Width:   state.Width, Height: state.Height, Parts: parts,
		Highlight: state.Highlight,
		SettleMs:  defaultSettleLimit.Milliseconds(),
	}
	if !state.Saved {
		job.Section = &state.Index
		return job, func() {}, nil
	}
	job.File, err = tempFile("gx-mock-*.html", state.Document)
	if err != nil {
		return job, nil, err
	}
	return job, func() { os.Remove(job.File) }, nil
}

// script is look.js with the job in it: a function of the built page.
func (job lookJob) script() (string, error) {
	data, err := json.Marshal(job)
	if err != nil {
		return "", err
	}
	return strings.NewReplacer("__JOB__", string(data), "__SETTLE__", stopChangingScript,
		"__FIXED_TIMES__", fixedTimesScript).Replace(lookScript), nil
}

func (r *lookReport) compare(state, part string, pair lookPair) error {
	at := lookAt{pair.Mock.Rect, pair.Built.Rect}
	switch pair.Built.Status {
	case "missing", "hidden":
		if !unseen(pair.Mock.Values) {
			r.add(state, part, "part", "present", "absent", "missing", at)
		}
	case "duplicated":
		r.add(state, part, "part", "present", "duplicated", "diff", at)
	case "present":
		r.matched++
		sample := pair.Mock.Sample || pair.Built.Sample
		live := pair.Mock.Live || pair.Built.Live
		aged := !live && onlyAgeDiffers(partWords(pair.Mock), partWords(pair.Built))
		for _, property := range lookProperties {
			expected, mockOK := pair.Mock.Values[property.name]
			actual, builtOK := pair.Built.Values[property.name]
			// The script leaves out a value that cannot change the screen, but
			// every element has these.
			if (!mockOK || !builtOK) && slices.Contains([]string{"opacity", "box", "box-x", "box-y"}, property.name) {
				return fmt.Errorf("browser omitted %q for part %q", property.name, part)
			}
			equal, counts := comparison(property.name, property.equal, sample, aged)
			if !mockOK || !builtOK || !counts || live && property.name == "text" || moot(property.name, pair.Mock.Moot, pair.Built.Moot) {
				continue
			}
			verdict := "ok"
			if !equal(expected, actual) {
				verdict = "diff"
			}
			r.add(state, part, property.name, expected, actual, verdict, at)
		}
		if !live {
			r.compareNodes(state, part, "", pair.Mock.Tree, pair.Built.Tree)
		}
	default:
		return fmt.Errorf("browser returned invalid built status %q for part %q", pair.Built.Status, part)
	}
	return nil
}

// compareNodes pairs the descendants of a matched part and writes a row for
// each difference. Rows carry the hooked part's name; the property column holds
// the path inside it ("div[1]/p[2] color"). Matching rows are not written.
func (r *lookReport) compareNodes(state, part, prefix string, mock, built []lookNode) {
	for _, pair := range pairNodes(mock, built) {
		path := prefix + pair.path
		switch {
		case pair.built == nil:
			if !unseen(pair.mock.Values) {
				r.add(state, part, path+" element", elementValue(pair.mock), "absent", "missing", lookAt{mock: pair.mock.Rect})
			}
		case pair.mock == nil:
			if !unseen(pair.built.Values) {
				r.add(state, part, path+" element", "absent", elementValue(pair.built), "diff", lookAt{built: pair.built.Rect})
			}
		default:
			sample := pair.mock.Sample || pair.built.Sample
			at := lookAt{pair.mock.Rect, pair.built.Rect}
			aged := onlyAgeDiffers(pair.mock.Words, pair.built.Words) ||
				onlyAgeDiffers(pair.mock.Values["text"], pair.built.Values["text"])
			for _, property := range lookProperties {
				expected, mockOK := pair.mock.Values[property.name]
				actual, builtOK := pair.built.Values[property.name]
				equal, counts := comparison(property.name, property.equal, sample, aged)
				if mockOK && builtOK && counts && !moot(property.name, pair.mock.Moot, pair.built.Moot) && !equal(expected, actual) {
					r.add(state, part, path+" "+property.name, expected, actual, "diff", at)
				}
			}
			r.compareNodes(state, part, path+"/", pair.mock.Kids, pair.built.Kids)
		}
	}
}

// elementValue tells an added or missing element from another one at the same
// path, so a kept answer for one does not cover the other: its words, or its
// size when it has none. As in matched elements, a sample's width says nothing.
func elementValue(node *lookNode) string {
	if node.Words != "" {
		return node.Words
	}
	size := node.Values["box"]
	if node.Sample {
		_, size, _ = strings.Cut(size, " ")
	}
	return size
}

type nodePair struct {
	mock, built *lookNode
	path        string
}

// sameLook reports two nodes with the same style, wherever and however big.
func sameLook(a, b lookNode) bool {
	if (a.Values["text"] == "") != (b.Values["text"] == "") {
		return false
	}
	for _, property := range lookProperties {
		switch property.name {
		case "opacity", "box", "box-x", "box-y", "text":
			continue
		}
		x, xOK := a.Values[property.name]
		y, yOK := b.Values[property.name]
		if moot(property.name, a.Moot, b.Moot) {
			continue
		}
		if xOK != yOK || xOK && !property.equal(x, y) {
			return false
		}
	}
	return true
}

// pairNodes pairs two sibling lists. Nodes with the same text that share a tag,
// a wording or a look are anchors (longest common subsequence). Between anchors,
// nodes of one tag or one look pair in order. Whatever is left over is missing
// from the build or extra in it. Sample wording counts as no text.
func pairNodes(mock, built []lookNode) []nodePair {
	anchor := func(m, b lookNode) bool {
		text, other := m.Values["text"], b.Values["text"]
		if m.Sample || b.Sample {
			text, other = "", ""
		}
		return sameButAge(text, other) && (m.Tag == b.Tag || text != "" || sameLook(m, b))
	}
	lcs := make([][]int, len(mock)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(built)+1)
	}
	for i := len(mock) - 1; i >= 0; i-- {
		for j := len(built) - 1; j >= 0; j-- {
			if anchor(mock[i], built[j]) {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	var out []nodePair
	mockIndex, builtIndex := tagIndexes(mock), tagIndexes(built)
	gap := func(m, b []int) {
		j := 0
		for _, i := range m {
			k := j
			for k < len(b) && built[b[k]].Tag != mock[i].Tag && !sameLook(mock[i], built[b[k]]) {
				k++
			}
			if k == len(b) {
				out = append(out, nodePair{mock: &mock[i], path: mockIndex[i]})
				continue
			}
			for ; j < k; j++ {
				out = append(out, nodePair{built: &built[b[j]], path: builtIndex[b[j]]})
			}
			out = append(out, nodePair{mock: &mock[i], built: &built[b[k]], path: mockIndex[i]})
			j = k + 1
		}
		for ; j < len(b); j++ {
			out = append(out, nodePair{built: &built[b[j]], path: builtIndex[b[j]]})
		}
	}
	var gm, gb []int
	i, j := 0, 0
	for i < len(mock) || j < len(built) {
		if i < len(mock) && j < len(built) && anchor(mock[i], built[j]) && lcs[i][j] == lcs[i+1][j+1]+1 {
			gap(gm, gb)
			gm, gb = nil, nil
			out = append(out, nodePair{mock: &mock[i], built: &built[j], path: mockIndex[i]})
			i++
			j++
		} else if j >= len(built) || (i < len(mock) && lcs[i+1][j] >= lcs[i][j+1]) {
			gm = append(gm, i)
			i++
		} else {
			gb = append(gb, j)
			j++
		}
	}
	gap(gm, gb)
	return out
}

// tagIndexes names each node "tag[n]", n counting same-tag siblings from 1.
func tagIndexes(nodes []lookNode) []string {
	seen := make(map[string]int)
	names := make([]string, len(nodes))
	for i, n := range nodes {
		seen[n.Tag]++
		names[i] = fmt.Sprintf("%s[%d]", n.Tag, seen[n.Tag])
	}
	return names
}

var lookEscape = strings.NewReplacer("\\", "\\\\", "\t", "\\t", "\r\n", "\\n", "\r", "\\n", "\n", "\\n")

func (r *lookReport) add(state, part, property, expected, actual, verdict string, at lookAt) {
	line := strings.Join([]string{
		lookEscape.Replace(state), lookEscape.Replace(part), property,
		lookEscape.Replace(expected), lookEscape.Replace(actual), verdict,
	}, "\t") + "\n"
	r.rows.WriteString(line)
	if verdict != "ok" {
		r.differences = append(r.differences, lookRow{state, part, property, verdict, line, expected, actual, at})
	}
	r.counts[verdict]++
}

// lookShown is how many rows a part prints without --rows.
const lookShown = 8

// lookRank orders rows by how much they matter: a missing or extra element,
// then colour, font and text, then size, spacing and shape, then position.
func lookRank(row lookRow) int {
	name := row.property[strings.LastIndexByte(row.property, ' ')+1:]
	switch {
	case row.verdict == "missing" || name == "element" || name == "part":
		return 0
	case isPosition(name):
		return 3
	}
	switch name {
	case "opacity", "text", "color", "background", "fill", "stroke", "font-family", "font-size", "font-weight":
		return 1
	}
	return 2
}

// lookKinds counts rows by rank, in words.
func lookKinds(rows []lookRow) string {
	names := []string{"missing or extra", "colour, font or text", "size, spacing or shape", "position"}
	counts := make([]int, len(names))
	for _, row := range rows {
		counts[lookRank(row)]++
	}
	var parts []string
	for i, n := range counts {
		if n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, names[i]))
		}
	}
	return strings.Join(parts, ", ")
}

// output lists the rows outside tolerance. look.tsv always holds every row.
// Without all, each part prints its lookShown worst rows and a count of the rest.
func (r *lookReport) output(path string, all bool) string {
	var out strings.Builder
	fmt.Fprintln(&out, path)
	if all {
		for _, row := range r.differences {
			out.WriteString(row.line)
		}
	} else {
		type key struct{ state, part string }
		var order []key
		groups := make(map[key][]lookRow)
		for _, row := range r.differences {
			k := key{row.state, row.part}
			if _, seen := groups[k]; !seen {
				order = append(order, k)
			}
			groups[k] = append(groups[k], row)
		}
		for _, k := range order {
			rows := groups[k]
			slices.SortStableFunc(rows, func(a, b lookRow) int { return lookRank(a) - lookRank(b) })
			for _, row := range rows[:min(len(rows), lookShown)] {
				out.WriteString(row.line)
			}
			if rest := rows[min(len(rows), lookShown):]; len(rest) > 0 {
				fmt.Fprintf(&out, "%s %s: %d more rows in %s (%s); --rows prints them\n",
					lookEscape.Replace(k.state), lookEscape.Replace(k.part), len(rest), filepath.Base(path), lookKinds(rest))
			}
		}
	}
	for _, state := range r.emptyStates {
		fmt.Fprintf(&out, "state %q: no data-mock-part elements\n", state)
	}
	match := fmt.Sprintf("%d matched parts", r.matched)
	switch r.matched {
	case 0:
		match = "no matched parts"
	case 1:
		match = "1 matched part"
	}
	fmt.Fprintf(&out, "%s, %d ok, %d diff, %d missing", match, r.counts["ok"], r.counts["diff"], r.counts["missing"])
	if invalid := r.counts["invalid-mock"]; invalid > 0 {
		fmt.Fprintf(&out, ", %d invalid mock", invalid)
	}
	out.WriteByte('\n')
	return out.String()
}

var lookProperties = []struct {
	name  string
	equal func(string, string) bool
}{
	{"opacity", func(a, b string) bool { return lookNumbersEqual(a, b, lookMatrixValue, 0.01) }},
	{"box", lookLengths(1)},
	{"box-x", lookLengths(1)},
	{"box-y", lookLengths(1)},
	{"color", lookNormalized(lookColors)},
	{"background", lookNormalized(lookBackground)},
	{"border", lookLengths(1)},
	{"outline", lookNormalized(lookColors)},
	{"box-shadow", lookNormalized(lookColors)},
	{"fill", lookNormalized(lookColors)},
	{"stroke", lookNormalized(lookColors)},
	{"transform", lookMatrix(0.01)},
	{"font-family", lookNormalized(lookFirstFont)},
	{"font-size", lookLengths(1)},
	{"font-weight", lookNormalized(lookSpace)},
	{"padding", lookLengths(1)},
	{"gap", lookLengths(1)},
	{"radius", lookLengths(1)},
	{"text", lookNormalized(func(value string) string { return maskAges(lookSpace(value)) })},
}

func lookNormalized(normalize func(string) string) func(string, string) bool {
	return func(a, b string) bool { return normalize(a) == normalize(b) }
}

func lookSpace(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

const lookNumber = "([+-]?(?:[0-9]*\\.)?[0-9]+(?:[eE][+-]?[0-9]+)?)"

var (
	lookPixels      = regexp.MustCompile(lookNumber + "px")
	lookMatrixValue = regexp.MustCompile(lookNumber)
	lookRGB         = regexp.MustCompile("rgba?\\(([^()]*)\\)")
	// lookRunAddress is what changes on every run in an image's address: the
	// scheme, host and port of a url(...), and a session= parameter's value.
	lookRunAddress = regexp.MustCompile(`(url\(")[a-z][a-z0-9+.-]*://[^/?#"]*|([?&]session=)[^&#"]*`)
)

func lookBackground(value string) string {
	return lookColors(lookRunAddress.ReplaceAllString(value, "$1$2"))
}

func lookColors(value string) string {
	return lookSpace(lookRGB.ReplaceAllStringFunc(value, func(rgb string) string {
		start := strings.IndexByte(rgb, '(')
		channels := strings.FieldsFunc(rgb[start+1:len(rgb)-1], func(r rune) bool {
			return r == ',' || r == '/' || unicode.IsSpace(r)
		})
		if len(channels) == 3 {
			channels = append(channels, "1")
		}
		return "rgba(" + strings.Join(channels, ", ") + ")"
	}))
}

func lookFirstFont(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 0 && (value[0] == '\'' || value[0] == '"') {
		for i := 1; i < len(value); i++ {
			switch value[i] {
			case '\\':
				i++
			case value[0]:
				return strings.ToLower(value[1:i])
			}
		}
	}
	first, _, _ := strings.Cut(value, ",")
	return strings.ToLower(strings.TrimSpace(first))
}

func lookLengths(tolerance float64) func(string, string) bool {
	return func(a, b string) bool {
		return lookNumbersEqual(lookColors(a), lookColors(b), lookPixels, tolerance)
	}
}

// SamePosition says whether two position values are within the check's 1px.
func SamePosition(a, b string) bool { return lookLengths(1)(a, b) }

func isPosition(property string) bool {
	return property == "box-x" || property == "box-y" || strings.HasPrefix(property, "scroll[")
}

// SameDifference says whether a and b are one difference: the same part and
// property with the same values, where a position may be 1px off, a text or
// element value may read another age and a background's image may come from
// another run's address. Approvals and the review's kept answers share it.
func SameDifference(a, b mockreview.Difference) bool {
	if a.Part != b.Part || a.Property != b.Property {
		return false
	}
	equal := func(x, y string) bool { return x == y }
	switch kind := a.Property[strings.LastIndexByte(a.Property, ' ')+1:]; {
	case isPosition(a.Property):
		equal = SamePosition
	case kind == "text" || kind == "element":
		equal = sameButAge
	case kind == "background":
		equal = lookNormalized(lookBackground)
	}
	return equal(a.MockValue, b.MockValue) && equal(a.BuiltValue, b.BuiltValue)
}

func lookMatrix(tolerance float64) func(string, string) bool {
	return func(a, b string) bool {
		a, b = lookSpace(a), lookSpace(b)
		name, values, _ := strings.Cut(a, "(")
		otherName, otherValues, _ := strings.Cut(b, "(")
		if name != otherName || (name != "matrix" && name != "matrix3d") {
			return a == b
		}
		return lookNumbersEqual(strings.ReplaceAll(values, " ", ""), strings.ReplaceAll(otherValues, " ", ""), lookMatrixValue, tolerance)
	}
}

func lookNumbersEqual(a, b string, number *regexp.Regexp, tolerance float64) bool {
	if a == b {
		return true
	}
	as, bs := number.FindAllStringSubmatchIndex(a, -1), number.FindAllStringSubmatchIndex(b, -1)
	if len(as) != len(bs) {
		return false
	}
	aEnd, bEnd := 0, 0
	for i, ai := range as {
		bi := bs[i]
		if a[aEnd:ai[2]] != b[bEnd:bi[2]] {
			return false
		}
		x, xErr := strconv.ParseFloat(a[ai[2]:ai[3]], 64)
		y, yErr := strconv.ParseFloat(b[bi[2]:bi[3]], 64)
		if xErr != nil || yErr != nil || math.Abs(x-y) > tolerance+1e-9 {
			return false
		}
		aEnd, bEnd = ai[3], bi[3]
	}
	return a[aEnd:] == b[bEnd:]
}
