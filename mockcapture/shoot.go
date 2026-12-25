package mockcapture

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/server/web"
	"github.com/elentok/gx/tickets/mockreview"
)

// pageHost is made up: the browser's requests to it are answered by a route, so
// no server is needed.
const pageHost = "sandbox.invalid"

//go:embed shoot.js
var shootScript string

// ShootRequest says what to screenshot. File and Out are absolute paths.
type ShootRequest struct {
	File string
	Out  string
	// States and Parts narrow the shots; empty means all.
	States []string
	Parts  []string
	// LeftOut shoots the variants for these parts in place of the full states.
	LeftOut []string
	// Boxes, when set, gets where each part of a state sits on the state's image.
	Boxes func(state string, parts map[string]mockreview.Box)
}

type shootJob struct {
	URL     string            `json:"url"`
	File    string            `json:"file"`
	Headers map[string]string `json:"headers"`
	Width   int               `json:"width"`
	Height  int               `json:"height"`
	// Section is null for a saved state, whose image is the viewport.
	Section *int       `json:"section"`
	Image   string     `json:"image"`
	Parts   []partShot `json:"parts"`
}

type partShot struct {
	Name  string `json:"name"`
	Image string `json:"image"`
}

// Shoot writes the screenshots of a stored mock and one line per image to w. A
// missing, hidden or duplicated part is an error that lists them all, returned
// after every other image was written.
func Shoot(b Browser, req ShootRequest, w io.Writer) error {
	src, err := os.ReadFile(req.File)
	if err != nil {
		return err
	}
	// Not ParseVariant: a run may have saved variants of only some states.
	states, err := parseAll(src)
	if err != nil {
		return fmt.Errorf("%s: %w", req.File, err)
	}
	if len(req.LeftOut) > 0 {
		states = slices.DeleteFunc(withSet(states, req.LeftOut), func(s State) bool { return s.Unreachable })
	} else if states, err = Parse(src); err != nil {
		return fmt.Errorf("%s: %w", req.File, err)
	}
	if states, err = choose(states, req.States, req.Parts); err != nil {
		return err
	}
	if err := checkImageClashes(req, states); err != nil {
		return err
	}
	if err := os.MkdirAll(req.Out, 0o755); err != nil {
		return err
	}
	var bad []string
	for _, s := range states {
		stateBad, err := shootState(b, req, s, wantedParts(s, req, states), w)
		if err != nil {
			return fmt.Errorf("state %q: %w", s.Name, err)
		}
		bad = append(bad, stateBad...)
	}
	if len(bad) > 0 {
		return errors.New(strings.Join(bad, "\n"))
	}
	return nil
}

func stateImage(out, state string) string {
	return filepath.Join(out, state+"-mock.png")
}

func partImage(out, state, part string) string {
	return stateImage(out, state+"-"+part)
}

// checkImageClashes refuses a run in which one image would overwrite another:
// the dash in a file name also occurs in state and part names.
func checkImageClashes(req ShootRequest, states []State) error {
	sources := map[string]string{}
	var clashes []string
	add := func(image, source string) {
		if first, ok := sources[image]; ok {
			clashes = append(clashes, fmt.Sprintf("%s and %s would both write %s", first, source, filepath.Base(image)))
			return
		}
		sources[image] = source
	}
	for _, s := range states {
		source := fmt.Sprintf("state %q", s.Name)
		add(stateImage(req.Out, s.Name), source)
		for _, part := range wantedParts(s, req, states) {
			if count(s.Parts, part) == 1 {
				add(partImage(req.Out, s.Name, part), fmt.Sprintf("%s part %q", source, part))
			}
		}
	}
	if len(clashes) > 0 {
		return errors.New(strings.Join(clashes, "\n"))
	}
	return nil
}

// shootState screenshots one state and returns a message per bad part.
func shootState(b Browser, req ShootRequest, s State, parts []string, w io.Writer) ([]string, error) {
	job := shootJob{
		URL:     "https://" + pageHost + "/",
		File:    req.File,
		Headers: map[string]string{"content-security-policy": web.FileCSP(pageHost, nil)},
		Width:   s.Width,
		Height:  s.Height,
		Image:   stateImage(req.Out, s.Name),
		Parts:   []partShot{},
	}
	if s.Saved {
		// The document is the page itself: a shot through the frame would cut
		// tall parts.
		file, err := tempFile("gx-mock-*.html", s.Document)
		if err != nil {
			return nil, err
		}
		defer os.Remove(file)
		job.File = file
	} else {
		job.Section = &s.Index
	}

	problems := map[string]string{}
	for _, part := range parts {
		switch count(s.Parts, part) {
		case 0:
			problems[part] = "missing"
		case 1:
			job.Parts = append(job.Parts, partShot{Name: part, Image: partImage(req.Out, s.Name, part)})
		default:
			problems[part] = "duplicated"
		}
	}

	data, err := json.Marshal(job)
	if err != nil {
		return nil, err
	}
	var result struct {
		Hidden []string                  `json:"hidden"`
		Boxes  map[string]mockreview.Box `json:"boxes"`
	}
	if err := b.RunCode(strings.Replace(shootScript, "__JOB__", string(data), 1), &result); err != nil {
		return nil, err
	}
	if req.Boxes != nil {
		req.Boxes(s.Name, result.Boxes)
	}

	fmt.Fprintln(w, job.Image)
	for _, p := range job.Parts {
		if slices.Contains(result.Hidden, p.Name) {
			problems[p.Name] = "hidden"
			continue
		}
		fmt.Fprintln(w, p.Image)
	}
	var bad []string
	for _, part := range parts {
		if problem := problems[part]; problem != "" {
			bad = append(bad, fmt.Sprintf("state %q: part %q is %s", s.Name, part, problem))
		}
	}
	return bad, nil
}

func tempFile(pattern, content string) (string, error) {
	f, err := os.CreateTemp("", pattern)
	if err != nil {
		return "", err
	}
	_, err = f.WriteString(content)
	if err = errors.Join(err, f.Close()); err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

func count(names []string, name string) int {
	n := 0
	for _, other := range names {
		if other == name {
			n++
		}
	}
	return n
}

// choose picks the states to shoot. A part that no state holds keeps every
// state, so that each one reports it as missing.
func choose(states []State, names, parts []string) ([]State, error) {
	for _, name := range names {
		if !slices.ContainsFunc(states, func(s State) bool { return s.Name == name }) {
			return nil, fmt.Errorf("no state %q", name)
		}
	}
	if len(names) > 0 {
		return slices.DeleteFunc(states, func(s State) bool { return !slices.Contains(names, s.Name) }), nil
	}
	if len(parts) == 0 {
		return states, nil
	}
	held := func(part string) bool {
		return slices.ContainsFunc(states, func(s State) bool { return slices.Contains(s.Parts, part) })
	}
	nowhere := slices.ContainsFunc(parts, func(p string) bool { return !held(p) })
	var chosen []State
	for _, s := range states {
		if nowhere || slices.ContainsFunc(parts, func(p string) bool { return slices.Contains(s.Parts, p) }) {
			chosen = append(chosen, s)
		}
	}
	return chosen, nil
}

// wantedParts lists the parts of one state to report on. Without --state, a
// part that another state holds is not missing here.
func wantedParts(s State, req ShootRequest, shot []State) []string {
	if len(req.Parts) == 0 {
		return unique(s.Parts)
	}
	return slices.DeleteFunc(unique(req.Parts), func(p string) bool {
		holds := func(s State) bool { return slices.Contains(s.Parts, p) }
		return len(req.States) == 0 && !holds(s) && slices.ContainsFunc(shot, holds)
	})
}

func unique(names []string) []string {
	var out []string
	for _, name := range names {
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}
