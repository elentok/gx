package mergeflows_test

import (
	"net/http"
	"testing"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
)

// The menus and buttons of a rebase hold no state token.
func TestWeb_EpicRebaseAcceptsARequestWithoutAState(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.SetProjectRepo(t, store, "proj", testutil.TempRepo(t))
	h := servertest.StartWithStore(t, store, func(c *server.Config) { c.WebAddr = "127.0.0.1:0" })
	hs, err := h.Client.Handshake(t.Context())
	if err != nil || hs.WebURL == "" {
		t.Fatalf("handshake web_url = %q (err %v)", hs.WebURL, err)
	}
	cookie := servertest.Login(t, h.StateDir, hs.WebURL)
	for _, route := range []string{"/v1/epics/rebase-preview", "/v1/epics/rebase", "/v1/epics/rebase-push-preview", "/v1/epics/rebase-push-again"} {
		code, body := servertest.WebPostJSON(t, hs.WebURL+route, `{"address":"proj:epic-a","state":""}`, cookie, "", servertest.JSONPost(hs.WebURL))
		if code != http.StatusOK || servertest.ReasonOf(t, body) == wire.ReasonStale {
			t.Errorf("%s with no state = %d %s, want no stale refusal", route, code, body)
		}
	}
}
