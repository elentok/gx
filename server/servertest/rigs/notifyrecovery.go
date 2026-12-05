package rigs

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/notify"
	"github.com/elentok/gx/recovery"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/schema"
)

// StartNotifyRecovery starts a server with a fake chat and one rule entry
// whose remedy is remedy; it returns the server and the chat bodies sent so far.
func StartNotifyRecovery(t *testing.T, hold time.Duration, remedy recovery.Remedy) (*servertest.Harness, func() []string) {
	t.Helper()
	return StartNotifyRecoveryWith(t, hold, recovery.Entry{
		ID: "TEST", Type: events.Paused, Kind: events.IterationError,
		Executor: recovery.ExecutorRule, Authority: recovery.AuthorityLow, Enabled: true, Remedy: remedy,
	})
}

// StartNotifyRecoveryWith is StartNotifyRecovery with the whole rule entry and
// extra config options.
func StartNotifyRecoveryWith(t *testing.T, hold time.Duration, entry recovery.Entry, opts ...func(*server.Config)) (*servertest.Harness, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var bodies []string
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, string(b))
		mu.Unlock()
	}))
	t.Cleanup(hook.Close)
	store, repo := t.TempDir(), testutil.TempRepo(t)
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.SetProjectRepo(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store, func(c *server.Config) {
		c.Recovery = recovery.Catalog{Enabled: true, Entries: []recovery.Entry{entry}}
		c.RecoverySettings.NotifyHold = hold
		c.Chat = notify.ServerChatConfig{SlackWebhookURL: hook.URL, GateStatePath: filepath.Join(t.TempDir(), "gate.json"), FlushInterval: servertest.FlushInterval}
		for _, opt := range opts {
			opt(c)
		}
	})
	return h, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), bodies...)
	}
}

// ResumeTicket moves ticket 01 on the way a remedy's relaunch would.
func ResumeTicket(t *testing.T, h *servertest.Harness) {
	t.Helper()
	path := filepath.Join(h.TicketStore, "proj", "epic-a", "issues", "01-first.md")
	if err := schema.UpdateTicket(path, func(tk *schema.Ticket) { tk.Status = schema.StatusClaimed }); err != nil {
		t.Error(err)
	}
}
