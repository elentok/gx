package servertest

import (
	"context"
	"net/http"
	"testing"
)

func TestWebDo_SurvivesRestart(t *testing.T) {
	h, base := StartWeb(t)
	WebDo(t, h, http.MethodGet, base+"/v1/epics")
	h.Restart(t)
	hs, _ := h.Client.Handshake(context.Background())
	if code, body := WebDo(t, h, http.MethodGet, hs.WebURL+"/v1/epics"); code != http.StatusOK {
		t.Fatalf("after restart: %d %s", code, body)
	}
}
