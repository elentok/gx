package mockcapture

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/png"
	"slices"
	"strings"

	"github.com/elentok/gx/tickets/mockreview"
)

// CompareRequest is one stored state to compare with a running page.
type CompareRequest struct {
	// File is the mock file that State was parsed from.
	File  string
	State State
	Parts []string
	// Unlisted also looks for the parts that State marks and Parts lacks. Only
	// their presence is judged, and only an absent one is reported.
	Unlisted bool
	// URL is the running page. SignIn is as in StateOpen.
	URL, SignIn string
}

// ComparedPart is one listed part, or an absent unlisted one.
type ComparedPart struct {
	Name     string
	Unlisted bool
	// InvalidMock is "missing", "hidden" or "duplicated" when the mock cannot
	// be compared, else empty.
	InvalidMock string
	// Differences leave the picture names empty.
	Differences []mockreview.Difference
}

// Picture is a PNG and its pixel size.
type Picture struct {
	PNG  []byte
	Size mockreview.Size
}

// Compared is the result of CompareState. Beside a *StateFailure only Mock is
// set.
type Compared struct {
	Parts       []ComparedPart
	Mock, Build Picture
}

// CompareState opens the built page at the state and compares it with the mock.
// A state that did not open, a page with none of the parts, or a page with two
// shown parts of one name is a *StateFailure.
func CompareState(ctx context.Context, b Browser, req CompareRequest) (Compared, error) {
	var out Compared
	wanted := unique(req.Parts)
	var unlisted, absent, repeated []string
	if req.Unlisted {
		unlisted = slices.DeleteFunc(unique(req.State.Parts), func(name string) bool { return slices.Contains(wanted, name) })
	}
	report := lookReport{counts: make(map[string]int)}
	read := func(parts []lookPart) (lookResult, error) {
		result, err := openAndRead(ctx, b, req, parts, unlisted)
		if err != nil {
			return result, err
		}
		absent, repeated = result.Absent, result.Repeated
		if out.Mock, err = picture(result.MockPNG); err != nil {
			return result, fmt.Errorf("mock picture: %w", err)
		}
		if out.Build, err = picture(result.BuiltPNG); err != nil {
			return result, fmt.Errorf("build picture: %w", err)
		}
		return result, nil
	}
	opened := false
	problems, err := lookState(LookRequest{ShootRequest: ShootRequest{Parts: wanted}}, req.State, wanted, &report,
		func(parts []lookPart) (lookResult, error) {
			opened = true
			return read(parts)
		})
	// A state that does not open must fail even when the mock has no part to
	// read. Its pictures show the Person what the mock cannot.
	if err == nil && !opened {
		_, err = read(namedParts(wanted))
	}
	if err != nil {
		var failure *StateFailure
		if !errors.As(err, &failure) {
			return Compared{}, err
		}
		mock, shotErr := mockPicture(ctx, b, req, wanted)
		if shotErr != nil {
			err = errors.Join(err, fmt.Errorf("mock picture: %w", shotErr))
		}
		return Compared{Mock: mock}, err
	}
	// The other problems are invalid mock parts, which each part reports.
	var wrong *wrongPageError
	if errors.As(errors.Join(problems...), &wrong) {
		return Compared{Mock: out.Mock}, &StateFailure{Kind: "open", Message: wrong.Error()}
	}
	if len(repeated) > 0 {
		messages := make([]string, len(repeated))
		for i, name := range repeated {
			messages[i] = fmt.Sprintf("two rendered parts are named %q", name)
		}
		return Compared{Mock: out.Mock}, &StateFailure{Kind: "names", Message: strings.Join(messages, "; ")}
	}
	for _, name := range wanted {
		part := ComparedPart{Name: name}
		for _, row := range report.differences {
			switch {
			case row.part != name:
			case row.verdict == "invalid-mock":
				part.InvalidMock = row.actual
			default:
				part.Differences = append(part.Differences, mockreview.Difference{
					Part: name, Property: row.property,
					MockValue: row.expected, BuiltValue: row.actual,
					MockBox: row.at.mock, BuiltBox: row.at.built,
				})
			}
		}
		out.Parts = append(out.Parts, part)
	}
	for _, name := range absent {
		out.Parts = append(out.Parts, ComparedPart{
			Name: name, Unlisted: true,
			Differences: []mockreview.Difference{{Part: name, Property: "part", MockValue: "present", BuiltValue: "absent"}},
		})
	}
	return out, nil
}

// openAndRead runs the compare script as the step of the opened state.
func openAndRead(ctx context.Context, b Browser, req CompareRequest, parts []lookPart, presence []string) (lookResult, error) {
	var result lookResult
	job, cleanup, err := newLookJob(req.File, req.State, parts)
	if err != nil {
		return result, err
	}
	defer cleanup()
	job.Measure = true
	job.Presence = presence
	step, err := job.script()
	if err != nil {
		return result, err
	}
	clicks := req.State.BuildClicks
	if clicks == nil {
		clicks = req.State.Clicks
	}
	err = OpenState(ctx, b, StateOpen{
		URL: req.URL, Width: req.State.Width, Height: req.State.Height,
		Clicks: clicks, SignIn: req.SignIn, Step: step,
	}, &result)
	return result, err
}

// mockPicture takes the mock's shot for a state the build did not open: the
// compare script needs a page to run on, so it gets a blank one.
func mockPicture(ctx context.Context, b Browser, req CompareRequest, wanted []string) (Picture, error) {
	req.URL, req.SignIn = "about:blank", ""
	req.State.Clicks, req.State.BuildClicks = nil, nil
	result, err := openAndRead(ctx, b, req, namedParts(wanted), nil)
	if err != nil {
		return Picture{}, err
	}
	return picture(result.MockPNG)
}

func namedParts(names []string) []lookPart {
	parts := make([]lookPart, len(names))
	for i, name := range names {
		parts[i] = lookPart{Name: name}
	}
	return parts
}

func picture(data []byte) (Picture, error) {
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return Picture{}, err
	}
	return Picture{PNG: data, Size: mockreview.Size{Width: config.Width, Height: config.Height}}, nil
}
