package repair_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/repair"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
)

func TestFindEpicTicket_AgedOutOneOffIsRefused(t *testing.T) {
	for _, liveEpic := range []bool{true, false} {
		project := filepath.Join(t.TempDir(), "proj")
		epic := filepath.Join(project, tickets.OneOffsEpic)
		if liveEpic {
			if err := os.MkdirAll(filepath.Join(epic, "issues"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		aged := tickets.AgedOutPath(project, time.Date(2020, 1, 15, 0, 0, 0, 0, time.UTC), tickets.OneOffsEpic, "01-x.md")
		testutil.WriteFile(t, filepath.Dir(aged), filepath.Base(aged), "---\nid: \"01\"\nstatus: done\ntype: implement\n---\n\n# x\n")

		_, _, err := repair.FindEpicTicket(epic, "01")
		refusal, ok := errors.AsType[*repair.RefusalError](err)
		if !ok || refusal.Reason != wire.ReasonOneOffFinished {
			t.Errorf("live epic %v: err = %v, want %s refusal", liveEpic, err, wire.ReasonOneOffFinished)
		}
		if _, _, err := repair.FindEpicTicket(epic, "02"); err == nil || errors.As(err, &refusal) {
			t.Errorf("live epic %v: unknown ticket err = %v, want a plain not-found", liveEpic, err)
		}
	}
}
