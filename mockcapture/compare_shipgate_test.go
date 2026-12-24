package mockcapture

import (
	"bytes"
	"context"
	"fmt"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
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
