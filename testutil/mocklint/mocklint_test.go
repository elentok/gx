package mocklint

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/mockcapture"
)

const okBody = `<section data-mock-state="a" data-mock-width="390"><p>hi</p></section>`

func page(head, body string) string {
	return "<html><head>" + head + "</head><body>" + body + "</body></html>"
}

// saved is a section in the iframe form; srcdoc is already escaped.
func saved(srcdoc string) string {
	return `<section data-mock-state="s" data-mock-width="1280" data-mock-height="800">
  <iframe title="s" width="1280" height="800" srcdoc='<!doctype html><html><body>` + srcdoc + `</body></html>'></iframe>
</section>`
}

func rules(fs []Finding) []string {
	var r []string
	for _, f := range fs {
		r = append(r, f.Rule)
	}
	return r
}

func TestLint(t *testing.T) {
	inlined := `<style data-mock-inlined>:root{--c:#fff;--f:system-ui;color:white;background:rgb(0,0,0)}</style>`
	const scroll = `<script data-mock-scroll>scrollTo(0, 2000)</script>`
	const boxScroll = `<script data-mock-scroll>scrollTo(0, 0)` + mockcapture.ScrollRestore + `</script>`
	cases := []struct {
		name string
		text string
		want string // rule of the single finding, "" for none
	}{
		{"saved colors and system-ui", page("", saved(`<style>p{color:#abc;font-family:system-ui}</style><p style="color:red">hi</p>`)), ""},
		{"color outside the srcdoc", page("", saved(`<p></p>`)+`<p style="color:#abc"></p>`), RuleColor},
		{"saved scroll line", page("", saved(scroll)), ""},
		{"saved scroll line decimal and negative", page("", saved(`<script data-mock-scroll>scrollTo(-1.5, 20.25)</script>`)), ""},
		{"saved box scroll restore", page("", saved(boxScroll)), ""},
		{"saved box scroll restore with more code", page("", saved(strings.Replace(boxScroll, "</script>", ";alert(1)</script>", 1))), RuleScript},
		{"saved box scroll restore changed", page("", saved(strings.Replace(boxScroll, `"instant"`, `"smooth"`, 1))), RuleScript},
		{"saved box scroll restore and a second script", page("", saved(boxScroll+`<script>1</script>`)), RuleScript},
		{"saved second script", page("", saved(scroll+`<script>1</script>`)), RuleScript},
		{"saved scroll line twice", page("", saved(scroll+scroll)), RuleScript},
		{"saved scroll line with other code", page("", saved(`<script data-mock-scroll>scrollTo(0, 0);alert(1)</script>`)), RuleScript},
		{"saved entity-encoded script", page("", saved(`&lt;script>1&lt;/script>`)), RuleScript},
		{"scroll line outside a srcdoc", page("", saved("")+scroll), RuleScript},
		{"saved switcher", page("", saved(`<div class="mk-sw"></div>`)), RuleSwitcher},
		{"saved state markup without width", page("", saved(`<div data-mock-state="app"></div>`)), ""},
		{"double-quoted srcdoc script", page("", `<section data-mock-state="s" data-mock-width="1"><iframe srcdoc="&lt;script>1&lt;/script>"></iframe></section>`), RuleScript},
		{"double-quoted srcdoc switcher", page("", `<section data-mock-state="s" data-mock-width="1"><iframe srcdoc="&lt;div class='mk-sw'>&lt;/div>"></iframe></section>`), RuleSwitcher},
		{"div state srcdoc script", page("", `<div data-mock-state="s" data-mock-width="1"><iframe srcdoc='&lt;script>1&lt;/script>'></iframe></div>`), RuleScript},
		{"double-quoted srcdoc scroll line", page("", `<section data-mock-state="s" data-mock-width="1"><iframe srcdoc="<script data-mock-scroll>scrollTo(0, 5)</script>"></iframe></section>`), ""},
		{"both forms", page("", okBody+saved(`<p></p>`)), ""},
		{"stored open fields", page("", `<section data-mock-state="a" data-mock-width="390" data-mock-page="#add"`+
			` data-mock-clicks="[&#34;text=Red&#34;,&#34;.mk-sw&#34;,&#34;nav &gt; button&#34;]"`+
			` data-mock-size-reason="system-ui"></section>`), ""},
		{"srcdoc outside a state section", page("", okBody+`<iframe srcdoc='<p style="color:#abc"></p>'></iframe>`), RuleColor},
		{"clean with exempt block", page(inlined, okBody), ""},
		{"tokens in var()", page(`<style>p{color:var(--c)}</style>`, okBody), ""},
		{"class named like a color", page(`<style>.red,#add{margin:0}</style>`, okBody), ""},
		{"hex in style", page(`<style>p{color:#abc}</style>`, okBody), RuleColor},
		{"hex in attr", page("", `<section style="color:#ff0000" data-mock-state="a" data-mock-width="1"></section>`), RuleColor},
		{"rgba", page(`<style>p{color:rgba(0,0,0,.5)}</style>`, okBody), RuleColor},
		{"hsl", page(`<style>p{color:hsl(0 0% 0%)}</style>`, okBody), RuleColor},
		{"hsla", page(`<style>p{color:hsla(0 0% 0% / .5)}</style>`, okBody), RuleColor},
		{"named color", page(`<style>p{color:white}</style>`, okBody), RuleColor},
		{"root outside exempt block", page(`<style>:root{--c:red}</style>`, okBody), RuleColor},
		{"system-ui", page(`<style>p{font-family:system-ui}</style>`, okBody), RuleSystemUI},
		{"script", page("", okBody+`<script>1</script>`), RuleScript},
		{"switcher", page("", okBody+`<div class="mk-sw"></div>`), RuleSwitcher},
		{"no state markup", page("", `<p data-mock-width="1"></p>`), RuleNoState},
		{"no width markup", page("", `<section data-mock-state="a"></section>`), RuleNoWidth},
		{"state without width", page("", okBody+`<section data-mock-state="b"></section>`), RuleStateWidth},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := rules(Lint("m.html", c.text))
			switch {
			case c.want == "" && len(got) != 0:
				t.Fatalf("want no findings, got %v", got)
			case c.want != "" && (len(got) != 1 || got[0] != c.want):
				t.Fatalf("want [%s], got %v", c.want, got)
			}
		})
	}
}

func TestFindingNamesFileAndRule(t *testing.T) {
	fs := Lint("dir/m.html", page(`<style>p{color:#abc}</style>`, okBody))
	if len(fs) != 1 {
		t.Fatalf("findings: %v", fs)
	}
	msg := fs[0].String()
	if !strings.Contains(msg, "dir/m.html") || !strings.Contains(msg, RuleColor) {
		t.Fatalf("message %q lacks file or rule", msg)
	}
}

func TestSwitcherSnippetCarriesClass(t *testing.T) {
	data, err := os.ReadFile("../../skills/gx-prototype/switcher-snippet.html")
	if err != nil {
		t.Fatal(err)
	}
	if SwitcherClass != "mk-sw" || !strings.Contains(string(data), `class="`+SwitcherClass+`"`) {
		t.Fatalf("snippet must carry class %q", SwitcherClass)
	}
	if !slices.Contains(rules(Lint("snippet", string(data))), RuleSwitcher) {
		t.Fatal("the snippet itself must trip the switcher rule")
	}
}
