package mockcapture

import (
	"slices"
	"testing"
)

const tall = `<div style="height:1000px"></div>`

func TestShipGate_ScrolledFixedParts(t *testing.T) {
	b := openShipGateBrowser(t)
	const scrollBuilt = `await page.evaluate(() => window.scrollTo(0, 250));`
	const flow = `<div data-mock-part="flow"><p>Body</p></div>`
	for _, tc := range []struct{ name, page, mockScroll string }{
		{name: "fixed part", page: `<div data-mock-part="bar" style="position:fixed;top:100px"><p>Bar</p></div>` + flow},
		{name: "fixed svg part", page: `<svg data-mock-part="icon" style="position:fixed;top:100px"><rect width="10" height="10"/></svg>` + flow},
		{name: "fixed child", page: `<div data-mock-part="card"><p style="position:fixed;top:100px;margin:0">Pin</p></div>`},
		{name: "in-flow part", page: flow},
		{name: "fixed inside a transform", page: `<div style="transform:translateX(0)"><div data-mock-part="held" style="position:fixed;top:10px"><p>Held</p></div></div>` + flow},
		{name: "mock scrolled elsewhere", page: `<div data-mock-part="bar" style="position:fixed;top:100px"><p>Bar</p></div>` + flow,
			mockScroll: `<script data-mock-scroll>scrollTo(0, 100)</script>`},
	} {
		// A section mock stores no page scroll, so the built page stays scrolled and
		// only the measuring rule can make the rows agree.
		for _, form := range []struct {
			name  string
			saved bool
		}{{"section", false}, {"saved", true}} {
			if tc.mockScroll != "" && !form.saved {
				continue
			}
			t.Run(tc.name+"/"+form.name, func(t *testing.T) {
				got, err := visibleCase{
					saved: form.saved,
					mock:  tc.page + tall + tc.mockScroll,
					built: tc.page + tall,
					then:  scrollBuilt,
				}.look(t, b)
				if err != nil || len(got) != 0 {
					t.Errorf("differences = %q, error = %v, want none", got, err)
				}
			})
		}
	}
}

func TestShipGate_ScrolledBoxes(t *testing.T) {
	b := openShipGateBrowser(t)
	const restore = `<script data-mock-scroll>scrollTo(0, 0)` + ScrollRestore + `</script>`
	const lines = `<p>One</p><p>Two</p><p>Three</p><p>Four</p><p>Five</p><p>Six</p>`
	const words = `<span>Alpha</span> <span>Bravo</span> <span>Charlie</span> <span>Delta</span>`
	// box is a part holding one scroll box; stored is the saved mock's attributes.
	box := func(style, stored, content string) string {
		return `<div data-mock-part="list"><div id="box" style="overflow:auto;` + style + `" ` + stored + `>` + content + `</div></div>`
	}
	for _, tc := range []struct{ name, style, stored, content string }{
		{"down", "height:50px", `data-mock-scroll-top="40"`, lines},
		{"sideways", "width:80px;white-space:nowrap", `data-mock-scroll-left="30"`, words},
		{"column-reverse", "height:50px;display:flex;flex-direction:column-reverse", `data-mock-scroll-top="-40"`, lines},
		{"smooth", "height:50px;scroll-behavior:smooth", `data-mock-scroll-top="40"`, lines},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := visibleCase{
				saved: true,
				mock:  box(tc.style, tc.stored, tc.content) + restore,
				built: box(tc.style, "", tc.content),
			}.look(t, b)
			if err != nil || len(got) != 0 {
				t.Errorf("differences = %q, error = %v, want none", got, err)
			}
		})
	}

	for _, tc := range []struct {
		name, mock, built, want string
	}{
		{
			"no built box in the part",
			box("height:50px", `data-mock-scroll-top="40"`, lines),
			box("height:50px;overflow:visible", "", lines),
			"list scroll[1]",
		},
		{
			"no built box outside every part",
			`<div style="height:50px;overflow:auto" data-mock-scroll-top="40">` + lines + `</div>` + box("height:50px", "", lines),
			box("height:50px", "", lines),
			"page scroll[1]",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := visibleCase{saved: true, mock: tc.mock + restore, built: tc.built}.look(t, b)
			if err != nil || !slices.Contains(got, tc.want) {
				t.Errorf("differences = %q, error = %v, want %q among them", got, err, tc.want)
			}
		})
	}

	t.Run("built scroll is put back", func(t *testing.T) {
		page := func(stored string) string { return box("height:50px", stored, lines) + tall }
		got, err := visibleCase{
			saved: true,
			mock:  page(`data-mock-scroll-top="40"`) + `<script data-mock-scroll>scrollTo(0, 100)` + ScrollRestore + `</script>`,
			built: page(""),
			then:  `await page.evaluate(() => { window.scrollTo(0, 30); document.querySelector("#box").scrollTop = 7; });`,
		}.look(t, b)
		if err != nil || len(got) != 0 {
			t.Errorf("differences = %q, error = %v, want none", got, err)
		}
		var after []int
		if err := b.RunCode(`async page => page.evaluate(() => [window.scrollY, document.querySelector("#box").scrollTop])`, &after); err != nil {
			t.Fatal(err)
		}
		if want := []int{30, 7}; !slices.Equal(after, want) {
			t.Errorf("built page scroll = %v, want %v", after, want)
		}
	})
}
