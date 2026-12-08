package mock

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/testutil/mocklint"
)

const twoStates = `[
  {"name": "epics", "width": 1280, "url": "https://app.example/#/epics"},
  {"name": "gear-menu", "width": 390, "height": 700, "url": "https://app.example/#/gear",
   "clicks": ["[aria-label=\"Menu\"]", "text=Gear"]}
]`

// captured is what the capture script returns for one state.
type captured struct {
	Doc    string `json:"doc"`
	Sample bool   `json:"sample"`
}

type saveCall struct {
	dir  string
	args []string
	// kind is open, settle, click, capture or shot; code is what the browser got.
	kind, code string
}

type saveBrowser struct {
	t     *testing.T
	calls []saveCall
	docs  []captured
	// fail, when it returns true, replaces the reply to that call.
	fail           func(saveCall) bool
	stdout, stderr string
	runErr         error
	// hidden names the parts the screenshot call reports as hidden.
	hidden []string
}

func (f *saveBrowser) run(dir string, args ...string) ([]byte, []byte, error) {
	c := saveCall{dir: dir, args: args, code: args[len(args)-1]}
	if file, ok := strings.CutPrefix(c.code, "--filename="); ok {
		code, err := os.ReadFile(file)
		if err != nil {
			f.t.Fatal(err)
		}
		c.code = string(code)
	}
	switch {
	case strings.Contains(c.code, "data-mock-sample"):
		c.kind = "capture"
	case strings.Contains(c.code, ".screenshot("):
		c.kind = "shot"
	case strings.Contains(c.code, "setViewportSize"):
		c.kind = "open"
	case strings.Contains(c.code, ".click("):
		c.kind = "click"
	case strings.Contains(c.code, "scrollHeight"):
		c.kind = "settle"
	default:
		f.t.Fatalf("unknown call %q", c.code)
	}
	f.calls = append(f.calls, c)
	if f.fail != nil && f.fail(c) {
		return []byte(f.stdout), []byte(f.stderr), f.runErr
	}
	var result any = true
	if c.kind == "capture" {
		doc := captured{Doc: "<!doctype html><html><body>x</body></html>"}
		if len(f.docs) > 0 {
			doc, f.docs = f.docs[0], f.docs[1:]
		}
		result = doc
	}
	if c.kind == "shot" {
		result = map[string]any{"hidden": f.hidden}
	}
	data, _ := json.Marshal(result)
	out, _ := json.Marshal(map[string]any{"isError": false, "result": string(data)})
	return out, []byte(f.stderr), nil
}

type saveRun struct {
	dir, out, stdout string
	err              error
}

// written is the output file's text, empty when there is none.
func (r saveRun) written(t *testing.T) string {
	t.Helper()
	text, err := os.ReadFile(r.out)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return string(text)
}

func save(t *testing.T, f *saveBrowser, list, existing string, args ...string) saveRun {
	t.Helper()
	f.t = t
	dir := t.TempDir()
	r := saveRun{dir: dir, out: filepath.Join(dir, "mock.html")}
	// The default images folder is a temp one.
	t.Setenv("TMPDIR", t.TempDir())
	files := map[string]string{filepath.Join(dir, "states.json"): list}
	if existing != "" {
		files[r.out] = existing
	}
	for path, text := range files {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var stdout bytes.Buffer
	env := cmdbase.Env{Stdout: &stdout, Stderr: &stdout, Getwd: func() (string, error) { return dir, nil }}
	r.err = cmdtest.Run(t, env, append([]string{"mock", "save", "states.json", "--out", "mock.html"}, args...),
		New(Deps{Env: env, Run: mockcapture.Runner(f.run)}))
	r.stdout = stdout.String()
	return r
}

func TestSave_Calls(t *testing.T) {
	f := &saveBrowser{}
	r := save(t, f, twoStates, "", "-s", "app", "--shots", "shots")
	if r.err != nil {
		t.Fatal(r.err)
	}
	var kinds []string
	for _, c := range f.calls {
		kinds = append(kinds, c.kind)
		if c.dir != r.dir {
			t.Errorf("runner dir = %q, want %q", c.dir, r.dir)
		}
		if want := []string{"--json", "-s=app", "run-code"}; !slices.Equal(c.args[:len(c.args)-1], want) {
			t.Errorf("args = %q, want %q", c.args[:len(c.args)-1], want)
		}
	}
	want := []string{"open", "settle", "capture", "open", "settle", "click", "click", "settle", "capture", "shot", "shot"}
	if !slices.Equal(kinds, want) {
		t.Fatalf("calls = %q, want %q", kinds, want)
	}
	for i, parts := range map[int][]string{
		0: {`"width":1280`, `"height":800`, `"https://app.example/#/epics"`},
		3: {`"width":390`, `"height":700`, `"https://app.example/#/gear"`},
		5: {`"[aria-label=\"Menu\"]"`},
		6: {`"text=Gear"`},
	} {
		for _, part := range parts {
			if !strings.Contains(f.calls[i].code, part) {
				t.Errorf("call %d = %q, want %q", i, f.calls[i].code, part)
			}
		}
	}
}

func TestSave_RenderCheck(t *testing.T) {
	docs := func() []captured {
		return []captured{
			{Doc: `<p data-mock-part="head">a</p><p data-mock-part="rows">b</p>`},
			{Doc: `<p data-mock-part="menu">c</p>`},
		}
	}
	names := []string{"epics-mock.png", "epics-head-mock.png", "epics-rows-mock.png", "gear-menu-mock.png", "gear-menu-menu-mock.png"}
	printed := func(r saveRun, shots string) string {
		var b strings.Builder
		for _, name := range names {
			fmt.Fprintln(&b, filepath.Join(shots, name))
		}
		return b.String() + r.out + "\n"
	}

	t.Run("into --shots", func(t *testing.T) {
		r := save(t, &saveBrowser{docs: docs()}, twoStates, "", "--shots", "shots")
		if r.err != nil {
			t.Fatal(r.err)
		}
		if want := printed(r, filepath.Join(r.dir, "shots")); r.stdout != want {
			t.Errorf("stdout = %q, want %q", r.stdout, want)
		}
	})

	t.Run("into a temp directory", func(t *testing.T) {
		r := save(t, &saveBrowser{docs: docs()}, twoStates, "")
		if r.err != nil {
			t.Fatal(r.err)
		}
		first, _, _ := strings.Cut(r.stdout, "\n")
		shots := filepath.Dir(first)
		if filepath.Dir(shots) != filepath.Clean(os.TempDir()) {
			t.Errorf("images in %q, want a new folder in %q", shots, os.TempDir())
		}
		if want := printed(r, shots); r.stdout != want {
			t.Errorf("stdout = %q, want %q", r.stdout, want)
		}
	})

	for _, existing := range []string{"keep me", ""} {
		t.Run("failed with output "+existing, func(t *testing.T) {
			f := &saveBrowser{docs: docs(), hidden: []string{"rows"}}
			r := save(t, f, twoStates, existing, "--shots", "shots")
			if want := `state "epics": part "rows" is hidden`; r.err == nil || r.err.Error() != want {
				t.Errorf("error = %v, want %q", r.err, want)
			}
			if got := r.written(t); got != existing {
				t.Errorf("output = %q, want %q", got, existing)
			}
			if want := filepath.Join(r.dir, "shots", "gear-menu-menu-mock.png"); !strings.Contains(r.stdout, want) {
				t.Errorf("stdout = %q, want the other images", r.stdout)
			}
			entries, err := os.ReadDir(r.dir)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range entries {
				if strings.HasPrefix(e.Name(), ".gx-mock-") {
					t.Errorf("left %s behind", e.Name())
				}
			}
		})
	}
}

func TestSave_WrittenFile(t *testing.T) {
	doc := `<!doctype html><html><head><meta charset="utf-8"><style>p{color:#ff0000}</style></head>` +
		`<body><p data-mock-part="x" title="a &amp; &quot;b&quot;">it's <b>&lt;'</b> & done</p>` +
		`<script data-mock-scroll>scrollTo(0, 120)</script></body></html>`
	f := &saveBrowser{docs: []captured{{Doc: doc}}, stderr: "noise from stderr"}
	r := save(t, f, twoStates, "old")
	if r.err != nil {
		t.Fatal(r.err)
	}
	text := r.written(t)
	states, err := mockcapture.Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	if len(states) != 2 {
		t.Fatalf("states = %d, want 2", len(states))
	}
	first, second := states[0], states[1]
	if !first.Saved || first.Name != "epics" || first.Width != 1280 || first.Height != 800 {
		t.Errorf("first state = %+v", first)
	}
	if second.Name != "gear-menu" || second.Width != 390 || second.Height != 700 {
		t.Errorf("second state = %+v", second)
	}
	if first.Document != doc {
		t.Errorf("document = %q, want %q", first.Document, doc)
	}
	for _, want := range []string{`data-mock-part="x"`, `<meta charset="utf-8">`} {
		if !strings.Contains(text, want) {
			t.Errorf("file does not hold %q", want)
		}
	}
	if strings.Contains(text, "noise from stderr") || strings.Contains(text, "Sample text") {
		t.Errorf("file holds stderr or an unasked note: %q", text)
	}
	if findings := mocklint.Lint("mock.html", text); len(findings) > 0 {
		t.Errorf("lint = %v", findings)
	}
}

func TestSave_SampleNote(t *testing.T) {
	f := &saveBrowser{docs: []captured{{Doc: "<p>a"}, {Doc: "<p>b", Sample: true}}}
	r := save(t, f, twoStates, "")
	if r.err != nil {
		t.Fatal(r.err)
	}
	text := r.written(t)
	note := strings.Index(text, "Sample text, not final")
	if note < 0 || note > strings.Index(text, "<section") || strings.Count(text, "Sample text") != 1 {
		t.Errorf("want one note before the first section: %q", text)
	}
}

func TestSave_StateList(t *testing.T) {
	for _, tc := range []struct{ name, list, want string }{
		{"no name", `[{"width": 1, "url": "u"}]`, "state 1: no name"},
		{"no width", `[{"name": "a", "url": "u"}]`, `state "a": no width`},
		{"no url", `[{"name": "a", "width": 1}]`, `state "a": no url`},
		{"negative height", `[{"name": "a", "width": 1, "height": -1, "url": "u"}]`, `state "a": height`},
		{"unsafe name", `[{"name": "a/b", "width": 1, "url": "u"}]`, `bad state name "a/b"`},
		{"unknown key", `[{"name": "a", "width": 1, "url": "u", "hover": "x"}]`, `unknown field "hover"`},
		{"repeated name", `[{"name": "a", "width": 1, "url": "u"}, {"name": "a", "width": 2, "url": "u"}]`, `two states are named "a"`},
		{"empty list", `[]`, "no states"},
		{"trailing text", `[{"name": "a", "width": 1, "url": "u"}] [`, "after the list"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &saveBrowser{}
			r := save(t, f, tc.list, "")
			if r.err == nil || !strings.Contains(r.err.Error(), tc.want) {
				t.Errorf("error = %v, want %q", r.err, tc.want)
			}
			if len(f.calls) != 0 {
				t.Errorf("calls = %d, want none for a bad list", len(f.calls))
			}
		})
	}
}

func TestSave_Failures(t *testing.T) {
	exit := errors.New("exit status 1")
	for _, tc := range []struct {
		name, kind, stdout, want string
		runErr                   error
	}{
		{"failed click", "click", `{"isError":true,"error":"TimeoutError: waiting for text=Gear"}`, "waiting for text=Gear", nil},
		{"duplicate part", "capture", `{"isError":true,"error":"Error: two rendered parts are named \"head\""}`, `two rendered parts are named "head"`, nil},
		{"asset fetch", "capture", `{"isError":true,"error":"Error: cannot fetch https://app.example/a.png: status 404"}`, "https://app.example/a.png", nil},
		{"not JSON", "capture", "Browser crashed", "Browser crashed", exit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The first state succeeds, so a partial file would show.
			second := false
			f := &saveBrowser{stdout: tc.stdout, stderr: "stderr text", runErr: tc.runErr}
			f.fail = func(c saveCall) bool {
				second = second || c.kind == "open" && strings.Contains(c.code, "#/gear")
				return second && c.kind == tc.kind
			}
			r := save(t, f, twoStates, "keep me")
			if r.err == nil || !strings.Contains(r.err.Error(), tc.want) || !strings.Contains(r.err.Error(), `state "gear-menu"`) {
				t.Errorf("error = %v, want the state name and %q", r.err, tc.want)
			}
			if got := r.written(t); got != "keep me" {
				t.Errorf("output = %q, want it unchanged", got)
			}
		})
	}
}
