package mockcapture

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

const panelPage = `<!doctype html><button id="open">open</button><ul></ul>
<script>
document.getElementById('open').onclick = async () => {
  const items = await (await fetch('/list' + location.search)).json();
  for (const item of items) document.querySelector('ul').append(
    Object.assign(document.createElement('li'), { textContent: item }));
};
</script>`

const spinPage = `<!doctype html><style>
@keyframes spin { to { transform: rotate(1turn) } }
div { width: 40px; height: 40px; background: red; animation: spin 1s linear infinite }
</style><div></div>`

// stateServer serves the pages of these tests. /list answers after ?delay=
// milliseconds, /hang and /events never end.
func stateServer(t *testing.T) *httptest.Server {
	t.Helper()
	release := make(chan struct{})
	html := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, body)
		}
	}
	mux := http.NewServeMux()
	mux.Handle("/panel", html(panelPage))
	mux.Handle("/alert", html(`<!doctype html><button id="open" onclick="alert('boom')">open</button><script>alert('boom')</script>`))
	mux.Handle("/spin", html(spinPage))
	mux.Handle("/mock", func() http.HandlerFunc {
		page := html(spinPage)
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
			page(w, r)
		}
	}())
	mux.Handle("/stuck", html(`<!doctype html><p>x</p><script>fetch('/hang')</script>`))
	mux.Handle("/streams", html(`<!doctype html><p>x</p><script>new EventSource('/events'); fetch('/events')</script>`))
	mux.HandleFunc("/list", func(w http.ResponseWriter, r *http.Request) {
		delay, _ := strconv.Atoi(r.URL.Query().Get("delay"))
		select {
		case <-time.After(time.Duration(delay) * time.Millisecond):
		case <-release:
		}
		_, _ = io.WriteString(w, `["one","two","three"]`)
	})
	mux.HandleFunc("/hang", func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	})
	mux.HandleFunc("/events", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-release:
		}
	})
	// The part shows on an event that comes well after the page stops changing.
	mux.Handle("/late", html(`<!doctype html><p>loading</p><p data-mock-part="note" hidden>empty</p>
<script>new EventSource('/later').onmessage = () => { document.querySelector('[data-mock-part]').hidden = false };</script>`))
	mux.HandleFunc("/later", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.(http.Flusher).Flush()
		select {
		case <-time.After(1500 * time.Millisecond):
			_, _ = io.WriteString(w, "data: ready\n\n")
			w.(http.Flusher).Flush()
		case <-r.Context().Done():
		case <-release:
		}
		select {
		case <-r.Context().Done():
		case <-release:
		}
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(release) })
	return server
}

func TestShipGate_WaitsForParts(t *testing.T) {
	b := openShipGateBrowser(t)
	server := stateServer(t)
	for _, c := range []struct {
		name  string
		parts []string
		limit time.Duration
		want  bool
	}{
		{"a late part is waited for", []string{"note"}, 0, true},
		{"a part that never shows fails nothing", []string{"gone"}, time.Second, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			var shown bool
			err := OpenState(context.Background(), b, StateOpen{URL: server.URL + "/late", Width: 800, Height: 600,
				Parts: c.parts, SettleLimit: c.limit,
				Step: "async page => page.locator('[data-mock-part=note]').isVisible()"}, &shown)
			if err != nil || shown != c.want {
				t.Errorf("shown = %v, %v, want %v", shown, err, c.want)
			}
		})
	}
}

const countItems = `async page => page.locator('li').count()`

// keysPage logs what reaches it, in order, and says how its first request ended.
const keysPage = `<!doctype html><input id="box"><button id="focus">focus</button><p></p><ul></ul>
<script>
const box = document.getElementById('box');
const log = text => document.querySelector('ul').append(
  Object.assign(document.createElement('li'), { textContent: text }));
document.getElementById('focus').onclick = () => { log('clicked'); box.focus(); };
box.oninput = () => log('box=' + box.value);
document.onkeydown = e => {
  if (e.key === 'Meta' || (e.target === box && !e.metaKey)) return;
  log((e.metaKey ? 'Meta+' : '') + e.key);
};
fetch('/data').then(r => r.text(), () => 'failed')
  .then(text => document.querySelector('p').textContent = text);
</script>`

func TestShipGate_ClickEntries(t *testing.T) {
	b := openShipGateBrowser(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/keys", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, keysPage)
	})
	mux.HandleFunc("/data", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "loaded")
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	open := func(result any, step string, clicks ...string) error {
		return OpenState(context.Background(), b, StateOpen{URL: server.URL + "/keys", Width: 800, Height: 600,
			Clicks: clicks, Step: step, SettleLimit: 5 * time.Second}, result)
	}

	t.Run("keys, typing and clicks run in list order", func(t *testing.T) {
		var log []string
		err := open(&log, `async page => page.locator('li').allTextContents()`,
			"press:f", "#focus", "type:hi", "press:Meta+e")
		want := []string{"f", "clicked", "box=h", "box=hi", "Meta+e"}
		if err != nil || !slices.Equal(log, want) {
			t.Errorf("log = %q, %v, want %q", log, err, want)
		}
	})

	t.Run("fail: fails a request of the first load", func(t *testing.T) {
		var loaded string
		err := open(&loaded, `async page => page.locator('p').textContent()`, "#focus", "fail:/data")
		if err != nil || loaded != "failed" {
			t.Errorf("request = %q, %v, want failed", loaded, err)
		}
	})

	t.Run("an unknown key is a click failure", func(t *testing.T) {
		err := open(nil, "async page => true", "press:Nope")
		var failure *StateFailure
		if !errors.As(err, &failure) || failure.Kind != "click" || failure.Click != "press:Nope" ||
			!strings.Contains(failure.Message, "Unknown key") {
			t.Errorf("error = %v, want an unknown key failure of press:Nope", err)
		}
	})
}

func TestShipGateOpenState(t *testing.T) {
	b := openShipGateBrowser(t)
	server := stateServer(t)
	open := func(t *testing.T, s StateOpen, result any) error {
		t.Helper()
		if s.Width == 0 {
			s.Width, s.Height = 800, 600
		}
		if s.Step == "" {
			s.Step = "async page => true"
		}
		return OpenState(context.Background(), b, s, result)
	}

	t.Run("click list opens the panel", func(t *testing.T) {
		var items int
		err := open(t, StateOpen{URL: server.URL + "/panel", Clicks: []string{"#open"}, Step: countItems}, &items)
		if err != nil || items != 3 {
			t.Errorf("items = %d, %v, want 3", items, err)
		}
	})

	t.Run("a held request leaves the page loading", func(t *testing.T) {
		items := -1
		err := open(t, StateOpen{URL: server.URL + "/panel", Clicks: []string{"hold:/list", "#open"},
			SettleLimit: 5 * time.Second, Step: countItems}, &items)
		if err != nil || items != 0 {
			t.Errorf("items = %d, %v, want 0", items, err)
		}
	})

	t.Run("an answered request gets the entry's JSON", func(t *testing.T) {
		var items int
		err := open(t, StateOpen{URL: server.URL + "/panel", Clicks: []string{`answer:/list ["only"]`, "#open"},
			Step: countItems}, &items)
		if err != nil || items != 1 {
			t.Errorf("items = %d, %v, want 1", items, err)
		}
	})

	t.Run("failures are named", func(t *testing.T) {
		for _, c := range []struct {
			name  string
			state StateOpen
			kind  string
			want  string
		}{
			{"missing click target", StateOpen{URL: server.URL + "/panel", Clicks: []string{"#nowhere"}}, "click", "#nowhere"},
			{"request that never ends", StateOpen{URL: server.URL + "/stuck", SettleLimit: 2 * time.Second}, "settle", server.URL + "/hang"},
		} {
			t.Run(c.name, func(t *testing.T) {
				err := open(t, c.state, nil)
				var failure *StateFailure
				if !errors.As(err, &failure) || failure.Kind != c.kind || !strings.Contains(err.Error(), c.want) {
					t.Errorf("error = %v, want a %s failure naming %s", err, c.kind, c.want)
				}
			})
		}
	})

	// The states of one run share the caller's browser.
	t.Run("an alert leaves the other states their results", func(t *testing.T) {
		measure := func() {
			t.Helper()
			var items int
			err := open(t, StateOpen{URL: server.URL + "/panel", Clicks: []string{"#open"}, Step: countItems}, &items)
			if err != nil || items != 3 {
				t.Errorf("items = %d, %v, want 3", items, err)
			}
		}
		measure()
		if err := open(t, StateOpen{URL: server.URL + "/alert", Clicks: []string{"#open"}, SettleLimit: 5 * time.Second}, nil); err != nil {
			t.Errorf("the alert state: %v", err)
		}
		measure()
		var alive string
		if err := b.RunCode(`async page => page.url()`, &alive); err != nil || alive != "about:blank" {
			t.Errorf("the caller's page = %q, %v, want about:blank", alive, err)
		}
	})

	t.Run("event streams and endless animations do not block", func(t *testing.T) {
		for _, path := range []string{"/streams", "/spin", "/mock"} {
			if err := open(t, StateOpen{URL: server.URL + path, SettleLimit: 5 * time.Second}, nil); err != nil {
				t.Errorf("%s: %v", path, err)
			}
		}
	})

	t.Run("touch follows the width", func(t *testing.T) {
		for width, want := range map[int]bool{744: true, 745: false} {
			var got bool
			err := open(t, StateOpen{URL: server.URL + "/spin", Width: width, Height: 600,
				Step: `async page => page.evaluate(() => matchMedia('(hover: none)').matches)`}, &got)
			if err != nil || got != want {
				t.Errorf("width %d: (hover: none) = %v, %v, want %v", width, got, err, want)
			}
		}
	})

	t.Run("signs in the new context and leaves the session page alone", func(t *testing.T) {
		var got struct{ Cookie, SessionPage string }
		err := open(t, StateOpen{
			URL:    server.URL + "/spin",
			SignIn: fmt.Sprintf(`async page => page.context().addCookies([{ name: 'login', value: 'yes', url: %q }])`, server.URL),
			Step: `async page => ({
				cookie: await page.evaluate(() => document.cookie),
				sessionPage: page.context().browser().contexts()[0].pages()[0].url(),
			})`,
		}, &got)
		if err != nil || got.Cookie != "login=yes" || got.SessionPage != "about:blank" {
			t.Errorf("got %+v, %v, want the cookie and about:blank", got, err)
		}
	})

	t.Run("stopping ends a run in flight", func(t *testing.T) {
		ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		err := OpenState(ctx, b, StateOpen{URL: server.URL + "/stuck", Width: 800, Height: 600,
			Step: "async page => true", SettleLimit: time.Minute}, nil)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("error = %v, want the deadline", err)
		}
	})
}

// The fixture serves HTTPS with its own certificate.
func TestShipGate_SelfSignedCertificate(t *testing.T) {
	b := openShipGateBrowser(t)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<p>ok</p>"))
	}))
	t.Cleanup(server.Close)

	var text string
	err := OpenState(context.Background(), b, StateOpen{URL: server.URL, Width: 800, Height: 600,
		Step: "async page => page.locator('p').textContent()"}, &text)
	if err != nil || text != "ok" {
		t.Errorf("text = %q, %v, want ok", text, err)
	}
}

// TestShipGate_LateData is the defect pair of a list that arrives late.
func TestShipGate_LateData(t *testing.T) {
	b := openShipGateBrowser(t)
	server := stateServer(t)
	delays := []int{50, 2000}

	// Today's rule, measured in the same call: playwright-cli waits for a
	// click's requests once a run-code call ends, which would hide the gap.
	todays := func(delay int) (items int) {
		code := fmt.Sprintf(`async page => {
			await page.goto('%s/panel?delay=%d');
			await page.locator('#open').click();
			await (%s)(page);
			return page.locator('li').count();
		}`, server.URL, delay, settleScript)
		if err := b.RunCode(code, &items); err != nil {
			t.Fatal(err)
		}
		return items
	}
	if fast, slow := todays(delays[0]), todays(delays[1]); fast == slow {
		t.Errorf("today's rule measured %d items both times, want the pair to differ", fast)
	}

	for _, delay := range delays {
		var items int
		err := OpenState(context.Background(), b, StateOpen{URL: fmt.Sprintf("%s/panel?delay=%d", server.URL, delay),
			Width: 800, Height: 600, Clicks: []string{"#open"}, Step: countItems}, &items)
		if err != nil || items != 3 {
			t.Errorf("delay %dms: items = %d, %v, want 3", delay, items, err)
		}
	}
}
