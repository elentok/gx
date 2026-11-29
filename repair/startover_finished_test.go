package repair_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/repair"
	"github.com/elentok/gx/server/wire"
)

func TestStartOver_FinishedOneOffIsRefusedEvenWithForce(t *testing.T) {
	for _, status := range []string{"done", "cancelled"} {
		for _, force := range []bool{false, true} {
			in, d, runner, label := startOverFixture(t, agentrunner.StateIdle)
			// The same ticket, moved into the one-offs epic.
			oneOffs := filepath.Join(filepath.Dir(in.EpicPath), "one-offs")
			if err := os.Rename(in.EpicPath, oneOffs); err != nil {
				t.Fatal(err)
			}
			in.EpicPath, in.Force = oneOffs, force
			path := filepath.Join(oneOffs, "issues", "01-first.md")
			original := "---\nid: \"01\"\nstatus: " + status + "\ntype: prompt\n---\n\n# 01 — first\n"
			if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
				t.Fatal(err)
			}

			_, err := repair.StartOver(in, d)
			var refusal *repair.RefusalError
			if !errors.As(err, &refusal) || refusal.Reason != wire.ReasonTicketDone {
				t.Errorf("%s force=%v: err = %v, want %s refusal", status, force, err, wire.ReasonTicketDone)
			}
			if _, ok, _ := runner.Find(label); !ok {
				t.Errorf("%s force=%v: the agent was stopped", status, force)
			}
			if raw, _ := os.ReadFile(path); string(raw) != original {
				t.Errorf("%s force=%v: ticket changed:\n%s", status, force, raw)
			}
		}
	}
}

func TestStartOver_DoneEpicTicketStillStartsOverWithForce(t *testing.T) {
	in, d, _, _ := startOverFixture(t, agentrunner.StateIdle)
	path := filepath.Join(in.EpicPath, "issues", "01-first.md")
	if err := os.WriteFile(path, []byte("---\nid: \"01\"\nstatus: done\ntype: implement\n---\n\n# 01 — first\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	in.Force = true
	if _, err := repair.StartOver(in, d); err != nil {
		t.Fatalf("StartOver: %v", err)
	}
}
