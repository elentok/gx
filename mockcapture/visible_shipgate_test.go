package mockcapture

import (
	"fmt"
	"html"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const visibleStyle = `<style>
	body { margin: 0; font: 14px/20px monospace; color: black; }
	[data-mock-part] { width: 300px; height: 60px; }
	button { width: 120px; height: 24px; }
</style>`

// visibleCase is one mock state against one built page.
type visibleCase struct {
	mock, built string
	// highlight marks the state as one that shows a highlight.
	highlight bool
	// saved stores the mock in the iframe form that gx mock save writes.
	saved bool
	// then is JavaScript run on the built page before the compare.
	then string
}

// look returns the rows outside tolerance as "part property", and the error.
func (c visibleCase) look(t *testing.T, b Browser) ([]string, error) {
	t.Helper()
	rows, err := c.rows(t, b)
	var differences []string
	for _, row := range rows {
		if row.finding.Verdict != "ok" {
			differences = append(differences, row.finding.Part+" "+row.finding.Property)
		}
	}
	return differences, err
}

// rows returns every row of look.tsv, and the compare's error.
func (c visibleCase) rows(t *testing.T, b Browser) ([]shipGateRow, error) {
	t.Helper()
	body := visibleStyle + c.mock
	if c.saved {
		body = fmt.Sprintf("<iframe srcdoc='%s'></iframe>", strings.ReplaceAll(html.EscapeString(body), "&#39;", "'"))
	}
	mock := filepath.Join(t.TempDir(), "mock.html")
	section := fmt.Sprintf(`<section data-mock-state="a" data-mock-width="400" data-mock-height="300" data-mock-highlight="%t">%s</section>`, c.highlight, body)
	if err := os.WriteFile(mock, []byte(section), 0o600); err != nil {
		t.Fatal(err)
	}
	loadShipGatePage(t, b, visibleStyle+c.built, 400, 300, c.then)
	out := t.TempDir()
	lookErr := Look(b, LookRequest{ShootRequest: ShootRequest{File: mock, Out: out}, allowTouch: true}, io.Discard)
	return readShipGateRows(t, filepath.Join(out, "look.tsv"), "a"), lookErr
}

func TestShipGate_VisibleDifferences(t *testing.T) {
	b := openShipGateBrowser(t)
	more := func(style string) string {
		return `<div data-mock-part="row"><button style="` + style + `">More actions</button></div>`
	}
	sample := func(name, color string) string {
		return `<div data-mock-part="row"><span data-mock-sample style="color:` + color + `">` + name + `</span></div>`
	}
	const card = `<div data-mock-part="card"><p>Title</p></div>`
	total := func(own, sample string) string {
		return `<div data-mock-part="total">` + own + ` <span data-mock-sample>` + sample + `</span></div>`
	}
	const hover = `<style>button:hover, button[data-mock-ps-hover] { background: red; }</style>` +
		`<div data-mock-part="row"><button id="b">Go</button></div>`
	// Chromium matches focus-visible on a button only for keyboard focus.
	focus := strings.ReplaceAll(hover, "hover", "focus-visible")
	const tab = `await page.keyboard.press('Tab');`
	for _, tc := range []struct {
		name string
		visibleCase
		want []string
	}{
		{"hover rules defect", visibleCase{saved: true, mock: more("opacity:0"), built: more("")}, []string{"row button[1] opacity"}},
		{"changed inner line", visibleCase{mock: card, built: `<div data-mock-part="card"><p>Heading</p></div>`}, []string{"card p[1] text"}},
		{"changed own line", visibleCase{
			mock:  `<div data-mock-part="card">Sent<p>Title</p></div>`,
			built: `<div data-mock-part="card">Queued<p>Title</p></div>`,
		}, []string{"card text"}},
		{"inner text in capitals by style", visibleCase{
			mock:  card,
			built: `<style>p { text-transform: uppercase; }</style>` + card,
		}, []string{"card p[1] text"}},
		{"hover rules fixed", visibleCase{saved: true, mock: more("opacity:0"), built: more("opacity:0")}, nil},
		{"opacity on an ancestor", visibleCase{
			mock:  `<div style="opacity:0">` + more("") + `</div>`,
			built: more(""),
		}, []string{"row opacity", "row button[1] opacity"}},
		{"unseen extra element", visibleCase{
			mock:  card,
			built: `<div data-mock-part="card"><p>Title</p><p style="opacity:0;position:absolute">Tip</p></div>`,
		}, nil},
		{"sample wording and width", visibleCase{mock: sample("Ann", "black"), built: sample("Bartholomew", "black")}, nil},
		{"sample colour", visibleCase{mock: sample("Ann", "black"), built: sample("Bartholomew", "red")}, []string{"row span[1] color"}},
		{"own text beside sample", visibleCase{mock: total("Total:", "5"), built: total("Summe:", "5")}, []string{"total text"}},
		{"sample beside own text", visibleCase{mock: total("Total:", "5"), built: total("Total:", "12")}, nil},
		{"own text in capitals by style", visibleCase{
			mock:  total("TOTAL:", "5"),
			built: `<style>div { text-transform: uppercase; }</style>` + total("Total:", "5"),
		}, nil},
		{"changed tag and added wrapper", visibleCase{
			mock:  card,
			built: `<div data-mock-part="card"><section><div>Title</div></section></div>`,
		}, []string{}},
		{"hidden extra child", visibleCase{
			mock:  card,
			built: `<div data-mock-part="card"><p>Title</p><p style="display:none">No</p><p style="visibility:hidden">No</p></div>`,
		}, nil},
		{"built hover in an unmarked state", visibleCase{mock: hover, built: hover, then: `await page.hover('#b');`}, nil},
		{"saved hover in an unmarked state", visibleCase{
			saved: true,
			mock:  strings.Replace(hover, `id="b"`, `id="b" data-mock-ps-hover`, 1),
			built: hover,
		}, nil},
		{"hover in a marked state", visibleCase{highlight: true, mock: hover, built: hover, then: `await page.hover('#b');`},
			[]string{"row button[1] background"}},
		{"built keyboard focus in an unmarked state", visibleCase{mock: focus, built: focus, then: tab}, nil},
		{"saved keyboard focus in an unmarked state", visibleCase{
			saved: true,
			mock:  strings.Replace(focus, `id="b"`, `id="b" data-mock-ps-focus-visible`, 1),
			built: focus,
		}, nil},
		{"keyboard focus in a marked state", visibleCase{highlight: true, mock: focus, built: focus, then: tab},
			[]string{"row button[1] background"}},
		{"popover stays open", visibleCase{
			mock: `<div data-mock-part="pop"><button>Go</button></div>`,
			built: `<div data-mock-part="pop"><button id="b">Go</button></div><script>
				const pop = document.querySelector('[data-mock-part]');
				for (const type of ['focusout', 'mouseout', 'pointerout']) document.body.addEventListener(type, () => pop.remove());
				pop.addEventListener('mouseleave', () => pop.remove());
			</script>`,
			then: `await page.focus('#b'); await page.hover('#b');`,
		}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.look(t, b)
			if err != nil {
				t.Fatalf("look: %v", err)
			}
			if !slices.Equal(got, tc.want) && len(got)+len(tc.want) > 0 {
				t.Errorf("differences = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestShipGate_ElementWords(t *testing.T) {
	b := openShipGateBrowser(t)
	const title = `<p>Title</p>`
	mock := `<div data-mock-part="card">` + title + `<button>Archive <b style="text-transform:uppercase">all <i>old</i></b>` +
		`<span data-mock-sample>(12)</span><span style="opacity:0">faded</span><span style="display:none">gone</span>` +
		`<span style="visibility:hidden">unseen</span> <svg width="8" height="8"><title>icon</title></svg></button></div>`
	rows, _ := visibleCase{mock: mock, built: `<div data-mock-part="card">` + title + `</div>`}.rows(t, b)
	assertShipGateFindings(t, rows, []shipGateFinding{
		{Part: "card", Property: "button[1] element", Verdict: "missing", Expected: "Archive ALL OLD", Actual: "absent"},
	})
}

// The two sides load at different times, so an animation that is not held
// reads another frame on each.
func TestShipGate_EndlessAnimation(t *testing.T) {
	b := openShipGateBrowser(t)
	const page = `<style>
		@keyframes fade { to { opacity: 0.1; } }
		@keyframes grow { to { transform: scale(3); } }
		b, i { display: block; width: 20px; height: 20px; background: red; }
		b { animation: fade 10s linear infinite; }
		i { animation: grow 10s linear infinite; }
	</style><div data-mock-part="status"><b></b><i></i></div>`
	for range 3 {
		got, err := visibleCase{mock: page, built: page}.look(t, b)
		if err != nil || len(got) != 0 {
			t.Fatalf("differences = %q, error = %v, want none", got, err)
		}
	}
	// The page is the caller's, so its animations go on after the look.
	var states string
	if err := b.RunCode(`async page => page.evaluate(() => document.getAnimations().map(a => a.playState).join())`, &states); err != nil {
		t.Fatal(err)
	}
	if states != "running,running" {
		t.Errorf("animations after the look = %q, want both running", states)
	}
}

func TestShipGate_MissingParts(t *testing.T) {
	b := openShipGateBrowser(t)
	const dialog = `<div data-mock-part="title"><p>Close</p></div><div data-mock-part="body"><p>Sure?</p></div>`

	t.Run("one missing part", func(t *testing.T) {
		got, err := visibleCase{mock: dialog, built: `<div data-mock-part="title"><p style="color:red">Close</p></div>`}.look(t, b)
		if err != nil {
			t.Fatalf("look: %v", err)
		}
		if want := []string{"title p[1] color", "body part"}; !slices.Equal(got, want) {
			t.Errorf("differences = %q, want %q", got, want)
		}
	})
	t.Run("wrong page", func(t *testing.T) {
		got, err := visibleCase{mock: dialog, built: `<p>The list</p>`}.look(t, b)
		if err == nil || !strings.Contains(err.Error(), "title, body") {
			t.Errorf("error = %v, want one that names title and body", err)
		}
		if want := []string{"title part", "body part"}; !slices.Equal(got, want) {
			t.Errorf("differences = %q, want %q", got, want)
		}
	})
	t.Run("dialog open", func(t *testing.T) {
		got, err := visibleCase{mock: dialog, built: dialog}.look(t, b)
		if err != nil || len(got) != 0 {
			t.Errorf("differences = %q, error = %v, want none", got, err)
		}
	})
}
