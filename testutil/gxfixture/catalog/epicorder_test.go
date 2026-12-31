package catalog

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
	"github.com/elentok/gx/testutil/gxfixture/questionseed"
	"github.com/elentok/gx/tickets"
)

// The servertest harness runs this test binary as its session holder;
// without the call the binary re-runs the suite in every child and forks
// without end.
func TestMain(m *testing.M) {
	servertest.RunSessionProcesses()
	// The Find text tests start fixtures, which need the built binaries.
	code := fixturetest.Run(m, nil)
	servertest.RemoveFakeCodex()
	os.Exit(code)
}

type orderWant struct {
	status, parent string
}

func TestEpicOrderScenario(t *testing.T) {
	t.Parallel()
	if !slices.Contains(Names(), "epic-order") {
		t.Fatal(`Names() lacks "epic-order"`)
	}
	sc := Scenarios["epic-order"]
	if len(sc.Queue) != 0 {
		t.Errorf("Queue = %v, want empty so the seeded statuses hold still", sc.Queue)
	}

	store := t.TempDir()
	for _, e := range sc.Epics {
		for _, tk := range e.Tickets {
			if err := servertest.WriteTicketFile(store, e.Project, e.Name, tk.ID, tk.Slug, tk.Opts); err != nil {
				t.Fatal(err)
			}
		}
	}
	// The seeder refuses an incomplete question, which stops the fixture.
	question, ok := sc.Questions[project+":order-mid-run-epic/07"]
	if !ok || question.Summary == "" {
		t.Errorf("07 lacks a seeded question summary")
	}
	paused := filepath.Join(store, project, "order-mid-run-epic", "issues", "07-pick-the-phone-layout.md")
	if err := questionseed.Seed(paused, question); err != nil {
		t.Errorf("seed the question of 07: %v", err)
	}
	loaded, err := tickets.Load(filepath.Join(store, project))
	if err != nil {
		t.Fatal(err)
	}
	epics := map[string]tickets.Epic{}
	for _, e := range loaded {
		epics[e.Name] = e
	}

	done, cancelled := orderWant{status: "done"}, orderWant{status: "cancelled"}
	open, blocked := orderWant{status: "open"}, orderWant{status: "blocked"}
	child := func(status, parent string) orderWant { return orderWant{status, parent} }
	for name, want := range map[string]map[string]orderWant{
		"order-mid-run-epic": {
			"01": done, "01a": child("done", "01"), "02": done, "03": done, "03a": child("done", "03"),
			"04": done, "05": cancelled, "06": done, "07": {status: "needs-answer"},
			"08":  {status: "waiting-for-children"},
			"08a": child("done", "08"), "08b": child("done", "08"), "08c": child("done", "08"),
			"08d": child("done", "08"), "08e": child("done", "08"), "08f": child("claimed", "08"),
			"09": {status: "claimed"}, "09a": child("blocked", "09"),
			"10": blocked, "11": open, "12": blocked, "13": blocked, "14": open,
			"15": {status: "draft"}, "16": blocked,
		},
		"order-finished-epic": {
			"01": done, "02": done, "03": done, "03a": child("done", "03"), "03b": child("done", "03"),
			"04": done, "05": done, "06": cancelled, "07": done,
		},
	} {
		epic := epics[name]
		if len(epic.Tickets) != len(want) {
			t.Errorf("%s has %d tickets, want %d", name, len(epic.Tickets), len(want))
		}
		for _, tk := range epic.Tickets {
			w := want[tk.Identifier]
			parent := ""
			if tk.Parent != nil {
				parent = *tk.Parent
			}
			if got := epic.RenderedStatus(tk).Word(); got != w.status || parent != w.parent {
				t.Errorf("%s/%s = %s with parent %q, want %s with parent %q", name, tk.Identifier, got, parent, w.status, w.parent)
			}
			checkOrderStamps(t, name, tk)
		}
	}

	mid := map[string]tickets.Ticket{}
	for _, tk := range epics["order-mid-run-epic"].Tickets {
		mid[tk.Identifier] = tk
	}
	var previous time.Time
	for _, id := range []string{"01", "02", "04", "03", "05", "06", "07", "08", "08a", "08b", "08c", "08d", "08e", "08f", "09"} {
		at := mid[id].ClaimedAt
		if id == "05" {
			at = mid[id].CancelledAt
		}
		if !at.After(previous) {
			t.Errorf("%s is stamped %s, want after %s", id, at, previous)
		}
		previous = at
	}
	for fork, parent := range map[string]string{"01a": "01", "03a": "03"} {
		if !mid[fork].ClaimedAt.After(mid[parent].DoneAt) {
			t.Errorf("%s is claimed %s, want after %s closed %s", fork, mid[fork].ClaimedAt, parent, mid[parent].DoneAt)
		}
	}
}

func checkOrderStamps(t *testing.T, epic string, tk tickets.Ticket) {
	t.Helper()
	addr := epic + "/" + tk.Identifier
	switch tk.RawStatus().Word() {
	case "done":
		run := int(tk.DoneAt.Sub(tk.ClaimedAt).Seconds())
		if tk.ClaimedAt.IsZero() || run < 60 || tk.ElapsedTime != run {
			t.Errorf("%s: claimed %s, done %s, elapsed %d", addr, tk.ClaimedAt, tk.DoneAt, tk.ElapsedTime)
		}
		if tk.TotalTokens == nil || tk.ActualCost <= 0 {
			t.Errorf("%s lacks tokens or cost", addr)
		}
	case "cancelled":
		if tk.CancelledAt.IsZero() || !tk.ClaimedAt.IsZero() || !tk.DoneAt.IsZero() {
			t.Errorf("%s: want cancelled_at only", addr)
		}
	case "open", "draft":
		if !tk.ClaimedAt.IsZero() || !tk.DoneAt.IsZero() || !tk.CancelledAt.IsZero() {
			t.Errorf("%s: want no stamps", addr)
		}
	default:
		if tk.ClaimedAt.IsZero() {
			t.Errorf("%s lacks claimed_at", addr)
		}
	}
}
