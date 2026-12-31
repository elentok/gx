package mockcapture

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/url"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/elentok/gx/git"
)

// fixtureState is one entry of the state list in a project with the gx fixture.
type fixtureState struct {
	Name     string `json:"name"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	Scenario string `json:"scenario"`
	// Page is a fixture page name, or a route on the fixture's web address.
	Page   string   `json:"page"`
	Clicks []string `json:"clicks"`
	// BuildClicks opens the state in the built app; absent means Clicks.
	BuildClicks []string `json:"build_clicks"`
	SizeReason  string   `json:"size_reason"`
	Highlight   bool     `json:"highlight"`
	// URL is the other list form's field, taken only to be refused by name.
	URL string `json:"url"`
	variantFields
	// keep is the parts of the stored state that the capture waits for.
	keep []string
}

// keptParts is the parts of a stored state that a new capture of it must not
// lose. A nil mayDrop lets none go.
func keptParts(old State, mayDrop func(part string) bool) []string {
	return slices.DeleteFunc(slices.Clone(old.Parts), func(part string) bool { return mayDrop != nil && mayDrop(part) })
}

// keepStoredParts sets keep on each state that replaces one of the mock at out.
// A mock that is missing or does not parse has nothing to keep.
func keepStoredParts(states []fixtureState, out string, leftOut []string) {
	src, err := os.ReadFile(out)
	if err != nil {
		return
	}
	stored, _ := Parse(src)
	for i := range states {
		if j := slices.IndexFunc(stored, func(s State) bool { return s.Name == states[i].Name }); j >= 0 {
			states[i].keep = keptParts(stored[j], func(part string) bool { return slices.Contains(leftOut, part) })
		}
	}
}

const fixtureFields = "name, width, height, scenario, page, clicks, build_clicks, size_reason, highlight, " +
	"variant and variant_label"

// standardSizes are the sizes that need no size_reason.
var standardSizes = map[[2]int]bool{{390, 844}: true, {744, 1133}: true, {1280, 800}: true}

func readFixtureList(file string, switcher bool) ([]fixtureState, []variantName, error) {
	states, err := decodeList[fixtureState](file, fixtureFields)
	if err != nil {
		return nil, nil, err
	}
	seen := map[string]bool{}
	variants := variantCheck{switcher: switcher}
	for i := range states {
		s := &states[i]
		if err := checkState(i, s.Name, s.Width, &s.Height, seen); err != nil {
			return nil, nil, err
		}
		if err := variants.add(s.Name, s.variantFields); err != nil {
			return nil, nil, err
		}
		switch {
		case s.Scenario == "":
			return nil, nil, fmt.Errorf("state %q: no scenario", s.Name)
		case s.URL != "":
			return nil, nil, fmt.Errorf("state %q: url is not taken here: name a scenario and a page", s.Name)
		case !standardSizes[[2]int{s.Width, s.Height}] && s.SizeReason == "":
			return nil, nil, fmt.Errorf("state %q: %dx%d is not 390x844, 744x1133 or 1280x800: add a size_reason",
				s.Name, s.Width, s.Height)
		}
		// The stored page must hold no port, which changes with each fixture.
		if ref, err := url.Parse(s.Page); err != nil || ref.Scheme != "" || ref.Host != "" {
			return nil, nil, fmt.Errorf("state %q: page %q is not a fixture page name or a route", s.Name, s.Page)
		}
		if s.BuildClicks == nil {
			s.BuildClicks = s.Clicks
		}
	}
	names, err := variants.done()
	return states, names, err
}

// saveFromFixture is Save for a project with the gx fixture.
func saveFromFixture(b Browser, req SaveRequest, w io.Writer) error {
	states, variants, err := readFixtureList(req.List, req.Switcher)
	if err != nil {
		return fmt.Errorf("%s: %w", req.List, err)
	}
	now := time.Now()
	stamp, err := saveStamp(b.Dir, now)
	if err != nil {
		return err
	}
	root, err := git.Toplevel(b.Dir)
	if err != nil {
		return err
	}
	commit, err := git.RevParse(root, "HEAD")
	if err != nil {
		return err
	}
	branch, err := git.CurrentBranch(root)
	if err != nil {
		return err
	}
	source := []string{
		"branch", branch, "commit", strings.TrimSpace(commit), "time", now.UTC().Format(time.RFC3339),
	}
	if len(req.LeaveOut) > 0 {
		names := make([]string, len(states))
		for i, s := range states {
			names[i] = s.Name
		}
		if err := checkFullStates(req.Out, names); err != nil {
			return err
		}
	}
	keepStoredParts(states, req.Out, req.LeaveOut)
	saved, err := captureFixtureStates(b, req.StartFixture, states, source, req.LeaveOut)
	if err != nil {
		return err
	}
	return writeMock(b, req, stamp, saved, variants, w)
}

// captureFixtureStates returns one section per state. source is the key and
// value pairs that say which tree the states come from.
func captureFixtureStates(b Browser, start FixtureStarter, states []fixtureState, source, leftOut []string) (savedStates, error) {
	var saved savedStates
	if start == nil {
		start = StartGxFixture
	}
	// The fixture has its own process group, so an interrupt does not reach it:
	// cancel instead of dying, and stop it on the way out.
	ctx, stopNotify := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopNotify()
	for _, s := range states {
		got, err := captureFixtureState(ctx, b, start, s, leftOut)
		var failure *StateFailure
		if errors.As(err, &failure) && failure.Kind == "click" {
			if failure.Unreachable {
				got, err = capturedState{unreachable: true}, nil
			} else {
				err = withLeftOut(err, leftOut)
			}
		}
		if err != nil {
			return saved, fmt.Errorf("state %q: %w", s.Name, err)
		}
		attrs, err := openFieldAttrs(s, source)
		if err != nil {
			return saved, err
		}
		saved.add(s.Name, s.Width, s.Height, attrs, s.variantFields, leftOut, got)
	}
	return saved, nil
}

// captureFixtureState opens the state on its own fresh fixture and returns its
// document.
func captureFixtureState(ctx context.Context, b Browser, start FixtureStarter, s fixtureState, leftOut []string) (got capturedState, err error) {
	step, err := captureStep(true, leftOut...)
	if err != nil {
		return got, err
	}
	fixture, err := start(ctx, b.Dir, b.Env, s.Scenario)
	if err != nil {
		return got, err
	}
	defer func() { err = errors.Join(err, fixture.Stop()) }()
	address, err := fixture.PageURL(s.Page)
	if err != nil {
		return got, err
	}
	signIn, err := fixture.SignIn()
	if err != nil {
		return got, err
	}
	open := StateOpen{URL: address, Width: s.Width, Height: s.Height, Clicks: s.Clicks, SignIn: signIn, Step: step, Hide: hideFunction(leftOut), LeftOut: leftOut, Parts: s.keep}
	if err := OpenState(ctx, b, open, &got); err != nil {
		return got, err
	}
	return got, got.check()
}

// PageURL is the address of a stored state's page on the fixture.
func (f Fixture) PageURL(page string) (string, error) {
	if address, ok := f.Pages[page]; ok {
		return address, nil
	}
	if page == "" {
		return f.WebURL, nil
	}
	if !strings.HasPrefix(page, "#") && !strings.HasPrefix(page, "/") {
		return "", fmt.Errorf("page %q is not a page of the fixture, and not a route that starts with # or /", page)
	}
	web, err := url.Parse(f.WebURL)
	if err != nil {
		return "", err
	}
	ref, err := url.Parse(page)
	if err != nil {
		return "", err
	}
	return web.ResolveReference(ref).String(), nil
}

// SignIn is the StateOpen.SignIn of the fixture; empty when the scenario starts
// signed out.
func (f Fixture) SignIn() (string, error) {
	if f.Cookie == "" {
		return "", nil
	}
	cookie, err := json.Marshal(map[string]any{"name": f.CookieName, "value": f.Cookie, "url": f.WebURL, "secure": true})
	if err != nil {
		return "", err
	}
	return "async page => { await page.context().addCookies([" + string(cookie) + "]) }", nil
}

// openFieldAttrs is the attributes that parseOpenFields reads.
func openFieldAttrs(s fixtureState, source []string) (string, error) {
	var b strings.Builder
	add := func(key, value string) {
		fmt.Fprintf(&b, " data-mock-%s=\"%s\"", key, html.EscapeString(value))
	}
	add("scenario", s.Scenario)
	add("page", s.Page)
	for _, list := range []struct {
		key    string
		clicks []string
	}{{"clicks", s.Clicks}, {"build-clicks", s.BuildClicks}} {
		data, err := json.Marshal(append([]string{}, list.clicks...))
		if err != nil {
			return "", err
		}
		add(list.key, string(data))
	}
	if s.SizeReason != "" {
		add("size-reason", s.SizeReason)
	}
	if s.Highlight {
		add("highlight", "true")
	}
	for i := 0; i+1 < len(source); i += 2 {
		add(source[i], source[i+1])
	}
	return b.String(), nil
}
