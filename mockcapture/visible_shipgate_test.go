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

func timeRow(body string) string {
	return `<div data-mock-part="row"><span>` + body + `</span></div>`
}

func TestShipGate_TimesAreEqual(t *testing.T) {
	b := openShipGateBrowser(t)
	texts := func(mock, built string) visibleCase {
		return visibleCase{mock: timeRow(mock), built: timeRow(built)}
	}
	narrow := func(time string) string {
		return `<div data-mock-part="row" style="width:100px"><span>run ` + time + `</span> <b>x</b></div>`
	}
	outside := func(time string) string {
		return `<span>` + time + `</span><span data-mock-part="row" style="display:inline-block;width:40px">Go</span>`
	}
	scrolled := func(time string) string {
		return `<div data-mock-part="row"><div data-mock-scroll-top="50" style="height:40px;width:100px;overflow:auto">` +
			`<div>ran ` + time + `</div><div>a</div><div>b</div><div>c</div><div>d</div><div>e</div></div></div>`
	}
	// A hand-written mock whose state element is the scroll box, which its own
	// script has scrolled past the time.
	scrolledState := func() visibleCase {
		const row = `<div data-mock-part="row">Go</div>`
		return visibleCase{
			mock: `<style>[data-mock-state] { height: 40px; overflow: auto; }</style>` +
				`<div style="width:100px">ran 10h 59m ago</div><div style="height:30px"></div>` + row +
				`<div style="height:500px"></div>` +
				`<script>document.querySelector('[data-mock-state]').scrollTop = 50;</script>`,
			built: `<style>.box { height: 40px; overflow: auto; }</style>` +
				`<div class="box"><div style="width:100px">ran 9s ago</div><div style="height:30px"></div>` + row +
				`<div style="height:500px"></div></div>` +
				`<script>document.querySelector('.box').scrollTop = 50;</script>`,
		}
	}
	for _, tc := range []struct {
		name string
		visibleCase
	}{
		{"row age", texts("gx · filed 36s ago", "gx · filed 45s ago")},
		{"short row age", texts("dotfiles · 1s", "dotfiles · 3s")},
		{"one more digit", texts("9s", "10s")},
		{"another unit", texts("59s", "1m")},
		{"just now", texts("just now", "2 min ago")},
		{"length before a word", texts("5h limit", "7d limit")},
		{"clock time", texts("14:05", "09:30")},
		{"day word", texts("Today 21:00", "Tomorrow 08:30")},
		{"month date", texts("Dec 12, 02:05 PM", "Jan 3, 11:00 AM")},
		{"weekday and clock", texts("Mon 7, 2:30 PM", "Tue 8, 3:45 PM")},
		{"weekday and day", texts("Tue 8", "Wed 9")},
		{"hour with no minutes", texts("9 AM", "10 AM")},
		{"slash date", texts("12/27/2026, 2:05:09 PM", "12/28/2026, 3:05:09 PM")},
		{"new time equals a neighbour's old time", visibleCase{
			mock:  timeRow("1s</span> <span>2s"),
			built: timeRow("2s</span> <span>3s"),
		}},
		{"longer time wraps in a narrow part", visibleCase{mock: narrow("9s ago"), built: narrow("10h 59m ago")}},
		{"time split into two text nodes", texts("9s", "9<!---->s")},
		{"time outside a part moves it", visibleCase{mock: outside("9s"), built: outside("1h 05m 30s")}},
		{"time wraps above the view of a scrolled box", visibleCase{mock: scrolled("9s ago"), built: scrolled("10h 59m ago")}},
		{"time wraps above the view of a scrolled state element", scrolledState()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.look(t, b)
			if err != nil || len(got) != 0 {
				t.Errorf("differences = %q, error = %v, want none", got, err)
			}
		})
	}
}

func TestShipGate_TimesBesideOtherChanges(t *testing.T) {
	b := openShipGateBrowser(t)
	const text = "row span[1] text"

	t.Run("one difference beside a time", func(t *testing.T) {
		got, err := visibleCase{mock: timeRow("gx · filed 36s ago"), built: timeRow("gx · added 36s ago")}.look(t, b)
		if want := []string{text}; err != nil || !slices.Equal(got, want) {
			t.Errorf("differences = %q, error = %v, want %q", got, err, want)
		}
	})

	for _, tc := range []struct{ name, mock, built string }{
		{"changed word beside a time", "ran 14:05", "done 09:30"},
		{"missing time", "gx · filed 36s ago", "gx · filed"},
		{"length against a date", "3d", "Tue 8"},
		{"number after a day word", "Today 3", "Today 4"},
		{"count of decisions", "2 Decisions", "3 Decisions"},
		{"milliseconds", "120 ms", "130 ms"},
		{"decimal seconds", "1.2 s", "1.3 s"},
		{"millions", "1.2M", "1.3M"},
		{"hyphenated hours", "5-hour burn", "6-hour burn"},
		{"name with a length inside", "fix-5m-x", "fix-6m-x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := visibleCase{mock: timeRow(tc.mock), built: timeRow(tc.built)}.look(t, b)
			if err != nil || !slices.Contains(got, text) {
				t.Errorf("differences = %q, error = %v, want %q", got, err, text)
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
