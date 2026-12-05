package promotetest

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/chatdrafts"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
)

func assertDetail(t *testing.T, h *servertest.Harness, base string, initiative bool, session string) {
	t.Helper()
	code, d, body := rigs.GetEpicDetail(t, h, base, "proj:idea")
	if code != 200 || d.NamesInitiative != initiative || d.PromoteSession != session {
		t.Errorf("detail = %d %s, want initiative %v and session %q", code, body, initiative, session)
	}
}

// startWithEpic is a server whose only epic of interest, proj:idea, has the
// given kind and no session.
func startWithEpic(t *testing.T, kind, harnessName string, opts ...func(*server.Config)) (*servertest.Harness, string) {
	t.Helper()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "plain", "01", "first", "")
	dir := filepath.Join(store, "proj", "idea")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "ticket.md"), "---\nkind: "+kind+"\n---\n")
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", testutil.TempRepo(t))
	opts = append(opts, servertest.WithTestHolder(), servertest.WithChatHarness(harnessName),
		servertest.WithDefaultHarness(harnessName), func(c *server.Config) { c.WebAddr = "127.0.0.1:0" })
	h := servertest.StartWithStore(t, store, opts...)
	hs, err := h.Client.Handshake(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return h, hs.WebURL
}

func TestDetailNamesTheInitiativeOnceThePromoteEnds(t *testing.T) {
	hooks := t.TempDir()
	f := startPromoteWith(t, "idea", nil, func(c *server.Config) { c.ForkHookDir = hooks })
	assertDetail(t, f.H, f.Base, false, "")

	disarm := armHook(t, hooks, chatdrafts.HookPromoteHoldStart)
	var res wire.SessionResult
	done := make(chan struct{})
	go func() {
		defer close(done)
		var err error
		if res, err = f.promote(t, "proj:idea", "what we found"); err != nil || res.Session == nil {
			t.Errorf("promote = %+v, %v, want a started session", res, err)
		}
	}()
	servertest.WaitFor(t, 10*time.Second, "the Initiative", func() bool { return f.initiative() != "" })
	f.H.Server.Rescan()
	assertDetail(t, f.H, f.Base, false, "")

	events := rigs.EventStream(t, f.H)
	disarm()
	<-done
	if res.Session == nil {
		t.FailNow()
	}
	assertDetail(t, f.H, f.Base, true, res.Session.ID)
	timeout := time.After(10 * time.Second)
	for {
		select {
		case e := <-events:
			if e.Type == wire.EventTicketChanged && e.Address == "proj:idea" {
				return
			}
		case <-timeout:
			t.Fatal("no ticket-changed event for proj:idea after the promote ended")
		}
	}
}

func TestDetailAfterAFailedStartNamesNoSession(t *testing.T) {
	h, base := startWithEpic(t, "map", "no-such-harness")
	res, err := h.Client.Sessions.PromoteDesign(t.Context(), ops.DesignPromoteRequest{Epic: "proj:idea", Findings: "what we found"})
	if err != nil || !res.EpicCreated || res.StartError == "" {
		t.Fatalf("promote = %+v, %v, want a failed start", res, err)
	}
	assertDetail(t, h, base, true, "")
}

func TestDetailOfAnInitiativeNoPromoteMade(t *testing.T) {
	h, base := startWithEpic(t, "initiative", "no-such-harness")
	assertDetail(t, h, base, true, "")
}
