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
	"strings"
	"time"
)

//go:embed capture.js
var captureScript string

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
}

type capturedState struct {
	Doc    string `json:"doc"`
	Sample bool   `json:"sample"`
}

// SaveRequest says what to save. List, Out and Shots are absolute paths.
type SaveRequest struct {
	List string
	Out  string
	// Shots is where the render check images go; empty means a new temp folder.
	Shots string
}

// Save captures every state of the list from the running app and writes them as
// one stored mock, screenshots it with Shoot as the render check, then writes its
// path to w. Out is untouched on any error.
func Save(b Browser, req SaveRequest, w io.Writer) error {
	states, err := readStateList(req.List)
	if err != nil {
		return fmt.Errorf("%s: %w", req.List, err)
	}
	stamp, err := saveStamp(b.Dir, time.Now())
	if err != nil {
		return err
	}
	var sections strings.Builder
	sample := false
	for _, s := range states {
		got, err := captureState(b, s)
		if err != nil {
			return fmt.Errorf("state %q: %w", s.Name, err)
		}
		sample = sample || got.Sample
		writeSection(&sections, s, got.Doc)
	}
	note := ""
	if sample {
		note = "<p>Sample text, not final</p>\n"
	}
	page := "<!doctype html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n<title>Mock</title>\n" + stamp + "</head>\n<body>\n" +
		note + sections.String() + "</body>\n</html>\n"
	if err := writeChecked(b, req, page, w); err != nil {
		return err
	}
	fmt.Fprintln(w, req.Out)
	return nil
}

// writeChecked puts page at Out only once its render check passed.
func writeChecked(b Browser, req SaveRequest, page string, w io.Writer) error {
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
	if err := Shoot(b, ShootRequest{File: draft.Name(), Out: shots}, w); err != nil {
		return err
	}
	return os.Rename(draft.Name(), req.Out)
}

func readStateList(file string) ([]saveState, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	var states []saveState
	if err := dec.Decode(&states); err != nil {
		return nil, fmt.Errorf("%w (a state takes name, width, height, url and clicks)", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("text after the list")
	}
	if len(states) == 0 {
		return nil, errors.New("no states")
	}
	seen := map[string]bool{}
	for i := range states {
		s := &states[i]
		switch {
		case s.Name == "":
			return nil, fmt.Errorf("state %d: no name", i+1)
		case !safeName(s.Name):
			return nil, fmt.Errorf("bad state name %q", s.Name)
		case seen[s.Name]:
			return nil, fmt.Errorf("two states are named %q", s.Name)
		case s.Width <= 0:
			return nil, fmt.Errorf("state %q: no width", s.Name)
		case s.Height < 0:
			return nil, fmt.Errorf("state %q: height is not a pixel count: %d", s.Name, s.Height)
		case s.URL == "":
			return nil, fmt.Errorf("state %q: no url", s.Name)
		}
		seen[s.Name] = true
		if s.Height == 0 {
			s.Height = defaultHeight
		}
	}
	return states, nil
}

// captureState brings the page to the state and returns its document.
func captureState(b Browser, s saveState) (capturedState, error) {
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
	for _, selector := range s.Clicks {
		if err := step(clickScript, selector); err != nil {
			return got, fmt.Errorf("click %q: %w", selector, err)
		}
	}
	if len(s.Clicks) > 0 {
		if err := step(settleScript, nil); err != nil {
			return got, err
		}
	}
	// The script is one function expression, called here inside the page.
	call, err := json.Marshal("(" + captureScript + "\n)()")
	if err != nil {
		return got, err
	}
	err = b.RunCodeFile("async page => page.evaluate("+string(call)+")", &got)
	if err == nil && got.Doc == "" {
		err = errors.New("the capture returned no document")
	}
	return got, err
}

// writeSection writes the stored form that Parse reads. The srcdoc escapes only
// & and ', so part names, styles and scripts stay readable in the file's text.
func writeSection(w *strings.Builder, s saveState, doc string) {
	name := html.EscapeString(s.Name)
	fmt.Fprintf(w, "<section data-mock-state=\"%s\" data-mock-width=\"%d\" data-mock-height=\"%d\">\n", name, s.Width, s.Height)
	fmt.Fprintf(w, "  <iframe title=\"%s\" width=\"%d\" height=\"%d\" srcdoc='%s'></iframe>\n</section>\n",
		name, s.Width, s.Height, strings.NewReplacer("&", "&amp;", "'", "&#39;").Replace(doc))
}
