package mockcapture

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

const textSizePage = `<!doctype html><html style="-webkit-text-size-adjust: 100%"><head><style>
#plain { -webkit-text-size-adjust: 100% }
@media (min-width: 1px) { #media { -webkit-text-size-adjust: 100% } }
#important { -webkit-text-size-adjust: 100% !important }
.card { color: red; .deep { color: red } -webkit-text-size-adjust: 90% }
#fallback { padding: var(--pad); padding-right: 1px; -webkit-text-size-adjust: 100% }
#none { color: red }
</style></head><body>
<div id="scripted"></div><div style="height: 3000px"></div>
<script>
document.getElementById("scripted").style.webkitTextSizeAdjust = "100%"
scrollTo(0, 50)
</script>`

// TestShipGate_TextSizeAdjust is here because only a real browser drops the
// -webkit- prefix, which is the only spelling iOS Safari reads.
func TestShipGate_TextSizeAdjust(t *testing.T) {
	b := openShipGateBrowser(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, textSizePage)
	}))
	t.Cleanup(server.Close)

	step, err := captureStep(true)
	if err != nil {
		t.Fatal(err)
	}
	var got capturedState
	if err := OpenState(context.Background(), b, StateOpen{URL: server.URL, Width: 390, Height: 844, Step: step}, &got); err != nil {
		t.Fatal(err)
	}

	both := "text-size-adjust: 100%; -webkit-text-size-adjust: 100%;"
	for selector, want := range map[string]string{
		"#plain":     both,
		"#media":     both,
		"#important": "text-size-adjust: 100% !important; -webkit-text-size-adjust: 100% !important;",
		"#none":      "color: red;",
	} {
		found := regexp.MustCompile(regexp.QuoteMeta(selector) + ` \{([^{}]*)\}`).FindStringSubmatch(got.Doc)
		if found == nil || strings.TrimSpace(found[1]) != want {
			t.Errorf("rule %s = %q, want %q", selector, found, want)
		}
	}
	for name, want := range map[string]string{
		"nested declarations": "text-size-adjust: 90%; -webkit-text-size-adjust: 90%;",
		"rebuilt block":       "padding-right: 1px; " + both,
	} {
		if !strings.Contains(got.Doc, want) {
			t.Errorf("%s: saved document lacks %q:\n%s", name, want, got.Doc)
		}
	}

	doc, err := html.Parse(strings.NewReader(got.Doc))
	if err != nil {
		t.Fatal(err)
	}
	styles := map[string]string{}
	for node := range doc.Descendants() {
		id := node.Data
		for _, attr := range node.Attr {
			if attr.Key == "id" {
				id = attr.Val
			}
		}
		for _, attr := range node.Attr {
			if attr.Key == "style" {
				styles[id] = attr.Val
			}
		}
	}
	for id, want := range map[string]string{
		"html":     "text-size-adjust: 100%; scroll-behavior: auto !important; -webkit-text-size-adjust: 100%;",
		"scripted": both,
	} {
		if styles[id] != want {
			t.Errorf("style of %s = %q, want %q", id, styles[id], want)
		}
	}
}
