package fixturetest

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) { os.Exit(Run(m, nil)) }

// Large: starts a fixture server.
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
	want := ""
	for _, tk := range r.Snapshot(t).Tickets {
		if tk.Address == addr {
			want = tk.Status
		}
	}
	if want == "" || r.TicketStatus(t, addr) != want {
		t.Errorf("TicketStatus = %q, snapshot status = %q", r.TicketStatus(t, addr), want)
	}
	if got := r.TicketStatus(t, "demo:nope/99"); got != "" {
		t.Errorf("unknown address status = %q, want empty", got)
	}
	r.Stop(t)
}

// Large: starts a fixture server.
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
