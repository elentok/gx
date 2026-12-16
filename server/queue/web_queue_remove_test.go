package queue_test

import (
	"net/http"
	"testing"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
)

func TestWeb_QueueRemoveEpicAddress(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	h := servertest.StartWithStore(t, store, func(c *server.Config) { c.WebAddr = "127.0.0.1:0" })
	hs, err := h.Client.Handshake(t.Context())
	if err != nil || hs.WebURL == "" {
		t.Fatalf("handshake web_url = %q (err %v)", hs.WebURL, err)
	}
	base := hs.WebURL
	cookie := servertest.Login(t, h.StateDir, base)
	if res, err := h.Client.Queue.Add(t.Context(), "proj:epic-a", ""); err != nil || res.Refused {
		t.Fatalf("add = %+v, %v", res, err)
	}
	remove := func(body string, cookie *http.Cookie) (int, string) {
		return servertest.WebPostJSON(t, base+"/v1/queue/remove", body, cookie, "", servertest.JSONPost(base))
	}

	if code, _ := remove(`{"address":"proj:epic-a","state":"1"}`, nil); code != http.StatusUnauthorized {
		t.Errorf("without cookie = %d, want 401", code)
	}
	if code, body := remove(`{"address":"proj:epic-a"}`, cookie); code != http.StatusOK || servertest.ReasonOf(t, body) == "" {
		t.Errorf("without token = %d %s, want a refusal", code, body)
	}
	if got := rigs.QueueAddresses(t, h); len(got) != 1 {
		t.Fatalf("queue = %v, want the epic still queued", got)
	}
	if code, body := remove(`{"address":"proj:epic-a","state":"1"}`, cookie); code != http.StatusOK || servertest.ReasonOf(t, body) != "" {
		t.Fatalf("remove = %d %s, want accepted", code, body)
	}
	if got := rigs.QueueAddresses(t, h); len(got) != 0 {
		t.Errorf("queue = %v, want empty", got)
	}
}
