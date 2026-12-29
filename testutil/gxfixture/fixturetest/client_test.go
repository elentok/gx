package fixturetest

import (
	"encoding/json"
	"net"
	"net/http"
	"os"
	"sync/atomic"
	"testing"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
)

func TestMain(m *testing.M) { os.Exit(Run(m, nil)) }

func TestTrySnapshot_ReturnsAnErrorWithNoListener(t *testing.T) {
	r := &Running{StateDir: testutil.ShortDir(t)}
	if _, err := r.TrySnapshot(); err == nil {
		t.Error("want the dial error")
	}
}

func TestWaitStatus_SurvivesARefusedSocket(t *testing.T) {
	const addr = "demo:epic/01"
	r := &Running{StateDir: testutil.ShortDir(t)}
	l, err := net.Listen("unix", server.SocketPath(r.StateDir))
	if err != nil {
		t.Fatal(err)
	}
	var reads atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/snapshot", func(w http.ResponseWriter, _ *http.Request) {
		// Dropping the first read stands in for a server that is not up yet,
		// with no timing in the test.
		if reads.Add(1) == 1 {
			panic(http.ErrAbortHandler)
		}
		_ = json.NewEncoder(w).Encode(wire.Snapshot{Tickets: []wire.TicketInfo{{Address: addr, Status: "claimed"}}})
	})
	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(l) }()
	t.Cleanup(func() { _ = srv.Close() })
	r.WaitStatus(t, addr, "claimed")
}

// Large: the client reads that flows rely on could disagree with the server's snapshot; only a live server answers both.
func TestClient_ReadsMatchTheSnapshot(t *testing.T) {
	r := Start(t, "permission")
	const addr = "demo:permission-epic/01"
	d := r.WaitPermission(t, addr)
	if d.Permission == nil || d.Permission.RequestID == "" {
		t.Errorf("permission = %+v, want an approvable card", d.Permission)
	}
	if got := r.Detail(t, addr).Permission; got == nil || got.RequestID != d.Permission.RequestID {
		t.Errorf("detail permission = %+v, want request %s", got, d.Permission.RequestID)
	}
	// The card comes from the live agent, so it can show before the ticket
	// leaves "claimed"; reads taken across that change would disagree.
	asked := tickets.StatusPausedAnswer.Word()
	r.WaitStatus(t, addr, asked)
	served := ""
	for _, tk := range r.Snapshot(t).Tickets {
		if tk.Address == addr {
			served = tk.Status
		}
	}
	if got := r.TicketStatus(t, addr); got != asked || served != asked {
		t.Errorf("TicketStatus = %q, snapshot status = %q, want both %q", got, served, asked)
	}
	if got := r.TicketStatus(t, "demo:nope/99"); got != "" {
		t.Errorf("unknown address status = %q, want empty", got)
	}
	r.Stop(t)
}

// Large: the client's stats and migrating reads could fail against the real routes; only a live server serves them.
func TestClient_StatsAndMigratingReadInProcess(t *testing.T) {
	r := Start(t, "permission")
	if got := len(r.Stats(t, 14, "").Days); got == 0 {
		t.Error("stats has no days")
	}
	if r.Migrating(t) {
		(&View{r: r}).WaitMigrated(t)
	}
	if r.Migrating(t) {
		t.Error("still migrating after WaitMigrated")
	}
	r.Stop(t)
}
