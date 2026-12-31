package inlineimages

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"maps"
	"os"
	"path/filepath"

	"github.com/elentok/gx/testutil/gxfixture/output"
)

var (
	blue  = color.RGBA{0x6c, 0xb4, 0xff, 0xff}
	green = color.RGBA{0x55, 0xd9, 0x96, 0xff}
	amber = color.RGBA{0xf2, 0xb8, 0x45, 0xff}
)

// writeImages writes the shape's image files into demo's repo and, for cases,
// the fixture's home.
func writeImages(env output.PostStartEnv, shape string) error {
	shots := filepath.Join(env.Repo, "shots")
	images := map[string]image.Image{
		"settings-desktop.png": pageShot(1280, 800, blue),
		"epics-desktop.png":    pageShot(1280, 800, green),
		"settings-phone.png":   pageShot(390, 844, blue),
		"epics-phone.png":      pageShot(390, 844, green),
		"before.png":           pageShot(1280, 800, amber),
		"slow.png":             pageShot(1280, 800, blue),
		"icon.png":             iconShot(),
		"timeline.png":         timelineShot(),
	}
	files := map[string][]byte{
		filepath.Join(shots, "broken.png"): []byte("not a picture\n"),
		filepath.Join(shots, "flow.svg"):   []byte(flowSVG),
	}
	if shape == "cases" {
		maps.Copy(images, map[string]image.Image{
			"twice.png":       pageShot(1280, 800, amber),
			"person.png":      pageShot(390, 844, amber),
			"tool-call.png":   pageShot(1280, 800, green),
			"long-first.png":  pageShot(1280, 800, green),
			"long-second.png": pageShot(390, 844, blue),
		})
		home, err := encode(pageShot(1280, 800, blue))
		if err != nil {
			return err
		}
		files[filepath.Join(env.Root, "home", "pictures", "home-shot.png")] = home
	}
	for name, img := range images {
		data, err := encode(img)
		if err != nil {
			return err
		}
		files[filepath.Join(shots, name)] = data
	}
	for path, data := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func encode(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	err := png.Encode(&buf, img)
	return buf.Bytes(), err
}

// flowSVG has dark lines and no background, like most exported diagrams.
const flowSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="560" height="180" font-family="sans-serif" font-size="18" fill="#111">
<g fill="none" stroke="#111" stroke-width="2"><rect x="10" y="60" width="130" height="60" rx="8"/><rect x="215" y="60" width="130" height="60" rx="8"/><rect x="420" y="60" width="130" height="60" rx="8"/>
<path d="M140 90h70m-10-7 10 7-10 7M345 90h70m-10-7 10 7-10 7"/></g>
<text x="75" y="96" text-anchor="middle">Agent</text><text x="280" y="96" text-anchor="middle">Reply</text><text x="485" y="96" text-anchor="middle">Picture</text></svg>
`

func fill(img draw.Image, x0, y0, x1, y1 int, c color.Color) {
	draw.Draw(img, image.Rect(x0, y0, x1, y1), image.NewUniform(c), image.Point{}, draw.Src)
}

// pageShot looks like a screenshot of a page: a header, a sidebar when it is wide, and rows.
func pageShot(w, h int, accent color.Color) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fill(img, 0, 0, w, h, color.RGBA{0x16, 0x1c, 0x25, 0xff})
	fill(img, 0, 0, w, 64, color.RGBA{0x22, 0x2b, 0x38, 0xff})
	fill(img, w-150, 16, w-20, 48, accent)
	left := 24
	if w > 600 {
		fill(img, 0, 64, 240, h, color.RGBA{0x1b, 0x23, 0x2e, 0xff})
		for y := 100; y < h-60; y += 48 {
			fill(img, 24, y, 190, y+14, color.RGBA{0x55, 0x62, 0x74, 0xff})
		}
		left = 280
	}
	for i, y := 0, 104; y < h-90; i, y = i+1, y+96 {
		fill(img, left, y, w-24, y+76, color.RGBA{0x26, 0x30, 0x3e, 0xff})
		fill(img, left+20, y+18, left+20+(w-left)/3, y+32, color.RGBA{0xd5, 0xdc, 0xe6, 0xff})
		fill(img, left+20, y+46, left+20+(w-left)/2, y+56, color.RGBA{0x7a, 0x87, 0x99, 0xff})
		if i%2 == 0 {
			fill(img, w-90, y+26, w-48, y+50, accent)
		}
	}
	return img
}

// iconShot is a 24 pixel round icon on a transparent background.
func iconShot() image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 24, 24))
	for y := range 24 {
		for x := range 24 {
			if dx, dy := x-12, y-12; dx*dx+dy*dy <= 121 {
				img.Set(x, y, color.RGBA{0xd9, 0x3a, 0x7c, 0xff})
			}
		}
	}
	return img
}

// timelineShot is a very wide strip of 24 bars.
func timelineShot() image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 2400, 160))
	fill(img, 0, 0, 2400, 160, color.RGBA{0x16, 0x1c, 0x25, 0xff})
	for i := range 24 {
		top := 130 - (i*37)%110
		fill(img, i*100+20, top, i*100+80, 140, color.RGBA{0x6c, 0xb4, 0xff, 0xff})
	}
	return img
}
