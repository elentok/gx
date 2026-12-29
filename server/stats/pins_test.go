package stats_test

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
)

// pinsRig is a web server and what a signed-in browser needs to write pins.
type pinsRig struct {
	h    *servertest.Harness
	base string
	// cookie is signed in once: a second setup is refused after a restart.
	cookie *http.Cookie
}

func startPins(t *testing.T) *pinsRig {
	t.Helper()
	h, url := servertest.StartWeb(t)
	base := servertest.WebBase(url)
	return &pinsRig{h: h, base: base, cookie: servertest.Login(t, h.StateDir, base)}
}

func (p *pinsRig) post(t *testing.T, body string) (int, string) {
	t.Helper()
	return servertest.WebPostJSON(t, p.base+"/v1/stats/pins", body, p.cookie, "", servertest.JSONPost(p.base))
}

func (p *pinsRig) set(t *testing.T, body string) {
	t.Helper()
	if code, out := p.post(t, body); code != http.StatusOK {
		t.Fatalf("POST %s = %d %q, want 200", body, code, out)
	}
}

func (p *pinsRig) want(t *testing.T, want ...string) {
	t.Helper()
	got, err := p.h.Client.Reads.StatsPins(context.Background())
	if err != nil {
		t.Fatalf("read pins: %v", err)
	}
	if got.IDs == nil || !slices.Equal(got.IDs, want) {
		t.Errorf("pins = %#v, want %q", got.IDs, want)
	}
}

func TestStatsPins_OrderRepeatsUnpinAndRestart(t *testing.T) {
	t.Parallel()
	p := startPins(t)
	p.want(t)

	p.set(t, `{"id":"c","pinned":true}`)
	p.set(t, `{"id":"a","pinned":true}`)
	p.set(t, `{"id":"b","pinned":true}`)
	p.want(t, "c", "a", "b")

	p.set(t, `{"id":"c","pinned":true}`)
	p.set(t, `{"id":"never","pinned":false}`)
	p.want(t, "c", "a", "b")

	code, out := p.post(t, `{"id":"a","pinned":false}`)
	if want := `{"ids":["c","b"]}`; code != http.StatusOK || strings.TrimSpace(out) != want {
		t.Errorf("unpin a = %d %q, want 200 %s", code, out, want)
	}
	p.set(t, `{"id":"a","pinned":false}`)
	p.want(t, "c", "b")

	p.h.Restart(t)
	hs, err := p.h.Client.Handshake(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	p.base = servertest.WebBase(hs.WebURL)
	// The cookie name carries the listener's port.
	name := p.cookie.Name[:strings.LastIndex(p.cookie.Name, "_")+1]
	p.cookie = &http.Cookie{Name: name + p.base[strings.LastIndex(p.base, ":")+1:], Value: p.cookie.Value}
	p.want(t, "c", "b")
	p.set(t, `{"id":"d","pinned":true}`)
	p.want(t, "c", "b", "d")
}

// Large: two web pin writes could lose one; a direct test of Pins would also see that, so this only adds the web route.
func TestStatsPins_ConcurrentWritesBothStick(t *testing.T) {
	t.Parallel()
	p := startPins(t)
	ids := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Go(func() {
			if code, out := p.post(t, `{"id":"`+id+`","pinned":true}`); code != http.StatusOK {
				t.Errorf("pin %s = %d %q, want 200", id, code, out)
			}
		})
	}
	wg.Wait()
	got, err := p.h.Client.Reads.StatsPins(context.Background())
	if err != nil {
		t.Fatalf("read pins: %v", err)
	}
	slices.Sort(got.IDs)
	if !slices.Equal(got.IDs, ids) {
		t.Errorf("pins = %q, want all of %q", got.IDs, ids)
	}
}

func TestStatsPins_BadWriteIs400(t *testing.T) {
	t.Parallel()
	p := startPins(t)
	for _, body := range []string{`{"id":"","pinned":true}`, `{"pinned":true}`, `nope`} {
		if code, out := p.post(t, body); code != http.StatusBadRequest {
			t.Errorf("POST %s = %d %q, want 400", body, code, out)
		}
	}
	p.want(t)
}

func TestStatsPins_FailedSaveIs500AndKeepsTheList(t *testing.T) {
	t.Parallel()
	p := startPins(t)
	p.set(t, `{"id":"a","pinned":true}`)
	// A directory where the file belongs makes the rename fail.
	path := filepath.Join(p.h.StateDir, "stats-pins.json")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{`{"id":"b","pinned":true}`, `{"id":"a","pinned":false}`} {
		if code, out := p.post(t, body); code != http.StatusInternalServerError {
			t.Errorf("POST %s = %d %q, want 500", body, code, out)
		}
	}
	p.want(t, "a")
}

func TestStatsPins_WriteNeedsTheWebLoginAndIsNotOnTheSocket(t *testing.T) {
	t.Parallel()
	p := startPins(t)
	body := `{"id":"a","pinned":true}`
	if code, _ := servertest.WebPostJSON(t, p.base+"/v1/stats/pins", body, nil, "", servertest.JSONPost(p.base)); code != http.StatusUnauthorized {
		t.Errorf("POST without cookie = %d, want 401", code)
	}
	socket := &http.Client{Transport: &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", server.SocketPath(p.h.StateDir))
		},
	}}
	resp, err := socket.Post("http://gx/v1/stats/pins", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("POST on the socket = %d, want 405", resp.StatusCode)
	}
	p.want(t)
}
