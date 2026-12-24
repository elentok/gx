package mockcapture

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const leaveOutPage = `<!doctype html><head><title>t</title></head><body>
<p data-mock-part="kept">kept</p>
<div data-mock-part="later"><p>later text</p><button>later only</button></div>
<button onclick="document.getElementById('menu').hidden = false">open</button>
<div id="menu" hidden><p>menu</p><p data-mock-part="later-item">later item</p></div>
<div data-mock-part="stubborn" style="display: block !important">stubborn</div>`

func TestShipGate_LeaveOut(t *testing.T) {
	b := openShipGateBrowser(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("content-type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, leaveOutPage)
	}))
	t.Cleanup(server.Close)

	req := SaveRequest{List: filepath.Join(b.Dir, "states.json"), Out: filepath.Join(b.Dir, "mock.html"), Shots: t.TempDir()}
	list := `[{"name": "menu", "width": 800, "url": "` + server.URL + `", "clicks": ["text=open"]}]`
	if err := os.WriteFile(req.List, []byte(list), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Save(b, req, io.Discard); err != nil {
		t.Fatal(err)
	}

	req.LeaveOut = []string{"later", "later-item"}
	if err := Save(b, req, io.Discard); err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(req.Out)
	if err != nil {
		t.Fatal(err)
	}
	states, err := ParseVariant(src, req.LeaveOut)
	if err != nil {
		t.Fatal(err)
	}
	doc := states[0].Document
	for _, gone := range []string{"later text", "later item", `data-mock-part="later`, "data-mock-hide", "display: none"} {
		if strings.Contains(doc, gone) {
			t.Errorf("variant holds %q", gone)
		}
	}
	if !strings.Contains(doc, `data-mock-part="kept"`) || !strings.Contains(doc, "menu") {
		t.Errorf("variant lost the rest: %s", doc)
	}

	// The only way into this state is a button inside a left-out part.
	list = `[{"name": "menu", "width": 800, "url": "` + server.URL + `", "clicks": ["text=later only"]}]`
	if err := os.WriteFile(req.List, []byte(list), 0o644); err != nil {
		t.Fatal(err)
	}
	req.LeaveOut = []string{"later"}
	if err := Save(b, req, io.Discard); err != nil {
		t.Fatal(err)
	}
	if src, err = os.ReadFile(req.Out); err != nil {
		t.Fatal(err)
	}
	got, ok, err := StateVariant(src, "menu", req.LeaveOut)
	if err != nil || !ok || got.Document != "" || !strings.Contains(string(src), `data-mock-unreachable="true"`) {
		t.Errorf("variant = %+v, %v, %v, want unreachable", got, ok, err)
	}

	req.LeaveOut = []string{"stubborn"}
	if err := Save(b, req, io.Discard); err == nil || !strings.Contains(err.Error(), `left-out part "stubborn" is still visible`) {
		t.Errorf("error = %v, want the visible part", err)
	}
}
