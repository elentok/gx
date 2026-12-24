package mock

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/skills"
)

var switcherLines = []string{
	`<meta name="viewport" content="width=device-width, initial-scale=1">`,
	`<style>[data-v][hidden]{display:block!important;visibility:hidden;height:0;overflow:hidden}</style>`,
	`<style>body{margin:0}[data-mock-state]{overflow-x:auto}</style>`,
}

// switcherList interleaves its variants; only one entry of B has the label.
const switcherList = `[
  {"name": "a-one", "width": 1280, "url": "https://app.example/1", "variant": "B"},
  {"name": "b-one", "width": 1280, "url": "https://app.example/2", "variant": "A"},
  {"name": "a-two", "width": 1280, "url": "https://app.example/3", "variant": "B", "variant_label": "Dense \"list\""}
]`

const switcherFixtureList = `[
  {"name": "a-one", "width": 1280, "scenario": "basic", "variant": "B"},
  {"name": "b-one", "width": 1280, "scenario": "basic", "variant": "A"},
  {"name": "a-two", "width": 1280, "scenario": "basic", "variant": "B", "variant_label": "Dense \"list\""}
]`

// checkSwitcherFile checks the file saved from switcherList or
// switcherFixtureList.
func checkSwitcherFile(t *testing.T, file string) {
	t.Helper()
	snippet, err := skills.Bundle.ReadFile("gx-prototype/switcher-snippet.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range append([]string{string(snippet)}, switcherLines...) {
		if !strings.Contains(file, want) {
			t.Errorf("file lacks %.80q", want)
		}
	}
	// The snippet's own comment shows the markup too.
	body := strings.Replace(file, string(snippet), "", 1)
	groups := strings.Split(body, "<div data-v=")
	if len(groups) != 3 {
		t.Fatalf("groups = %d, want 2:\n%s", len(groups)-1, body)
	}
	for i, want := range []struct {
		open   string
		states []string
	}{
		{`"B" data-name="Dense &#34;list&#34;">`, []string{"a-one", "a-two"}},
		{`"A" data-name="A">`, []string{"b-one"}},
	} {
		group := groups[i+1]
		if !strings.HasPrefix(group, want.open) {
			t.Errorf("group %d opens %.60q, want %q", i, group, want.open)
		}
		var names []string
		for _, part := range strings.Split(group, `<section data-mock-state="`)[1:] {
			name, _, _ := strings.Cut(part, `"`)
			names = append(names, name)
		}
		if !slices.Equal(names, want.states) {
			t.Errorf("group %d states = %q, want %q", i, names, want.states)
		}
	}
	states, err := mockcapture.Parse([]byte(file))
	if err != nil {
		t.Fatal(err)
	}
	if len(states) != 3 {
		t.Errorf("parsed states = %d, want 3", len(states))
	}
}

func TestSave_Switcher(t *testing.T) {
	f := &saveBrowser{}
	var shot []string
	var screenshots int
	f.fail = func(c saveCall) bool {
		if c.kind == "shot" {
			screenshots++
			// The draft is still there while the render check runs.
			shot = append(shot, draftText(t, c.dir))
		}
		return false
	}
	r := save(t, f, switcherList, "", "--switcher")
	if r.err != nil {
		t.Fatal(r.err)
	}
	checkSwitcherFile(t, r.written(t))
	if screenshots != 3 {
		t.Errorf("screenshots = %d, want one per state", screenshots)
	}
	for _, draft := range shot {
		if strings.Contains(draft, "mk-sw") || strings.Contains(draft, "data-v") {
			t.Errorf("the render check opened a page with the switcher:\n%s", draft)
		}
	}

	plain := save(t, &saveBrowser{}, twoStates, "")
	if plain.err != nil {
		t.Fatal(plain.err)
	}
	file := plain.written(t)
	for _, not := range append([]string{"mk-sw", "data-v"}, switcherLines...) {
		if strings.Contains(file, not) {
			t.Errorf("a save without --switcher holds %q", not)
		}
	}
}

// draftText is the page the render check of a save in dir has open.
func draftText(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".gx-mock-") {
			text, err := os.ReadFile(dir + "/" + e.Name())
			if err != nil {
				t.Fatal(err)
			}
			return string(text)
		}
	}
	t.Fatal("no draft next to the output")
	return ""
}

func TestSaveFixture_Switcher(t *testing.T) {
	r := saveIn(t, fixtureRepo(t), &saveBrowser{}, (&fakeFixtures{}).start, switcherFixtureList, "", "--switcher")
	if r.err != nil {
		t.Fatal(r.err)
	}
	checkSwitcherFile(t, r.written(t))
}

func TestSave_SwitcherRefusals(t *testing.T) {
	entry := func(name, fields string) string {
		return `{"name": "` + name + `", "width": 1280, "url": "https://app.example/"` + fields + `}`
	}
	fixtureEntry := func(name, fields string) string {
		return `{"name": "` + name + `", "width": 1280, "scenario": "basic"` + fields + `}`
	}
	const a, b = `, "variant": "A"`, `, "variant": "B"`
	for _, tc := range []struct {
		name    string
		entries [][2]string
		args    []string
		want    string
	}{
		{"no variant", [][2]string{{"x", a}, {"y", b}, {"z", ""}}, []string{"--switcher"}, `state "z": no variant`},
		{"variant without flag", [][2]string{{"x", a}}, nil, "--switcher"},
		{"label without flag", [][2]string{{"x", `, "variant_label": "L"`}}, nil, "--switcher"},
		{"with leave-out", [][2]string{{"x", a}, {"y", b}}, []string{"--switcher", "--leave-out", "p"}, "--leave-out"},
		{
			"two labels",
			[][2]string{{"x", a + `, "variant_label": "L"`}, {"y", b}, {"z", a + `, "variant_label": "M"`}},
			[]string{"--switcher"},
			`variant "A" has two labels`,
		},
		{"one variant", [][2]string{{"x", a}, {"y", a}}, []string{"--switcher"}, "two variants"},
	} {
		for form, make := range map[string]func(string, string) string{"url": entry, "fixture": fixtureEntry} {
			t.Run(tc.name+"/"+form, func(t *testing.T) {
				var entries []string
				for _, e := range tc.entries {
					entries = append(entries, make(e[0], e[1]))
				}
				list := "[" + strings.Join(entries, ",") + "]"
				f, fx := &saveBrowser{}, &fakeFixtures{}
				dir := t.TempDir()
				if form == "fixture" {
					dir = fixtureRepo(t)
				}
				r := saveIn(t, dir, f, fx.start, list, "old", tc.args...)
				if r.err == nil || !strings.Contains(r.err.Error(), tc.want) {
					t.Errorf("err = %v, want %q", r.err, tc.want)
				}
				if got := r.written(t); got != "old" {
					t.Errorf("output = %q, want it unchanged", got)
				}
				if len(f.calls) > 0 || len(fx.events) > 0 {
					t.Errorf("calls = %d, fixtures = %q, want none", len(f.calls), fx.events)
				}
			})
		}
	}
}
