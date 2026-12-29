package mockcapture

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

const openPageSetup = `async page => {
	await page.setViewportSize({ width: 900, height: 640 });
	await page.setContent('<details><summary>Menu</summary>items</details><input><div style="height:3000px"></div>');
	await page.click('summary');
	await page.fill('input', 'typed');
	await page.evaluate(() => window.scrollTo(0, 500));
	return true;
}`

const openPageRead = `async page => ({
	size: page.viewportSize(),
	...await page.evaluate(() => ({
		menuOpen: !!document.querySelector('details[open]'),
		typed: document.querySelector('input')?.value ?? '',
		scroll: window.scrollY,
	})),
})`

type openPage struct {
	Size     struct{ Width, Height int }
	MenuOpen bool
	Typed    string
	Scroll   int
}

// A second tab checks that the session still drives the tab it drove before,
// and not only that this tab was left alone.
func TestShipGate_ShootKeepsOpenPage(t *testing.T) {
	b := openShipGateBrowser(t)
	for _, args := range [][]string{{"tab-new"}, {"tab-select", "0"}} {
		out, stderr, err := playwrightCLI(b.Env, b.Dir, append([]string{"-s=" + b.Session}, args...)...)
		if err != nil || bytes.Contains(out, []byte("### Error")) {
			t.Fatalf("%v: %v\n%s%s", args, err, out, stderr)
		}
	}
	var ok bool
	if err := b.RunCode(openPageSetup, &ok); err != nil {
		t.Fatal(err)
	}

	mock := filepath.Join(t.TempDir(), "mock.html")
	const html = `<section data-mock-state="a" data-mock-width="400"><div data-mock-part="card">card</div></section>`
	if err := os.WriteFile(mock, []byte(html), 0o644); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	var printed bytes.Buffer
	if err := Shoot(b, ShootRequest{File: mock, Out: out}, &printed); err != nil {
		t.Fatal(err)
	}

	var got openPage
	if err := b.RunCode(openPageRead, &got); err != nil {
		t.Fatal(err)
	}
	want := openPage{MenuOpen: true, Typed: "typed", Scroll: 500}
	want.Size.Width, want.Size.Height = 900, 640
	if got != want {
		t.Errorf("open page after the shot = %+v, want %+v", got, want)
	}
	for _, image := range []string{stateImage(out, "a"), partImage(out, "a", "card")} {
		if _, err := os.Stat(image); err != nil {
			t.Errorf("mock image not written: %v", err)
		}
	}
}
