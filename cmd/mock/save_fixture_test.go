package mock

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/testutil"
)

// fixtureRepo is a repo whose trunk has the gx fixture.
func fixtureRepo(t *testing.T) string {
	t.Helper()
	dir := testutil.TempRepo(t)
	testutil.WriteFile(t, dir, "testutil/gxfixture/main.go", "package main\n")
	testutil.CommitAll(t, dir, "add fixture")
	return dir
}

// fakeFixtures records each start and stop next to the browser's state calls.
type fakeFixtures struct {
	events []string
	err    error
}

func (f *fakeFixtures) start(_ context.Context, _ string, _ []string, scenario string) (mockcapture.Fixture, error) {
	f.events = append(f.events, "start "+scenario)
	if f.err != nil {
		return mockcapture.Fixture{}, f.err
	}
	return mockcapture.Fixture{
		WebURL:     "http://127.0.0.1:45123/",
		CookieName: "gx_login",
		Cookie:     "secret-session",
		Pages:      map[string]string{"session_1": "http://127.0.0.1:45123/#/agents/abc"},
		Stop: func() error {
			f.events = append(f.events, "stop "+scenario)
			return nil
		},
	}, nil
}

func saveFixture(t *testing.T, f *saveBrowser, fx *fakeFixtures, list, existing string) saveRun {
	t.Helper()
	return saveIn(t, fixtureRepo(t), f, fx.start, list, existing)
}

func stateCalls(f *saveBrowser) []string {
	var codes []string
	for _, c := range f.calls {
		if c.kind == "state" {
			codes = append(codes, c.code)
		}
	}
	return codes
}

const fixtureStates = `[
  {"name": "epics", "width": 1280, "scenario": "basic", "page": "#/epics",
   "clicks": ["#add", "text=Red", "nav > button", "[data-mock-part=\"x\"]"]},
  {"name": "session", "width": 390, "height": 700, "scenario": "agents", "page": "session_1",
   "clicks": ["#proto"], "build_clicks": ["#built"],
   "size_reason": "a short phone with system-ui", "highlight": true}
]`

func TestSaveFixture_StoredFields(t *testing.T) {
	f, fx := &saveBrowser{}, &fakeFixtures{}
	r := saveFixture(t, f, fx, fixtureStates, "")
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
	clicks := []string{"#add", "text=Red", "nav > button", `[data-mock-part="x"]`}
	if first.Scenario != "basic" || first.Page != "#/epics" || first.Width != 1280 || first.Height != 800 ||
		!slices.Equal(first.Clicks, clicks) || !slices.Equal(first.BuildClicks, clicks) ||
		first.SizeReason != "" || first.Highlight {
		t.Errorf("first state = %+v", first)
	}
	if second.Scenario != "agents" || second.Page != "session_1" || second.Width != 390 || second.Height != 700 ||
		!slices.Equal(second.Clicks, []string{"#proto"}) || !slices.Equal(second.BuildClicks, []string{"#built"}) ||
		second.SizeReason != "a short phone with system-ui" || !second.Highlight {
		t.Errorf("second state = %+v", second)
	}
	for _, s := range states {
		if s.Branch != "main" || len(s.Commit) != 40 || s.Time == "" {
			t.Errorf("state %q: branch %q, commit %q, time %q", s.Name, s.Branch, s.Commit, s.Time)
		}
	}
	for _, private := range []string{"45123", "127.0.0.1", "secret-session"} {
		if strings.Contains(text, private) {
			t.Errorf("file holds %q", private)
		}
	}
}

func TestSaveFixture_OpensEachStateOnAFreshFixture(t *testing.T) {
	f, fx := &saveBrowser{}, &fakeFixtures{}
	f.fail = func(c saveCall) bool {
		if c.kind == "state" {
			fx.events = append(fx.events, "open")
		}
		return false
	}
	r := saveFixture(t, f, fx, fixtureStates, "")
	if r.err != nil {
		t.Fatal(r.err)
	}
	want := []string{"start basic", "open", "stop basic", "start agents", "open", "stop agents"}
	if !slices.Equal(fx.events, want) {
		t.Errorf("events = %q, want %q", fx.events, want)
	}
	codes := stateCalls(f)
	if len(codes) != 2 {
		t.Fatalf("state calls = %d, want 2", len(codes))
	}
	for i, parts := range [][]string{
		{`"url":"http://127.0.0.1:45123/#/epics"`, `"width":1280`, `"#add"`, "addCookies", `"secret-session"`, "data-mock-sample"},
		{`"url":"http://127.0.0.1:45123/#/agents/abc"`, `"width":390`, `"clicks":["#proto"]`},
	} {
		for _, part := range parts {
			if !strings.Contains(codes[i], part) {
				t.Errorf("state %d script does not hold %q", i, part)
			}
		}
	}
}

func TestSaveFixture_Refusals(t *testing.T) {
	const sizes = "390x844, 744x1133 or 1280x800"
	for _, tc := range []struct {
		name, state string
		want        []string
	}{
		{"old list", `"width": 1280, "url": "https://app.example/"`, []string{"no scenario"}},
		{"url field", `"width": 1280, "scenario": "basic", "url": "#/x"`, []string{"url", "page"}},
		{"odd size", `"width": 1024, "scenario": "basic"`, []string{"1024x800", sizes, "size_reason"}},
		{"phone with no height", `"width": 390, "scenario": "basic"`, []string{"390x800", sizes}},
		{"page with a scheme", `"width": 1280, "scenario": "basic", "page": "https://app.example/x"`, []string{"page"}},
		{"page with a host", `"width": 1280, "scenario": "basic", "page": "//app.example/x"`, []string{"page"}},
		{"page with a port", `"width": 1280, "scenario": "basic", "page": "localhost:3000/x"`, []string{"page"}},
		{"unknown field", `"width": 1280, "scenario": "basic", "hover": "x"`, []string{`unknown field "hover"`, "build_clicks"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, fx := &saveBrowser{}, &fakeFixtures{}
			// The good first state shows that the whole list is checked first.
			list := `[{"name": "ok", "width": 1280, "scenario": "basic"}, {"name": "bad", ` + tc.state + `}]`
			r := saveFixture(t, f, fx, list, "keep me")
			if r.err == nil {
				t.Fatal("saved, want a refusal")
			}
			for _, want := range append(tc.want, `"bad"`) {
				// A decode error cannot name the state.
				if want == `"bad"` && tc.name == "unknown field" {
					continue
				}
				if !strings.Contains(r.err.Error(), want) {
					t.Errorf("error = %v, want %q", r.err, want)
				}
			}
			if len(f.calls) != 0 || len(fx.events) != 0 {
				t.Errorf("calls = %d, fixture events = %q, want none", len(f.calls), fx.events)
			}
			if got := r.written(t); got != "keep me" {
				t.Errorf("output = %q, want it unchanged", got)
			}
		})
	}
}

func TestSaveFixture_Failures(t *testing.T) {
	for _, tc := range []struct {
		name, page, want string
		startErr         error
		stateReply       string
		events           []string
	}{
		{"fixture does not start", "", "no such scenario", errors.New("no such scenario"), "",
			[]string{"start basic"}},
		{"unknown page", "nowhere", `"nowhere"`, nil, "",
			[]string{"start basic", "stop basic"}},
		{"failed click", "", `click "#gone" failed`, nil,
			`{"isError":false,"result":"{\"failure\":{\"kind\":\"click\",\"click\":\"#gone\",\"message\":\"m\"}}"}`,
			[]string{"start basic", "stop basic"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &saveBrowser{stdout: tc.stateReply}
			f.fail = func(c saveCall) bool { return tc.stateReply != "" && c.kind == "state" }
			fx := &fakeFixtures{err: tc.startErr}
			list := `[{"name": "a", "width": 1280, "scenario": "basic", "page": "` + tc.page + `"}]`
			r := saveFixture(t, f, fx, list, "keep me")
			if r.err == nil || !strings.Contains(r.err.Error(), tc.want) || !strings.Contains(r.err.Error(), `state "a"`) {
				t.Errorf("error = %v, want the state name and %q", r.err, tc.want)
			}
			if !slices.Equal(fx.events, tc.events) {
				t.Errorf("events = %q, want %q", fx.events, tc.events)
			}
			if got := r.written(t); got != "keep me" {
				t.Errorf("output = %q, want it unchanged", got)
			}
		})
	}
}
