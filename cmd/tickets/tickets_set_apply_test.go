package tickets

import (
	"bytes"
	"testing"

	"github.com/elentok/gx/tickets/schema"
)

func TestApplySetFlags_AgentOpen(t *testing.T) {
	t.Parallel()
	apply := func(t *testing.T, status schema.Status, agentOpen bool, args ...string) (setOutcome, *schema.Ticket) {
		t.Helper()
		var out bytes.Buffer
		c := newTicketsSetCmd(testDeps(t, &out, &out, nil))
		if err := c.ParseFlags(args); err != nil {
			t.Fatal(err)
		}
		tk := &schema.Ticket{Status: status}
		return applySetFlags(c, tk, agentOpen), tk
	}

	t.Run("claimed keeps its status", func(t *testing.T) {
		t.Parallel()
		got, tk := apply(t, schema.StatusClaimed, true, "--status=open")
		if tk.Status != schema.StatusClaimed || !got.statusKept || got.opened {
			t.Errorf("status=%s kept=%v opened=%v, want claimed kept not opened", tk.Status, got.statusKept, got.opened)
		}
		if got.changed == nil || len(got.changed) != 0 {
			t.Errorf("changed = %#v, want empty non-nil", got.changed)
		}
	})
	t.Run("draft opens", func(t *testing.T) {
		t.Parallel()
		got, tk := apply(t, schema.StatusDraft, true, "--status=open")
		if tk.Status != schema.StatusOpen || got.statusKept || !got.opened {
			t.Errorf("status=%s kept=%v opened=%v, want open not kept opened", tk.Status, got.statusKept, got.opened)
		}
	})
	t.Run("no flags leaves changed nil", func(t *testing.T) {
		t.Parallel()
		got, _ := apply(t, schema.StatusOpen, false)
		if got.changed != nil || got.statusKept || got.opened {
			t.Errorf("outcome = %#v, want zero", got)
		}
	})
}
