package mockreview_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	reviewdata "github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/schema"
)

func TestServer_AFixThatChangedBehaviourGetsOneVerify(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	write := func(id string, opts servertest.TicketOpts) {
		servertest.WriteTicketWith(t, store, "proj", "epic", id, "t", opts)
	}
	write("01", servertest.TicketOpts{Status: "done", Sections: checkSection})
	write("02", servertest.TicketOpts{Status: "done", Type: "verify"})
	write("03", servertest.TicketOpts{Status: "paused", Type: "mock-review"})
	for _, id := range []string{"04", "05", "06"} {
		write(id, servertest.TicketOpts{Status: "claimed"})
	}
	servertest.SetProjectRepo(t, store, "proj", testutil.TempRepo(t))
	epicDir := filepath.Join(store, "proj", "epic")
	if err := reviewdata.Update(epicDir, func(d *reviewdata.Data) error {
		d.FixTickets = []string{"04", "05", "06"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	report := func(id, changed string) {
		t.Helper()
		path := filepath.Join(epicDir, "issues", id+"-t.md")
		if err := schema.UpdateTicket(path, func(tk *schema.Ticket) { tk.BehaviourChanged = changed }); err != nil {
			t.Fatal(err)
		}
	}
	report("05", "no")

	h := servertest.StartWithStore(t, store, func(c *server.Config) { c.AddMockReviews = true })

	added := func() (out []tickets.Ticket) {
		for _, tk := range tickets.LoadEpicAt(epicDir).Tickets {
			if tk.IsVerify() && tk.Identifier != "02" {
				out = append(out, tk)
			}
		}
		return out
	}
	report("04", "yes")
	h.Server.Rescan()
	servertest.WaitFor(t, 20*time.Second, "the verify of fix 04", func() bool { return len(added()) == 1 })
	report("04", "yes")
	report("06", "yes")
	h.Server.Rescan()
	servertest.WaitFor(t, 20*time.Second, "the verify of fix 06", func() bool { return len(added()) == 2 })

	var blockers []string
	for _, tk := range added() {
		blockers = append(blockers, tk.BlockedBy...)
		raw, err := os.ReadFile(tk.Path)
		if err != nil {
			t.Fatal(err)
		}
		fix := tk.BlockedBy[0]
		for _, want := range []string{
			"Verify fix " + fix, "`epic/" + fix + ":`", "running gx",
			"Do not read the spec", "only the spec lines about the changed behaviour",
			"Judge the fix only", "`gx check --auto`",
		} {
			if !strings.Contains(string(raw), want) {
				t.Errorf("verify of %s lacks %q:\n%s", fix, want, raw)
			}
		}
	}
	slices.Sort(blockers)
	if !slices.Equal(blockers, []string{"04", "06"}) {
		t.Errorf("verify blockers = %v, want 04 and 06", blockers)
	}

	e := tickets.LoadEpicAt(epicDir)
	for _, tk := range e.Tickets {
		if tk.Type == "code-review" {
			t.Errorf("a code review was added: %s", tk.Path)
		}
		if !tk.IsMockReview() {
			continue
		}
		tk.Status = "open"
		for _, v := range added() {
			if !slices.Contains(e.UnresolvedBlockers(tk), v.Identifier) {
				t.Errorf("review blockers = %v, want %s among them", e.UnresolvedBlockers(tk), v.Identifier)
			}
		}
	}
}
