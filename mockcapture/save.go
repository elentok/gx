package mockcapture

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/mockresults"
)

//go:embed capture.js
var captureScript string

// ScrollRestore is the code a saved document runs after its window scroll to put the scrolled boxes
// back. capture.js holds a copy of it, and mock lint accepts no other text. It runs again once images
// and fonts have loaded, because until then a box may be too short to hold its position.
const ScrollRestore = `;(() => { const restore = () => { for (const el of document.querySelectorAll("[data-mock-scroll-left], [data-mock-scroll-top]")) el.scrollTo({ left: el.getAttribute("data-mock-scroll-left"), top: el.getAttribute("data-mock-scroll-top"), behavior: "instant" }) }; restore(); addEventListener("load", restore); document.fonts.ready.then(restore) })()`

const (
	openScript = `async page => {
  const job = __JOB__;
  await page.setViewportSize({ width: job.width, height: job.height });
  // Through a blank page, or a URL that differs only after # keeps the last state's menu and scroll.
  await page.goto('about:blank');
  await page.goto(job.url);
  await page.mouse.move(0, 0);
  return true;
}`
	clickScript = `async page => {
  await page.locator(__JOB__).click({ timeout: 5000 });
  return true;
}`
	// settleScript waits until the page stops filling in. It gives up after a
	// while, so a page with a ticker still saves. Not networkidle: an app with an
	// event stream may never reach it.
	settleScript = `async page => {
  const end = Date.now() + 20000;
  let last = null;
  let since = Date.now();
  while (Date.now() < end) {
    // A navigation destroys the context: that counts as a change.
    const now = await page
      .evaluate(() => document.getElementsByTagName('*').length + ':' + document.documentElement.scrollHeight)
      .catch(() => null);
    if (now === null || now !== last) {
      last = now;
      since = Date.now();
    } else if (Date.now() - since >= 500) {
      break;
    }
    await page.waitForTimeout(100);
  }
  return true;
}`
)

// saveState is one entry of the state list.
type saveState struct {
	Name   string   `json:"name"`
	Width  int      `json:"width"`
	Height int      `json:"height"`
	URL    string   `json:"url"`
	Clicks []string `json:"clicks"`
	variantFields
}

type capturedState struct {
	Doc    string `json:"doc"`
	Sample bool   `json:"sample"`
	// Matched is the left-out names that elements of this state have.
	Matched []string `json:"matched"`
	// unreachable says a click matched only inside a left-out element, so there
	// is no document.
	unreachable bool
}

// SaveRequest says what to save. List, Out and Shots are absolute paths.
type SaveRequest struct {
	List string
	Out  string
	// Shots is where the render check images go; empty means a new temp folder.
	Shots string
	// StartFixture starts the fixture of a project that has one; nil means the
	// real one.
	StartFixture FixtureStarter
	// LeaveOut names the parts to save a variant without.
	LeaveOut []string
	// Switcher keeps a switcher between the variants of the list in the mock.
	Switcher bool
	// replace, when set, writes Out itself once the render check passed, in place
	// of the stored page. Only Repair sets it.
	replace func() error
}

// Save captures every state of the list from the running app and writes them as
// one stored mock, screenshots it with Shoot as the render check, then writes its
// path to w. Out is untouched on any error.
//
// In a project with the gx fixture the list says how to open each state on a
// fresh fixture, and the mock stores that. Any other project's list names URLs
// of an app that is already running.
func Save(b Browser, req SaveRequest, w io.Writer) error {
	if err := checkLeftOut(req.LeaveOut); err != nil {
		return err
	}
	req.LeaveOut = leftOutSet(req.LeaveOut)
	if req.Switcher && len(req.LeaveOut) > 0 {
		return errors.New("--switcher does not go with --leave-out")
	}
	has, _, err := mockresults.TrunkHasFixture(b.Dir)
	if err != nil {
		return err
	}
	if has {
		if err := checkBehindTrunk(b.Dir); err != nil {
			return err
		}
		return saveFromFixture(b, req, w)
	}
	states, variants, err := readStateList(req.List, req.Switcher)
	if err != nil {
		return fmt.Errorf("%s: %w", req.List, err)
	}
	stamp, err := saveStamp(b.Dir, time.Now())
	if err != nil {
		return err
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
	var saved savedStates
	for _, s := range states {
		got, err := captureState(b, s, req.LeaveOut)
		if err != nil {
			return fmt.Errorf("state %q: %w", s.Name, err)
		}
		saved.add(s.Name, s.Width, s.Height, "", s.variantFields, req.LeaveOut, got)
	}
	return writeMock(b, req, stamp, saved, variants, w)
}

// section is the stored form of one state.
type section struct {
	name, text string
	variant    variantFields
}

// savedStates is what a run captured.
type savedStates struct {
	sections []section
	sample   bool
	// matched holds the left-out names that an element of some state has.
	matched map[string]bool
	// unreachable names the states saved as unreachable.
	unreachable []string
}

func (saved *savedStates) add(name string, width, height int, attrs string, variant variantFields, leftOut []string, got capturedState) {
	if len(leftOut) > 0 {
		attrs += fmt.Sprintf(" %s=\"%s\" hidden", leftOutAttr, html.EscapeString(strings.Join(leftOut, " ")))
	}
	var b strings.Builder
	if got.unreachable {
		saved.unreachable = append(saved.unreachable, name)
		fmt.Fprintf(&b, "<section data-mock-state=\"%s\" data-mock-width=\"%d\" data-mock-height=\"%d\"%s %s=\"true\"></section>\n",
			html.EscapeString(name), width, height, attrs, mockmisses.UnreachableAttr)
	} else {
		writeSection(&b, name, width, height, attrs, got.Doc)
	}
	saved.sections = append(saved.sections, section{name: name, text: b.String(), variant: variant})
	saved.sample = saved.sample || got.Sample
	saved.match(got.Matched)
}

func (saved *savedStates) match(parts []string) {
	for _, part := range parts {
		if saved.matched == nil {
			saved.matched = map[string]bool{}
		}
		saved.matched[part] = true
	}
}

// writeMock puts the sections into one mock file and prints its path. A
// --leave-out run adds them to the file that is there.
func writeMock(b Browser, req SaveRequest, stamp string, saved savedStates, variants []variantName, w io.Writer) error {
	// The render check opens page; stored is what goes to Out.
	var page, stored string
	if len(req.LeaveOut) > 0 {
		src, err := os.ReadFile(req.Out)
		if err != nil {
			return err
		}
		// An unreachable state never shows what its click would open, so its full
		// state says which parts it has.
		full, err := Parse(src)
		if err != nil {
			return fmt.Errorf("%s: %w", req.Out, err)
		}
		for _, s := range full {
			if slices.Contains(saved.unreachable, s.Name) {
				saved.match(s.Parts)
			}
		}
		if err := checkMatched(req.LeaveOut, saved.matched); err != nil {
			return err
		}
		if page, err = mergeVariants(src, saved.sections, req.LeaveOut); err != nil {
			return fmt.Errorf("%s: %w", req.Out, err)
		}
		stored = page
	} else {
		note := ""
		if saved.sample {
			note = "<p>Sample text, not final</p>\n"
		}
		var sections strings.Builder
		for _, s := range saved.sections {
			sections.WriteString(s.text)
		}
		document := func(head, body string) string {
			return "<!doctype html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n" + head +
				"<title>Mock</title>\n" + stamp + "</head>\n<body>\n" + note + body + "</body>\n</html>\n"
		}
		// Without the switcher, the checked page shows every variant.
		page = document("", sections.String())
		stored = page
		if req.Switcher {
			body, err := switcherPage(saved.sections, variants)
			if err != nil {
				return err
			}
			stored = document(switcherHead, body)
		}
	}
	shoot := ShootRequest{LeftOut: req.LeaveOut}
	if len(req.LeaveOut) > 0 {
		for _, s := range saved.sections {
			if !slices.Contains(saved.unreachable, s.name) {
				shoot.States = append(shoot.States, s.name)
			}
		}
		for _, name := range saved.unreachable {
			fmt.Fprintf(w, "state %q: unreachable without %s\n", name, strings.Join(req.LeaveOut, ", "))
		}
	}
	// With no state left to show there is no render check.
	if len(saved.unreachable) == len(saved.sections) {
		shoot.States = nil
	}
	if err := writeChecked(b, req, page, stored, shoot, w); err != nil {
		return err
	}
	fmt.Fprintln(w, req.Out)
	return nil
}

// writeChecked puts stored at Out only once the render check of page passed.
func writeChecked(b Browser, req SaveRequest, page, stored string, shoot ShootRequest, w io.Writer) error {
	if err := os.MkdirAll(filepath.Dir(req.Out), 0o755); err != nil {
		return err
	}
	// Next to Out, so that the rename stays on one file system.
	draft, err := os.CreateTemp(filepath.Dir(req.Out), ".gx-mock-*.html")
	if err != nil {
		return err
	}
	defer os.Remove(draft.Name()) // nothing is left to remove after the rename
	_, err = draft.WriteString(page)
	if err = errors.Join(err, draft.Chmod(0o644), draft.Close()); err != nil {
		return err
	}
	shots := req.Shots
	if shots == "" {
		if shots, err = os.MkdirTemp("", "gx-mock-shots-*"); err != nil {
			return err
		}
	}
	shoot.File, shoot.Out = draft.Name(), shots
	// A leave-out run with no state named has only unreachable ones.
	if len(shoot.LeftOut) == 0 || len(shoot.States) > 0 {
		if err := Shoot(b, shoot, w); err != nil {
			return err
		}
	}
	if req.replace != nil {
		return req.replace()
	}
	if stored != page {
		return fsutil.WriteFileAtomic(req.Out, []byte(stored))
	}
	return os.Rename(draft.Name(), req.Out)
}

// decodeList reads a state list file. fields names what a state takes.
func decodeList[S any](file, fields string) ([]S, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var states []S
	if err := decodeStrict(f, &states); errors.Is(err, errTextAfterList) {
		return nil, err
	} else if err != nil {
		return nil, fmt.Errorf("%w (a state takes %s)", err, fields)
	}
	if len(states) == 0 {
		return nil, errors.New("no states")
	}
	return states, nil
}

var errTextAfterList = errors.New("text after the list")

// decodeStrict reads one JSON list into into, refusing what a state list refuses.
func decodeStrict(r io.Reader, into any) error {
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errTextAfterList
	}
	return nil
}

// checkState checks what both list forms share, and fills in the height. seen
// holds the names of the states before this one.
func checkState(i int, name string, width int, height *int, seen map[string]bool) error {
	switch {
	case name == "":
		return fmt.Errorf("state %d: no name", i+1)
	case !safeName(name):
		return fmt.Errorf("bad state name %q", name)
	case seen[name]:
		return fmt.Errorf("two states are named %q", name)
	case width <= 0:
		return fmt.Errorf("state %q: no width", name)
	case *height < 0:
		return fmt.Errorf("state %q: height is not a pixel count: %d", name, *height)
	}
	seen[name] = true
	if *height == 0 {
		*height = defaultHeight
	}
	return nil
}

func readStateList(file string, switcher bool) ([]saveState, []variantName, error) {
	states, err := decodeList[saveState](file, "name, width, height, url, clicks, variant and variant_label")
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
		if s.URL == "" {
			return nil, nil, fmt.Errorf("state %q: no url", s.Name)
		}
	}
	names, err := variants.done()
	return states, names, err
}

// captureState brings the page to the state and returns its document.
func captureState(b Browser, s saveState, leftOut []string) (capturedState, error) {
	var got capturedState
	step := func(script string, job any) error {
		data, err := json.Marshal(job)
		if err != nil {
			return err
		}
		var done bool
		return b.RunCode(strings.Replace(script, "__JOB__", string(data), 1), &done)
	}
	if err := step(openScript, s); err != nil {
		return got, err
	}
	if err := step(settleScript, nil); err != nil {
		return got, err
	}
	// Again before each click and the capture: a click may load a new document,
	// which drops the rule.
	hide := func() error {
		if len(leftOut) == 0 {
			return nil
		}
		return step("async page => { await page.evaluate("+hideFunction(leftOut)+"); return true; }", nil)
	}
	for _, selector := range s.Clicks {
		if err := hide(); err != nil {
			return got, err
		}
		if err := step(clickScript, selector); err != nil {
			if len(leftOut) > 0 {
				job, jsonErr := json.Marshal([]any{selector, leftOut})
				if jsonErr != nil {
					return got, jsonErr
				}
				var only bool
				if b.RunCode("async page => ("+reachScript+")(page, ..."+string(job)+")", &only) == nil && only {
					return capturedState{unreachable: true}, nil
				}
			}
			return got, withLeftOut(fmt.Errorf("click %q: %w", selector, err), leftOut)
		}
	}
	if len(s.Clicks) > 0 {
		if err := step(settleScript, nil); err != nil {
			return got, err
		}
	}
	if err := hide(); err != nil {
		return got, err
	}
	capture, err := captureStep(false, leftOut...)
	if err != nil {
		return got, err
	}
	if err := b.RunCodeFile(capture, &got); err != nil {
		return got, err
	}
	return got, got.check()
}

// captureStep is a function of the page that returns its capturedState.
// settleMedia writes the browser's answers in place of the hover and pointer
// media features.
func captureStep(settleMedia bool, leftOut ...string) (string, error) {
	args := fmt.Sprint(settleMedia)
	if len(leftOut) > 0 {
		names, err := json.Marshal(leftOut)
		if err != nil {
			return "", err
		}
		args += ", " + string(names)
	}
	// The script is one function expression, called here inside the page.
	call, err := json.Marshal(fmt.Sprintf("(%s\n)(%s)", captureScript, args))
	if err != nil {
		return "", err
	}
	return "async page => page.evaluate(" + string(call) + ")", nil
}

func (c capturedState) check() error {
	if c.Doc == "" {
		return errors.New("the capture returned no document")
	}
	return nil
}

// writeSection writes the stored form that Parse reads. attrs is more attributes
// of the section, already escaped. The srcdoc escapes only & and ', so part
// names, styles and scripts stay readable in the file's text.
func writeSection(w *strings.Builder, state string, width, height int, attrs, doc string) {
	name := html.EscapeString(state)
	fmt.Fprintf(w, "<section data-mock-state=\"%s\" data-mock-width=\"%d\" data-mock-height=\"%d\"%s>\n", name, width, height, attrs)
	// No border, or the state shows wider than its stated width.
	fmt.Fprintf(w, "  <iframe title=\"%s\" width=\"%d\" height=\"%d\" style=\"border:0\" srcdoc='%s'></iframe>\n</section>\n",
		name, width, height, strings.NewReplacer("&", "&amp;", "'", "&#39;").Replace(doc))
}
