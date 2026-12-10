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
)

//go:embed look.js
var lookScript string

// LookRequest selects which states and parts to compare.
type LookRequest = ShootRequest

type lookJob struct {
	URL     string            `json:"url"`
	File    string            `json:"file"`
	Headers map[string]string `json:"headers"`
	Width   int               `json:"width"`
	Height  int               `json:"height"`
	Section *int              `json:"section"`
	Parts   []lookPart        `json:"parts"`
}

type lookPart struct {
	Name string `json:"name"`
}

type lookReading struct {
	Status string            `json:"status"`
	Values map[string]string `json:"values"`
}

type lookPair struct {
	Mock  lookReading `json:"mock"`
	Built lookReading `json:"built"`
}

type lookReport struct {
	rows, differences strings.Builder
	emptyStates       []string
	counts            map[string]int
	matched           int
}

// Look compares a mock with the built page in an open browser session.
// It writes look.tsv even when parts of the mock are missing, hidden or duplicated.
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
	states, err = choose(states, req.States, req.Parts)
	if err != nil {
		return err
	}
	report := lookReport{counts: make(map[string]int)}
	report.rows.WriteString("# gx-mock-look 2\n")
	coverage := "complete"
	if len(req.Parts) > 0 {
		coverage = "filtered"
	}
	var problems []error
	for _, state := range states {
		fmt.Fprintf(&report.rows, "\tstate\t%s\t%s\n", lookEscape.Replace(state.Name), coverage)
		bad, err := lookState(b, req, state, wantedParts(state, req, states), &report)
		if err != nil {
			return fmt.Errorf("state %q: %w", state.Name, err)
		}
		problems = append(problems, bad...)
	}
	if err := os.MkdirAll(req.Out, 0o755); err != nil {
		return err
	}
	path := filepath.Join(req.Out, "look.tsv")
	if err := os.WriteFile(path, []byte(report.rows.String()), 0o644); err != nil {
		return err
	}
	_, err = io.WriteString(w, report.output(path))
	return errors.Join(append(problems, err)...)
}

func lookState(b Browser, req LookRequest, state State, wanted []string, report *lookReport) ([]error, error) {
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
	var pairs map[string]lookPair
	if len(selected) > 0 {
		var err error
		pairs, err = readLookParts(b, req.File, state, selected)
		if err != nil {
			return nil, err
		}
	}
	var problems []error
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
			report.add(state.Name, name, "mock-part", "present", status, "invalid-mock")
			problems = append(problems, fmt.Errorf("state %q: part %q is %s", state.Name, name, status))
		default:
			return nil, fmt.Errorf("browser returned invalid mock status %q for part %q", status, name)
		}
	}
	return problems, nil
}

func readLookParts(b Browser, file string, state State, parts []lookPart) (map[string]lookPair, error) {
	job := lookJob{
		URL: "https://" + pageHost + "/", File: file,
		Headers: map[string]string{"content-security-policy": web.FileCSP(pageHost, nil)},
		Width:   state.Width, Height: state.Height, Parts: parts,
	}
	if state.Saved {
		file, err := tempFile("gx-mock-*.html", state.Document)
		if err != nil {
			return nil, err
		}
		defer os.Remove(file)
		job.File = file
	} else {
		job.Section = &state.Index
	}
	data, err := json.Marshal(job)
	if err != nil {
		return nil, err
	}
	code := strings.Replace(lookScript, "__JOB__", string(data), 1)
	var result struct {
		Parts map[string]lookPair `json:"parts"`
	}
	run := b.RunCode
	if len(code) > 64*1024 {
		run = b.RunCodeFile
	}
	err = run(code, &result)
	return result.Parts, err
}

func (r *lookReport) compare(state, part string, pair lookPair) error {
	switch pair.Built.Status {
	case "missing", "hidden":
		r.add(state, part, "part", "present", "absent", "missing")
	case "duplicated":
		r.add(state, part, "part", "present", "duplicated", "diff")
	case "present":
		r.matched++
		for _, property := range lookProperties {
			expected, mockOK := pair.Mock.Values[property.name]
			actual, builtOK := pair.Built.Values[property.name]
			if !mockOK || !builtOK {
				return fmt.Errorf("browser omitted %q for part %q", property.name, part)
			}
			verdict := "ok"
			if !property.equal(expected, actual) {
				verdict = "diff"
			}
			r.add(state, part, property.name, expected, actual, verdict)
		}
	default:
		return fmt.Errorf("browser returned invalid built status %q for part %q", pair.Built.Status, part)
	}
	return nil
}

var lookEscape = strings.NewReplacer("\\", "\\\\", "\t", "\\t", "\r\n", "\\n", "\r", "\\n", "\n", "\\n")

func (r *lookReport) add(state, part, property, expected, actual, verdict string) {
	line := strings.Join([]string{
		lookEscape.Replace(state), lookEscape.Replace(part), property,
		lookEscape.Replace(expected), lookEscape.Replace(actual), verdict,
	}, "\t") + "\n"
	r.rows.WriteString(line)
	if verdict != "ok" {
		r.differences.WriteString(line)
	}
	r.counts[verdict]++
}

func (r *lookReport) output(path string) string {
	var out strings.Builder
	fmt.Fprintln(&out, path)
	out.WriteString(r.differences.String())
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
	{"box", lookLengths(1)},
	{"box-x", lookLengths(1)},
	{"box-y", lookLengths(1)},
	{"color", lookNormalized(lookColors)},
	{"background", lookNormalized(lookColors)},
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
	{"margin", lookLengths(1)},
	{"gap", lookLengths(1)},
	{"radius", lookLengths(1)},
	{"child-count", lookNormalized(lookSpace)},
	{"text", lookNormalized(lookSpace)},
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
)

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
