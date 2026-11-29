package ticketwrite_test

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
)

// relaunchRoute posts to the relaunch route, which apiclient never calls.
func relaunchRoute(ctx context.Context, t *testing.T, h *servertest.Harness, address string) (wire.QueueResult, error) {
	t.Helper()
	hc := &http.Client{Transport: &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", server.SocketPath(h.StateDir))
		},
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://gx/v1/tickets/relaunch", strings.NewReader(`{"address":"`+address+`"}`))
	if err != nil {
		return wire.QueueResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		return wire.QueueResult{}, err
	}
	defer resp.Body.Close()
	var res wire.QueueResult
	return res, json.NewDecoder(resp.Body).Decode(&res)
}

func TestCancelledFinishedOneOff_PauseRetryAndRelaunchAreRefused(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicketWith(t, store, "proj", "one-offs", "01", "over", servertest.TicketOpts{Type: "prompt", Status: "cancelled"})
	servertest.SetProjectRepo(t, store, "proj", testutil.TempRepo(t))
	// A file where the archive epic goes makes the sweep's move fail, so the ticket stays.
	testutil.WriteFile(t, filepath.Join(store, "proj"), "one-offs-archived", "")
	h := servertest.StartWithStore(t, store)
	path := filepath.Join(store, "proj", "one-offs", "issues", "01-over.md")
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	const addr = "proj:one-offs/01"

	for name, verb := range map[string]func() (wire.QueueResult, error){
		"pause":    func() (wire.QueueResult, error) { return h.Client.Tickets.Pause(ctx, addr, "why") },
		"retry":    func() (wire.QueueResult, error) { return h.Client.Tickets.Retry(ctx, addr, false) },
		"relaunch": func() (wire.QueueResult, error) { return relaunchRoute(ctx, t, h, addr) },
	} {
		res, err := verb()
		if err != nil || !res.Refused || res.Reason != wire.ReasonTicketDone {
			t.Errorf("%s = %+v, %v; want %s refusal", name, res, err, wire.ReasonTicketDone)
		}
		if got, _ := os.ReadFile(path); string(got) != string(original) {
			t.Errorf("%s changed the ticket:\n%s", name, got)
		}
	}
}
