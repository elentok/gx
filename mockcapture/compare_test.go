package mockcapture

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/tickets/mockreview"
)

func compareRequest(t *testing.T, body string, parts ...string) CompareRequest {
	t.Helper()
	file := filepath.Join(t.TempDir(), "mock.html")
	src := `<section data-mock-state="a" data-mock-width="400" data-mock-height="300" data-mock-clicks='["#mock"]' data-mock-build-clicks='["#built"]'>` + body + `</section>`
	if err := os.WriteFile(file, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	states, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return CompareRequest{File: file, State: states[0], Parts: parts, URL: "http://app.invalid/"}
}

// savedCompareRequest stores the mock in the iframe form that gx mock save writes.
func savedCompareRequest(t *testing.T, document string, parts ...string) CompareRequest {
	t.Helper()
	req := compareRequest(t, fmt.Sprintf(`<iframe srcdoc="%s"></iframe>`, html.EscapeString(document)), parts...)
	if !req.State.Saved {
		t.Fatal("the mock did not parse as a saved state")
	}
	return req
}

func pngBase64(t *testing.T, width, height int) string {
	t.Helper()
	var out bytes.Buffer
	if err := png.Encode(&out, image.NewRGBA(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(out.Bytes())
}

// presentReading is a part as the script reports it.
func presentReading(color string, x int) string {
	return fmt.Sprintf(`{"status":"present","values":{"opacity":"1","box":"10px 20px","box-x":"0px","box-y":"0px","color":%q},"rect":{"x":%d,"y":2,"width":10,"height":20}}`, color, x)
}

func TestCompareState_DifferencesBoxesAndPictures(t *testing.T) {
	req := compareRequest(t, `<div data-mock-part="card">A</div><div data-mock-part="gone">B</div>`, "card", "gone", "absent")
	f := newFakeCLI()
	f.reply = fmt.Sprintf(`{"value":{"parts":{"card":{"mock":%s,"built":%s},"gone":{"mock":%s,"built":{"status":"missing"}}},"mock_png":%q,"built_png":%q}}`,
		presentReading("red", 1), presentReading("blue", 3), presentReading("red", 5), pngBase64(t, 4, 5), pngBase64(t, 6, 7))

	got, err := CompareState(context.Background(), Browser{Run: f.run}, req)
	if err != nil {
		t.Fatal(err)
	}
	box := func(x float64) mockreview.Box { return mockreview.Box{X: x, Y: 2, Width: 10, Height: 20} }
	want := []ComparedPart{
		{Name: "card", Differences: []mockreview.Difference{{Part: "card", Property: "color", MockValue: "red", BuiltValue: "blue", MockBox: box(1), BuiltBox: box(3)}}},
		{Name: "gone", Differences: []mockreview.Difference{{Part: "gone", Property: "part", MockValue: "present", BuiltValue: "absent", MockBox: box(5)}}},
		{Name: "absent", InvalidMock: "missing"},
	}
	if !reflect.DeepEqual(got.Parts, want) {
		t.Errorf("parts = %+v, want %+v", got.Parts, want)
	}
	sizes := []mockreview.Size{got.Mock.Size, got.Build.Size}
	if wantSizes := []mockreview.Size{{Width: 4, Height: 5}, {Width: 6, Height: 7}}; !reflect.DeepEqual(sizes, wantSizes) {
		t.Errorf("sizes = %v, want %v", sizes, wantSizes)
	}
	if len(got.Mock.PNG) == 0 || len(got.Build.PNG) == 0 {
		t.Error("a picture is empty")
	}
	if !strings.Contains(f.script, `"clicks":["#built"]`) || !strings.Contains(f.script, `"measure":true`) {
		t.Errorf("script lacks the build clicks or the measure flag")
	}
}

func TestCompareState_UnlistedPartsAreJudgedByPresenceOnly(t *testing.T) {
	// "twice" and "veiled" are marks the mock cannot compare.
	req := compareRequest(t, `<div data-mock-part="card">A</div><div data-mock-part="gone">B</div><div data-mock-part="here">C</div>`+
		`<div data-mock-part="twice">D</div><div data-mock-part="twice">E</div><div data-mock-part="veiled" hidden>F</div>`, "card")
	req.Unlisted = true
	f := newFakeCLI()
	f.reply = fmt.Sprintf(`{"value":{"parts":{"card":{"mock":%s,"built":%s}},"absent":["gone"],"mock_png":%q,"built_png":%q}}`,
		presentReading("red", 1), presentReading("red", 1), pngBase64(t, 4, 5), pngBase64(t, 6, 7))

	got, err := CompareState(context.Background(), Browser{Run: f.run}, req)
	if err != nil {
		t.Fatal(err)
	}
	want := []ComparedPart{
		{Name: "card"},
		{Name: "gone", Unlisted: true, Differences: []mockreview.Difference{{Part: "gone", Property: "part", MockValue: "present", BuiltValue: "absent"}}},
	}
	if !reflect.DeepEqual(got.Parts, want) {
		t.Errorf("parts = %+v, want %+v", got.Parts, want)
	}
	if asked := `"presence":["gone","here","twice","veiled"]`; !strings.Contains(f.script, asked) {
		t.Errorf("script lacks %s", asked)
	}
}

func TestCompareState_UnlistedPartsLeaveTheWrongPageVerdict(t *testing.T) {
	req := compareRequest(t, `<div data-mock-part="card">A</div><div data-mock-part="other">B</div>`, "card")
	req.Unlisted = true
	first, second := newFakeCLI(), newFakeCLI()
	first.reply = fmt.Sprintf(`{"value":{"parts":{"card":{"mock":%s,"built":{"status":"missing"}}},"mock_png":%q,"built_png":%q}}`,
		presentReading("red", 1), pngBase64(t, 1, 1), pngBase64(t, 1, 1))
	second.reply = fmt.Sprintf(`{"value":{"mock_png":%q}}`, pngBase64(t, 4, 5))
	current := first
	run := func(dir string, args ...string) ([]byte, []byte, error) {
		f := current
		if slices.Contains(args, "close") {
			current = second
		}
		return f.run(dir, args...)
	}
	_, err := CompareState(context.Background(), Browser{Run: run}, req)
	var failure *StateFailure
	if want := `state "a": wrong page: none of the listed parts is on the built page: card`; !errors.As(err, &failure) || failure.Message != want {
		t.Fatalf("err = %v, want %q", err, want)
	}
}

func TestCompareState_Failures(t *testing.T) {
	const closed = `{"failure":{"kind":"click","click":"#built","message":"gone"}}`
	for _, tc := range []struct{ name, part, reply, kind, message string }{
		{"state did not open", "card", closed, "click", "gone"},
		{"state with no part in the mock did not open", "absent", closed, "click", "gone"},
		{"wrong page", "card", fmt.Sprintf(`{"value":{"parts":{"card":{"mock":%s,"built":{"status":"missing"}}},"mock_png":%q,"built_png":%q}}`,
			presentReading("red", 1), pngBase64(t, 1, 1), pngBase64(t, 1, 1)),
			"open", `state "a": wrong page: none of the listed parts is on the built page: card`},
		{"repeated built names", "card", fmt.Sprintf(`{"value":{"parts":{"card":{"mock":%s,"built":%s}},"repeated":["row","tab"],"mock_png":%q,"built_png":%q}}`,
			presentReading("red", 1), presentReading("red", 1), pngBase64(t, 4, 5), pngBase64(t, 1, 1)),
			"names", `two rendered parts are named "row"; two rendered parts are named "tab"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := compareRequest(t, `<div data-mock-part="card">A</div>`, tc.part)
			// A state that does not open is followed by a run that pictures the mock.
			first, second := newFakeCLI(), newFakeCLI()
			first.reply = tc.reply
			second.reply = fmt.Sprintf(`{"value":{"mock_png":%q}}`, pngBase64(t, 4, 5))
			current := first
			run := func(dir string, args ...string) ([]byte, []byte, error) {
				f := current
				if slices.Contains(args, "close") {
					current = second
				}
				return f.run(dir, args...)
			}
			got, err := CompareState(context.Background(), Browser{Run: run}, req)
			var failure *StateFailure
			if !errors.As(err, &failure) || failure.Kind != tc.kind || failure.Message != tc.message {
				t.Fatalf("err = %v, want a %q failure %q", err, tc.kind, tc.message)
			}
			if got.Mock.Size.Width == 0 || len(got.Mock.PNG) == 0 || got.Build.PNG != nil || got.Parts != nil {
				t.Errorf("got = %+v, want only the mock picture", got)
			}
		})
	}
}

func TestCompareState_NoValidPartStillOpensTheState(t *testing.T) {
	req := compareRequest(t, `<p>x</p>`, "card")
	f := newFakeCLI()
	f.reply = fmt.Sprintf(`{"value":{"mock_png":%q,"built_png":%q}}`, pngBase64(t, 4, 5), pngBase64(t, 6, 7))
	got, err := CompareState(context.Background(), Browser{Run: f.run}, req)
	if err != nil {
		t.Fatal(err)
	}
	if want := []ComparedPart{{Name: "card", InvalidMock: "missing"}}; !reflect.DeepEqual(got.Parts, want) {
		t.Errorf("parts = %+v, want %+v", got.Parts, want)
	}
	if got.Mock.Size != (mockreview.Size{Width: 4, Height: 5}) || got.Build.Size != (mockreview.Size{Width: 6, Height: 7}) {
		t.Errorf("sizes = %v and %v, want both pictures", got.Mock.Size, got.Build.Size)
	}
	if !strings.Contains(f.script, `"clicks":["#built"]`) {
		t.Errorf("the built state was not opened")
	}
}
