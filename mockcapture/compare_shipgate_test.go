package mockcapture

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/elentok/gx/tickets/mockreview"
)

const compareShipGateStyle = `<style>
	body { margin: 0; height: 1200px; font: 14px/20px monospace; }
	[data-mock-part] { width: 100px; height: 40px; position: absolute; left: 20px; }
</style>`

// compareShipGatePage has a part below the fold and two fixed parts. The page is
// scrolled, so that viewport and document coordinates differ.
func compareShipGatePage(low, top, bottom, extra string) string {
	return compareShipGateStyle + fmt.Sprintf(`
		<div data-mock-part="low" style="top:900px;background:%s">%s</div>
		<div data-mock-part="top" style="position:fixed;top:10px;background:%s"></div>
		<div data-mock-part="bottom" style="position:fixed;bottom:10px;background:%s"></div>
		<script>window.scrollTo(0, 200)</script>`, low, extra, top, bottom)
}

func TestShipGate_CompareStateBoxesAndPictures(t *testing.T) {
	b := openShipGateBrowser(t)
	// The mock's colours and the built ones: each box must hold its own part.
	mockColors := []color.RGBA{{R: 255, A: 255}, {G: 255, A: 255}, {B: 255, A: 255}}
	builtColors := []color.RGBA{{R: 255, G: 255, A: 255}, {G: 255, B: 255, A: 255}, {R: 255, B: 255, A: 255}}
	built := compareShipGatePage("#ff0", "#0ff", "#f0f", "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, built)
	}))
	t.Cleanup(server.Close)

	for _, saved := range []bool{false, true} {
		t.Run(fmt.Sprintf("saved=%t", saved), func(t *testing.T) {
			mock := compareShipGatePage("#f00", "#0f0", "#00f", `<p style="margin:0;height:20px">extra</p>`)
			parts := []string{"low", "top", "bottom"}
			req := compareRequest(t, mock, parts...)
			if saved {
				req = savedCompareRequest(t, mock, parts...)
			} else {
				// A section mock holds its parts inside the state element.
				req = compareRequest(t, `<div style="position:relative;height:1200px">`+
					`<div data-mock-part="low" style="position:absolute;left:20px;top:900px;width:100px;height:40px;background:#f00"><p style="margin:0;height:20px">extra</p></div>`+
					`<div data-mock-part="top" style="position:absolute;left:20px;top:10px;width:100px;height:40px;background:#0f0"></div>`+
					`<div data-mock-part="bottom" style="position:absolute;left:20px;top:250px;width:100px;height:40px;background:#00f"></div></div>`, parts...)
			}
			req.State.Clicks, req.State.BuildClicks = nil, nil
			req.URL = server.URL
			got, err := CompareState(context.Background(), b, req)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Parts) != len(parts) {
				t.Fatalf("parts = %+v, want %q", got.Parts, parts)
			}
			for i, part := range got.Parts {
				var background, extra *mockreview.Difference
				for _, d := range part.Differences {
					switch d.Property {
					case "background":
						background = &d
					case "p[1] element":
						extra = &d
					}
				}
				if background == nil {
					t.Fatalf("%s: no background difference in %+v", part.Name, part.Differences)
				}
				requirePixel(t, part.Name+" mock", got.Mock, background.MockBox, mockColors[i])
				requirePixel(t, part.Name+" build", got.Build, background.BuiltBox, builtColors[i])
				// A scrolled page draws a fixed part at its place in the viewport,
				// that far down the full-page picture.
				if part.Name == "top" && background.BuiltBox.Y != 210 {
					t.Errorf("fixed part box = %+v, want y 210 on the scrolled page", background.BuiltBox)
				}
				if part.Name == "low" && (extra == nil || extra.MockBox.Height != 20 || extra.BuiltBox != (mockreview.Box{})) {
					t.Errorf("missing element = %+v, want a box on the mock side only", extra)
				}
			}
		})
	}
}

// Only the built page marks the part, as beside a mock stored before the mark.
func TestShipGate_CompareStateLivePart(t *testing.T) {
	b := openShipGateBrowser(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<body style="margin:0"><div data-mock-part="card" data-mock-live style="width:100px;height:80px">now<p>12</p><hr></div>`)
	}))
	t.Cleanup(server.Close)
	req := compareRequest(t, `<div data-mock-part="card" style="width:100px;height:80px">then<p>7</p></div>`, "card")
	req.State.Clicks, req.State.BuildClicks = nil, nil
	req.URL = server.URL

	got, err := CompareState(context.Background(), b, req)
	if err != nil {
		t.Fatal(err)
	}
	if differences := got.Parts[0].Differences; len(differences) != 0 {
		t.Errorf("differences = %+v, want none", differences)
	}
}

func TestShipGate_CompareStateFindsAbsentUnlistedParts(t *testing.T) {
	b := openShipGateBrowser(t)
	mock := `<div data-mock-part="card">A</div><div data-mock-part="shown">B</div><div data-mock-part="gone">C</div>` +
		`<div data-mock-part="hidden">D</div><div data-mock-part="empty">E</div>`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<div data-mock-part="card">A</div><div data-mock-part="shown" style="color:red">other</div>`+
			`<div data-mock-part="hidden" style="visibility:hidden">D</div><div data-mock-part="empty"></div>`)
	}))
	t.Cleanup(server.Close)
	req := compareRequest(t, mock, "card")
	req.State.Clicks, req.State.BuildClicks = nil, nil
	req.URL, req.Unlisted = server.URL, true

	got, err := CompareState(context.Background(), b, req)
	if err != nil {
		t.Fatal(err)
	}
	var absent []string
	for _, part := range got.Parts {
		if part.Unlisted {
			absent = append(absent, part.Name)
		}
	}
	if want := []string{"gone", "hidden", "empty"}; !slices.Equal(absent, want) {
		t.Errorf("absent = %q, want %q", absent, want)
	}
}

func TestShipGate_CompareStateRepeatedNames(t *testing.T) {
	b := openShipGateBrowser(t)
	const first = `<div data-mock-part="card">A</div><div data-mock-part="row">B</div>`
	for _, tc := range []struct{ name, second, message string }{
		{"visible unlisted", `<div data-mock-part="row">C</div>`, `two rendered parts are named "row"`},
		{"display none", `<div data-mock-part="row" style="display:none">C</div>`, ""},
		{"visibility hidden", `<div data-mock-part="row" style="visibility:hidden">C</div>`, ""},
		{"inside the switcher", `<div class="mk-sw"><div data-mock-part="row">C</div></div>`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				fmt.Fprint(w, first+tc.second)
			}))
			t.Cleanup(server.Close)
			req := compareRequest(t, first, "card")
			req.State.Clicks, req.State.BuildClicks = nil, nil
			req.URL = server.URL

			_, err := CompareState(context.Background(), b, req)

			var failure *StateFailure
			message := ""
			if errors.As(err, &failure) {
				message = failure.Message
			} else if err != nil {
				t.Fatal(err)
			}
			if message != tc.message {
				t.Errorf("CompareState failure = %q, want %q", message, tc.message)
			}
		})
	}
}

// compareBuilt compares a mock body with a built page, on the part "card".
func compareBuilt(t *testing.T, b Browser, mock, built string) []mockreview.Difference {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, built)
	}))
	t.Cleanup(server.Close)
	req := compareRequest(t, mock, "card")
	req.State.Clicks, req.State.BuildClicks = nil, nil
	req.URL = server.URL
	got, err := CompareState(context.Background(), b, req)
	if err != nil {
		t.Fatal(err)
	}
	return got.Parts[0].Differences
}

func differenceOf(t *testing.T, differences []mockreview.Difference, property string) mockreview.Difference {
	t.Helper()
	for _, d := range differences {
		if d.Property == property {
			return d
		}
	}
	t.Fatalf("no %q difference in %+v", property, differences)
	return mockreview.Difference{}
}

func TestShipGate_CompareStateLeavesTheRealTimes(t *testing.T) {
	b := openShipGateBrowser(t)
	card := func(color string) string {
		return `<div data-mock-part="card" style="display:inline-block;width:auto;font:14px/20px monospace;background:` + color + `">Dec 12, 02:05 PM</div>`
	}
	// The box has no data-mock-scroll attribute, and its first line wraps only
	// with the real time, above the view.
	built := `<style>body { margin: 0; height: 1200px; font: 14px/20px monospace; }</style>` +
		`<div id="box" style="height:40px;width:100px;overflow:auto"><div>ran Dec 12, 02:05 PM</div>` +
		`<div>a</div><div>b</div><div>c</div><div>d</div><div>e</div></div>` + card("#ff0") +
		`<script>document.getElementById('box').scrollTop = 50; window.scrollTo(0, 30)</script>`

	difference := differenceOf(t, compareBuilt(t, b, card("#f00"), built), "background")
	// CompareState closes its own page, so Look runs the same script on a page
	// that stays open.
	if _, err := (visibleCase{mock: card("#f00"), built: built}).look(t, b); err != nil {
		t.Fatalf("look: %v", err)
	}

	var page struct {
		Text        string
		Width       float64
		Box, Window float64
	}
	if err := b.RunCode(`async page => page.evaluate(() => {
		const card = document.querySelector('[data-mock-part]');
		return { text: card.textContent, width: card.getBoundingClientRect().width,
			box: document.getElementById('box').scrollTop, window: window.scrollY };
	})`, &page); err != nil {
		t.Fatal(err)
	}
	if difference.BuiltBox.Width != page.Width || difference.MockBox.Width != page.Width {
		t.Errorf("box widths = %v and %v, want the real text's %v", difference.MockBox.Width, difference.BuiltBox.Width, page.Width)
	}
	if page.Text != "Dec 12, 02:05 PM" || page.Box != 50 || page.Window != 30 {
		t.Errorf("page after the compare = %+v, want the real text, box scroll 50 and window scroll 30", page)
	}
}

func TestShipGate_KeptDifferenceWithAnotherTime(t *testing.T) {
	b := openShipGateBrowser(t)
	card := func(text string) string {
		return `<div data-mock-part="card" style="width:300px;height:40px">` + text + `</div>`
	}
	mock := card("filed 36s ago")

	first := differenceOf(t, compareBuilt(t, b, mock, card("added 45s ago")), "text")
	second := differenceOf(t, compareBuilt(t, b, mock, card("added 2m ago")), "text")

	if !SameDifference(first, second) {
		t.Errorf("SameDifference(%+v, %+v) = false, want true", first, second)
	}
}

// requirePixel reads the picture near the far corner of the box.
func requirePixel(t *testing.T, name string, picture Picture, box mockreview.Box, want color.RGBA) {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(picture.PNG))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != picture.Size.Width || img.Bounds().Dy() != picture.Size.Height {
		t.Errorf("%s: size = %+v, picture is %v", name, picture.Size, img.Bounds())
	}
	x, y := int(box.X+box.Width)-2, int(box.Y+box.Height)-2
	if got := color.RGBAModel.Convert(img.At(x, y)); got != want {
		t.Errorf("%s: pixel at %d,%d of box %+v = %v, want %v (picture %+v)", name, x, y, box, got, want, picture.Size)
	}
}
