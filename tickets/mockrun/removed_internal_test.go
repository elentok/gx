package mockrun

import (
	"path/filepath"
	"testing"

	"github.com/elentok/gx/mockapprovals"
	"github.com/elentok/gx/tickets/mockreview"
)

// A repair reaches MayDrop only after a real capture, so this asks the check
// itself.
func TestRemovedParts_AKeptMissingPartIsTheRemovalAnswer(t *testing.T) {
	t.Parallel()
	epic := t.TempDir()
	mock := filepath.Join(epic, "mocks", "01.html")
	screen := mockreview.Screen{File: mock, State: "down", Width: "390"}
	err := mockreview.Update(epic, func(d *mockreview.Data) error {
		d.Approvals = []mockreview.Approval{
			{Screen: screen, Part: "strip", Property: "part", MockValue: "present", BuiltValue: "absent"},
			{Screen: screen, Part: "pill", Property: "color", MockValue: "red", BuiltValue: "blue"},
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	o := RepairOptions{Options: Options{TicketPath: filepath.Join(epic, "issues", "01-a.md")}, State: "down"}

	removals, err := mockapprovals.LoadEpicRemovals(epic)
	if err != nil {
		t.Fatal(err)
	}

	removed := o.removedParts(removals, mock)

	if !removed("strip") || removed("pill") {
		t.Errorf("removed strip = %v, pill = %v; want only strip", removed("strip"), removed("pill"))
	}
}
