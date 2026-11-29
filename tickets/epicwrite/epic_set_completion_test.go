package epicwrite

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/tickettest"
)

var (
	writeFile                       = tickettest.WriteFile
	requireWaitsForProjectMigration = tickettest.RequireWaitsForProjectMigration
	storeProjectWithEpic            = tickettest.StoreProjectWithEpic
)

func writeEpic(t *testing.T, root, name, fm, body string) string {
	t.Helper()
	path := filepath.Join(root, name, "ticket.md")
	writeFile(t, path, "---\n"+fm+"---\n\n"+body)
	return path
}

func TestUpdateEpicFields_CompletedAtWritesWithOtherFieldsAndKeepsFirst(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	path := writeEpic(t, t.TempDir(), "m", "kind: map\nstatus: open\n", "# m\n")
	first := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	draft := "draft"

	if err := UpdateEpicFields(path, EpicUpdate{Status: &draft, CompletedAt: &first}); err != nil {
		t.Fatal(err)
	}
	if err := UpdateEpicFields(path, EpicUpdate{CompletedAt: &[]time.Time{first.AddDate(1, 0, 0)}[0]}); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)
	for _, want := range []string{"status: draft", "completed_at: 2026-01-02T03:04:05Z"} {
		if !strings.Contains(got, want) {
			t.Errorf("ticket.md missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "2027") {
		t.Errorf("second completion overwrote the first:\n%s", got)
	}
}

func TestUpdateEpicFields_DesignStepChecksTheKindTheCallLeavesBehind(t *testing.T) {
	step := string(tickets.DesignSteps[0])
	mapKind, loopKind := tickets.KindMap, "loop"

	loop := writeEpic(t, t.TempDir(), "l", "kind: loop\nstatus: open\n", "# l\n")
	if err := UpdateEpicFields(loop, EpicUpdate{Kind: &mapKind, DesignStep: &step}); err != nil {
		t.Errorf("loop epic turned into a map in the same call: %v", err)
	}

	m := writeEpic(t, t.TempDir(), "m", "kind: map\nstatus: open\n", "# m\n")
	before, _ := os.ReadFile(m)
	if err := UpdateEpicFields(m, EpicUpdate{Kind: &loopKind, DesignStep: &step}); err == nil {
		t.Error("want an error for a map epic turned into a loop in the same call")
	}
	if after, _ := os.ReadFile(m); string(after) != string(before) {
		t.Errorf("a refused update changed the file:\n%s", after)
	}
}

func TestSetEpicSection_WaitsForProjectMigration(t *testing.T) {
	requireWaitsForProjectMigration(t, func(t *testing.T, root string) (string, func() error) {
		project, epic := storeProjectWithEpic(t, root, "status: open\n")
		return project, func() error {
			return SetEpicSection(filepath.Join(epic, "ticket.md"), "## Note", "x")
		}
	})
}

func TestUpdateEpicFields_CompletedAtRefusesLoopEpicBeforeWriting(t *testing.T) {
	path := writeEpic(t, t.TempDir(), "l", "kind: loop\nstatus: open\n", "# l\n")
	before, _ := os.ReadFile(path)
	at := time.Now().UTC()
	draft := "draft"

	if err := UpdateEpicFields(path, EpicUpdate{Status: &draft, CompletedAt: &at}); err == nil {
		t.Fatal("want an error for a loop epic")
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Errorf("a refused update changed the file:\n%s", after)
	}
}
