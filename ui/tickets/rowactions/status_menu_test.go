package rowactions

import (
	"os"
	"testing"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/ui/notify"
	"github.com/elentok/gx/ui/tickets/internal/tickettest"
)

func TestStatusChangeCmd_RefusesOnlyAPausedJudge(t *testing.T) {
	t.Parallel()
	for typ, refused := range map[string]bool{"judge": true, "implement": false} {
		t.Run(typ, func(t *testing.T) {
			t.Parallel()
			store := t.TempDir()
			raw := "---\nid: \"01\"\nstatus: paused\npause_reason: manual\ntype: " + typ + "\n---\n\nBody.\n"
			file := tickettest.WriteStoreTicket(t, store, "01-a.md", raw)

			msg := statusChangeCmd(nil, store, tickets.Epic{}, tickets.Ticket{Path: "gx:alpha/01"}, schema.StatusOpen)()
			if !refused {
				if msg != (StatusChangedMsg{}) {
					t.Fatalf("Set open = %#v, want the status written", msg)
				}
				return
			}
			toast, ok := msg.(notify.NotifyMsg)
			if want := "gx:alpha/01 is a paused judge; use retry"; !ok || toast.Message != want {
				t.Fatalf("Set open = %#v, want toast %q", msg, want)
			}
			if got, err := os.ReadFile(file); err != nil || string(got) != raw {
				t.Errorf("ticket changed (%v):\n%s", err, got)
			}
		})
	}
}
