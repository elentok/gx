package mock

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/testutil/mockcheck"
)

const (
	savedSection = `<section data-mock-state="menu" data-mock-width="390" data-mock-height="700">
<iframe title="menu" srcdoc='<!doctype html><html><body><p data-mock-part="head" title="a &amp;amp; b">it&#39;s &amp; done</p></body></html>'></iframe>
</section>`
	handSection = `<section data-mock-state="list" data-mock-width="1280">
<h1 data-mock-part="title">T</h1><ul data-mock-part="rows"></ul>
</section>`
)

type call struct {
	dir  string
	args []string
	job  job
	doc  string
}

// job is the data the shoot script receives.
type job struct {
	URL     string            `json:"url"`
	File    string            `json:"file"`
	Headers map[string]string `json:"headers"`
	Width   int               `json:"width"`
	Height  int               `json:"height"`
	Section *int              `json:"section"`
	Image   string            `json:"image"`
	Parts   []struct {
		Name  string `json:"name"`
		Image string `json:"image"`
	} `json:"parts"`
}

type fakeBrowser struct {
	t      *testing.T
	calls  []call
	hidden []string
	// answer, when set, replaces the successful reply.
	answer func() (stdout, stderr []byte, err error)
	stderr string
}

func (f *fakeBrowser) run(dir string, args ...string) ([]byte, []byte, error) {
	c := call{dir: dir, args: args}
	_, rest, ok := strings.Cut(args[len(args)-1], "const job = ")
	if !ok {
		f.t.Fatalf("no job in %q", args)
	}
	if err := json.NewDecoder(strings.NewReader(rest)).Decode(&c.job); err != nil {
		f.t.Fatal(err)
	}
	doc, err := os.ReadFile(c.job.File)
	if err != nil {
		f.t.Fatal(err)
	}
	c.doc = string(doc)
	f.calls = append(f.calls, c)
	if f.answer != nil {
		return f.answer()
	}
	hidden := []string{}
	for _, p := range c.job.Parts {
		if slices.Contains(f.hidden, p.Name) {
			hidden = append(hidden, p.Name)
		}
	}
	result, _ := json.Marshal(map[string]any{"hidden": hidden})
	out, _ := json.Marshal(map[string]any{"isError": false, "result": string(result)})
	return out, []byte(f.stderr), nil
}

type shotRun struct {
	dir, out, stdout string
	err              error
}

func shoot(t *testing.T, f *fakeBrowser, html string, args ...string) shotRun {
	t.Helper()
	return runMock(t, f, html, "shot", "shots", args...)
}

func look(t *testing.T, f *fakeBrowser, html string, args ...string) shotRun {
	t.Helper()
	return runMock(t, f, html, "look", "looks", args...)
}

func runMock(t *testing.T, f *fakeBrowser, html, verb, out string, args ...string) shotRun {
	t.Helper()
	f.t = t
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "m.html"), []byte(html), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	env := cmdbase.Env{Stdout: &stdout, Stderr: &stdout, Getwd: func() (string, error) { return dir, nil }}
	err := cmdtest.Run(t, env, append([]string{"mock", verb, "m.html", "--out", out}, args...),
		New(Deps{Env: env, Run: mockcapture.Runner(f.run)}))
	return shotRun{dir: dir, out: filepath.Join(dir, out), stdout: stdout.String(), err: err}
}

func (r shotRun) lines(names ...string) string {
	var b strings.Builder
	for _, name := range names {
		fmt.Fprintln(&b, filepath.Join(r.out, name))
	}
	return b.String()
}

func partNames(j job) []string {
	names := []string{}
	for _, p := range j.Parts {
		names = append(names, p.Name)
	}
	return names
}

type lookReading struct {
	Status string            `json:"status"`
	Values map[string]string `json:"values,omitempty"`
}

type lookPair struct {
	Mock  lookReading `json:"mock"`
	Built lookReading `json:"built"`
}

func lookReply(t *testing.T, parts map[string]lookPair) *fakeBrowser {
	t.Helper()
	result, err := json.Marshal(map[string]any{"parts": parts})
	if err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(map[string]any{"isError": false, "result": string(result)})
	if err != nil {
		t.Fatal(err)
	}
	return &fakeBrowser{answer: func() ([]byte, []byte, error) { return out, nil, nil }}
}

func lookValues() map[string]string {
	return map[string]string{
		"opacity": "1", "box": "40px 20px", "box-x": "8px", "box-y": "16px",
		"color": "rgba(0, 0, 0, 1)", "background": "rgba(0, 0, 0, 0)",
		"border": "none", "outline": "none", "box-shadow": "none",
		"fill": "none", "stroke": "none", "transform": "none",
		"font-family": "sans-serif", "font-size": "16px", "font-weight": "400",
		"padding": "0px", "gap": "8px", "radius": "0px",
		"child-count": "3", "text": "Title",
	}
}

func lookRows(t *testing.T, r shotRun) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(r.out, "look.tsv"))
	if err != nil {
		t.Fatalf("look.tsv was not written: %v", err)
	}
	header, rows, _ := strings.Cut(string(data), "\n")
	if header != "# gx-mock-look 2" {
		t.Fatalf("look.tsv header = %q", header)
	}
	coverage, rows, _ := strings.Cut(rows, "\n")
	if !strings.HasPrefix(coverage, "\tstate\t") {
		t.Fatalf("look.tsv state coverage = %q", coverage)
	}
	if rows == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(rows, "\n"), "\n")
}

func TestLook_BothForms(t *testing.T) {
	for _, tc := range []struct {
		name, html, state, part, children string
	}{
		{"hand-written", handSection, "list", "title", "4"},
		// look refuses a touch state.
		{"saved", strings.Replace(savedSection, `"390"`, `"1280"`, 1), "menu", "head", "2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expected := lookValues()
			changes := map[string]string{
				"color": "rgba(200, 0, 0, 1)", "gap": "16px",
				"text": "Titel", "child-count": tc.children,
			}
			actual := maps.Clone(expected)
			maps.Copy(actual, changes)
			f := lookReply(t, map[string]lookPair{
				tc.part: {Mock: lookReading{"present", expected}, Built: lookReading{"present", actual}},
			})
			r := look(t, f, tc.html, "--state", tc.state, "--part", tc.part, "-s", "look-test")
			if r.err != nil {
				t.Fatal(r.err)
			}
			rows := lookRows(t, r)
			if len(rows) != len(expected) {
				t.Fatalf("look.tsv rows = %q, want one row for each of %d properties", rows, len(expected))
			}
			for property, value := range expected {
				got, verdict := value, "ok"
				if change, changed := changes[property]; changed {
					got, verdict = change, "diff"
				}
				want := strings.Join([]string{tc.state, tc.part, property, value, got, verdict}, "\t")
				if !slices.Contains(rows, want) {
					t.Errorf("look.tsv rows = %q, want row %q", rows, want)
				}
			}
			if len(f.calls) != 1 || !slices.Contains(f.calls[0].args, "-s=look-test") ||
				!slices.Equal(partNames(f.calls[0].job), []string{tc.part}) {
				t.Errorf("browser calls = %+v, want one for %q in session look-test", f.calls, tc.part)
			}
		})
	}
}

func TestLook_MissingBuiltPart(t *testing.T) {
	for _, status := range []string{"missing", "hidden"} {
		t.Run(status, func(t *testing.T) {
			f := lookReply(t, map[string]lookPair{
				"title": {Mock: lookReading{"present", lookValues()}, Built: lookReading{Status: status}},
			})
			r := look(t, f, handSection, "--part", "title")
			// The only listed part is gone, so the page is reported as the wrong one.
			if r.err == nil || !strings.Contains(r.err.Error(), "wrong page") {
				t.Fatalf("error = %v, want a wrong page error", r.err)
			}
			want := "list\ttitle\tpart\tpresent\tabsent\tmissing"
			if rows := lookRows(t, r); !slices.Equal(rows, []string{want}) {
				t.Errorf("look.tsv rows = %q, want [%q]", rows, want)
			}
			if !strings.Contains(r.stdout, want) {
				t.Errorf("stdout = %q, want row %q", r.stdout, want)
			}
		})
	}
}

func TestLook_BadMockParts(t *testing.T) {
	const html = `<section data-mock-state="a" data-mock-width="1000">
<p data-mock-part="ok">x</p><p data-mock-part="gone">x</p>
<p data-mock-part="twice">x</p><p data-mock-part="twice">y</p>
</section>`
	values := lookReading{"present", lookValues()}
	f := lookReply(t, map[string]lookPair{
		"ok":   {Mock: values, Built: values},
		"gone": {Mock: lookReading{Status: "hidden"}, Built: values},
	})
	r := look(t, f, html, "--part", "ok", "--part", "gone", "--part", "twice", "--part", "nosuch")
	if r.err == nil {
		t.Fatal("want an error for missing, hidden and duplicated mock parts")
	}
	for _, want := range []string{
		`state "a": part "gone" is hidden`,
		`state "a": part "twice" is duplicated`,
		`state "a": part "nosuch" is missing`,
	} {
		if !strings.Contains(r.err.Error(), want) {
			t.Errorf("error = %q, want %q", r.err, want)
		}
	}
	rows := lookRows(t, r)
	for _, want := range []string{
		"a\tok\ttext\tTitle\tTitle\tok",
		"a\tgone\tmock-part\tpresent\thidden\tinvalid-mock",
		"a\ttwice\tmock-part\tpresent\tduplicated\tinvalid-mock",
		"a\tnosuch\tmock-part\tpresent\tmissing\tinvalid-mock",
	} {
		if !slices.Contains(rows, want) {
			t.Errorf("look.tsv rows = %q, want row %q", rows, want)
		}
	}
}

func TestLook_WholeStateEvidence(t *testing.T) {
	for _, tc := range []struct {
		name, mockStatus, wantProblem string
		args                          []string
	}{
		{name: "complete", mockStatus: "present", args: []string{"--state", "list"}},
		{name: "filtered", mockStatus: "present", args: []string{"--part", "title"}, wantProblem: "part-filtered"},
		{name: "missing", mockStatus: "missing", wantProblem: "missing"},
		{name: "hidden", mockStatus: "hidden", wantProblem: "hidden"},
		{name: "duplicated", mockStatus: "duplicated", wantProblem: "duplicated"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			values := lookReading{"present", lookValues()}
			r := look(t, lookReply(t, map[string]lookPair{
				"title": {Mock: values, Built: values},
				"rows":  {Mock: lookReading{tc.mockStatus, values.Values}, Built: values},
			}), handSection, tc.args...)
			if tc.mockStatus == "present" {
				if r.err != nil {
					t.Fatal(r.err)
				}
			} else if want := `state "list": part "rows" is ` + tc.mockStatus; r.err == nil || !strings.Contains(r.err.Error(), want) {
				t.Fatalf("mock look error = %v, want %q", r.err, want)
			}

			citation := "list: pass helper " + filepath.Join(r.out, "look.tsv")
			problems, viewed := mockcheck.Validate(citation + " | [data-mock-part=title] | [data-mock-part=title]")
			if len(problems) != 0 || len(viewed) != 1 {
				t.Errorf("clean title citation got problems %v and confirmations %v", problems, viewed)
			}
			problems, viewed = mockcheck.Validate(citation + " | [data-mock-state=list] | main")
			if tc.wantProblem == "" {
				if len(problems) != 0 || len(viewed) != 1 {
					t.Errorf("complete state citation got problems %v and confirmations %v", problems, viewed)
				}
			} else if len(problems) != 1 || !strings.Contains(problems[0], tc.wantProblem) || len(viewed) != 0 {
				t.Errorf("whole-state citation got problems %v and confirmations %v, want rejection containing %q", problems, viewed, tc.wantProblem)
			}
			if tc.mockStatus != "present" {
				problems, viewed = mockcheck.Validate(citation + " | [data-mock-part=rows] | [data-mock-part=rows]")
				if len(problems) != 1 || !strings.Contains(problems[0], tc.mockStatus) || len(viewed) != 0 {
					t.Errorf("invalid rows citation got problems %v and confirmations %v, want rejection containing %q", problems, viewed, tc.mockStatus)
				}
			}
		})
	}
}

func TestLook_NoParts(t *testing.T) {
	const html = `<section data-mock-state="a" data-mock-width="1000"><p>Text</p></section>`
	r := look(t, lookReply(t, nil), html)
	if r.err != nil {
		t.Fatal(r.err)
	}
	if rows := lookRows(t, r); len(rows) != 0 {
		t.Errorf("look.tsv rows = %q, want no rows", rows)
	}
	if want := `state "a": no data-mock-part elements`; !strings.Contains(r.stdout, want) {
		t.Errorf("stdout = %q, want %q", r.stdout, want)
	}
}

func TestShot_BothForms(t *testing.T) {
	f := &fakeBrowser{stderr: "{ noise on stderr"}
	html := "<body>" + savedSection + handSection + "</body>"
	r := shoot(t, f, html)
	if r.err != nil {
		t.Fatal(r.err)
	}
	if want := r.lines("menu-mock.png", "menu-head-mock.png", "list-mock.png", "list-title-mock.png", "list-rows-mock.png"); r.stdout != want {
		t.Errorf("stdout = %q, want %q", r.stdout, want)
	}
	if info, err := os.Stat(r.out); err != nil || !info.IsDir() {
		t.Errorf("out directory not created: %v", err)
	}
	if len(f.calls) != 2 {
		t.Fatalf("calls = %d, want 2", len(f.calls))
	}
	saved, hand := f.calls[0], f.calls[1]

	if want := `<!doctype html><html><body><p data-mock-part="head" title="a &amp; b">it's & done</p></body></html>`; saved.doc != want {
		t.Errorf("saved document = %q, want %q", saved.doc, want)
	}
	if saved.job.Width != 390 || saved.job.Height != 700 || saved.job.Section != nil {
		t.Errorf("saved job = %+v, want a 390x700 viewport image", saved.job)
	}
	if hand.doc != html {
		t.Errorf("hand-written document = %q, want the mock file", hand.doc)
	}
	if hand.job.Width != 1280 || hand.job.Height != 800 || hand.job.Section == nil || *hand.job.Section != 1 {
		t.Errorf("hand-written job = %+v, want section 1 at 1280x800", hand.job)
	}
	for _, c := range f.calls {
		csp := c.job.Headers["content-security-policy"]
		if !strings.HasPrefix(csp, "sandbox allow-scripts") || !strings.HasSuffix(csp, "connect-src 'none'") {
			t.Errorf("policy = %q", csp)
		}
		if c.job.URL != "https://sandbox.invalid/" {
			t.Errorf("url = %q", c.job.URL)
		}
		if c.dir != r.dir {
			t.Errorf("runner dir = %q, want %q", c.dir, r.dir)
		}
		if want := []string{"--json", "run-code"}; !slices.Equal(c.args[:len(c.args)-1], want) {
			t.Errorf("args = %q, want %q", c.args[:len(c.args)-1], want)
		}
	}
}

func TestShot_Choosing(t *testing.T) {
	for _, tc := range []struct {
		name   string
		args   []string
		images []string
	}{
		{"state", []string{"--state", "list"}, []string{"list-mock.png", "list-title-mock.png", "list-rows-mock.png"}},
		{"part alone picks the states that hold it", []string{"--part", "rows"}, []string{"list-mock.png", "list-rows-mock.png"}},
		{"parts across states", []string{"--part", "rows", "--part", "head"}, []string{"menu-mock.png", "menu-head-mock.png", "list-mock.png", "list-rows-mock.png"}},
		{"state and part", []string{"--state", "list", "--part", "title"}, []string{"list-mock.png", "list-title-mock.png"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := shoot(t, &fakeBrowser{}, savedSection+handSection, tc.args...)
			if r.err != nil {
				t.Fatal(r.err)
			}
			if want := r.lines(tc.images...); r.stdout != want {
				t.Errorf("stdout = %q, want %q", r.stdout, want)
			}
		})
	}
}

func TestShot_Session(t *testing.T) {
	f := &fakeBrowser{}
	if r := shoot(t, f, handSection, "-s", "mockshot"); r.err != nil {
		t.Fatal(r.err)
	}
	if len(f.calls) != 1 || !slices.Contains(f.calls[0].args, "-s=mockshot") {
		t.Errorf("calls = %+v, want one with -s=mockshot", f.calls)
	}
}

func TestShot_BadParts(t *testing.T) {
	html := `<section data-mock-state="a" data-mock-width="300">
<p data-mock-part="ok">x</p><p data-mock-part="gone">x</p><p data-mock-part="twice">x</p><p data-mock-part="twice">y</p>
</section>`
	f := &fakeBrowser{hidden: []string{"gone"}}
	r := shoot(t, f, html, "--part", "ok", "--part", "gone", "--part", "twice", "--part", "nosuch")
	if r.err == nil {
		t.Fatal("want an error")
	}
	for _, want := range []string{
		`state "a": part "gone" is hidden`,
		`state "a": part "twice" is duplicated`,
		`state "a": part "nosuch" is missing`,
	} {
		if !strings.Contains(r.err.Error(), want) {
			t.Errorf("error = %q, want %q", r.err, want)
		}
	}
	if want := r.lines("a-mock.png", "a-ok-mock.png"); r.stdout != want {
		t.Errorf("stdout = %q, want %q", r.stdout, want)
	}
	if len(f.calls) != 1 || !slices.Equal(partNames(f.calls[0].job), []string{"ok", "gone"}) {
		t.Errorf("calls = %+v, want only parts ok and gone sent to the browser", f.calls)
	}
}

func TestShot_ImageNameClash(t *testing.T) {
	section := func(state, body string) string {
		return `<section data-mock-state="` + state + `" data-mock-width="300">` + body + `</section>`
	}
	for _, tc := range []struct{ name, html, want string }{
		{"part and state", section("epics", `<p data-mock-part="menu">x</p>`) + section("epics-menu", ""),
			`state "epics" part "menu" and state "epics-menu" would both write epics-menu-mock.png`},
		{"two states", section("epics", "") + section("epics", ""),
			`state "epics" and state "epics" would both write epics-mock.png`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeBrowser{}
			r := shoot(t, f, tc.html)
			if r.err == nil || !strings.Contains(r.err.Error(), tc.want) {
				t.Errorf("error = %v, want %q", r.err, tc.want)
			}
			if len(f.calls) != 0 {
				t.Errorf("calls = %d, want no screenshot", len(f.calls))
			}
		})
	}
}

func TestShot_Refusals(t *testing.T) {
	for _, tc := range []struct {
		name, html string
		args       []string
		want       string
	}{
		{"iframe with no height", `<section data-mock-state="tall" data-mock-width="390"><iframe srcdoc='<p>'></iframe></section>`, nil, `state "tall" has no data-mock-height`},
		{"no width", `<section data-mock-state="w"></section>`, nil, `state "w" has no data-mock-width`},
		{"unknown state", handSection, []string{"--state", "nosuch"}, `no state "nosuch"`},
		{"no states", `<p>`, nil, "no data-mock-state"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := shoot(t, &fakeBrowser{}, tc.html, tc.args...)
			if r.err == nil || !strings.Contains(r.err.Error(), tc.want) {
				t.Errorf("error = %v, want %q", r.err, tc.want)
			}
		})
	}
}

func TestShot_BrowserFailures(t *testing.T) {
	for _, tc := range []struct {
		name           string
		stdout, stderr string
		runErr         error
		want           string
	}{
		{"run-code error", `{"isError":true,"error":"TimeoutError: boom"}`, "", nil, "TimeoutError: boom"},
		{"session not open", "The browser 'x' is not open", "", errors.New("exit status 1"), "The browser 'x' is not open"},
		{"stderr only", "", "command not found here", errors.New("exit status 1"), "command not found here"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeBrowser{answer: func() ([]byte, []byte, error) {
				return []byte(tc.stdout), []byte(tc.stderr), tc.runErr
			}}
			r := shoot(t, f, handSection)
			if r.err == nil || !strings.Contains(r.err.Error(), tc.want) {
				t.Errorf("error = %v, want %q", r.err, tc.want)
			}
		})
	}
}
