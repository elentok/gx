package slicepages_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/testutil/gxfixture/spec/slicepages"
	"github.com/elentok/gx/tickets"
	sliceslist "github.com/elentok/gx/tickets/slices"
)

func TestSlices_MergedStampsMoveWithTheDoneTime(t *testing.T) {
	t.Parallel()
	done := time.Date(2027, 3, 4, 20, 30, 0, 0, time.UTC)
	sc := slicepages.Slices([]slicepages.Slice{{Epic: "a", Title: "A"}, {Epic: "b", Title: "B", Needs: "a"}}, done)
	var a string
	for k, v := range sc.EpicMeta {
		if strings.HasSuffix(k, ":a") {
			a = v
		}
	}
	if !strings.Contains(a, "completed_at: 2027-03-04T20:30:00Z\nmerged_at: 2027-03-04T21:30:00Z\n") {
		t.Errorf("first Slice meta = %q", a)
	}
}

func TestAddSlices_WorksOnAnEmptyScenario(t *testing.T) {
	t.Parallel()
	var sc spec.Scenario
	slicepages.AddSlices(&sc, "p", "d", "kind: map\n", []slicepages.Slice{{Epic: "a", Title: "A"}})

	want := "kind: map\nslices:\n  - epic: a\n    branch: a\n    title: A\n"
	if got := sc.EpicMeta["p:d"]; got != want {
		t.Errorf("Design meta = %q, want %q", got, want)
	}
	if got, want := sc.DesignSteps["p:d"], string(tickets.StepBranch); got != want {
		t.Errorf("Design step = %q, want %q", got, want)
	}
}

func TestMain(m *testing.M) {
	os.Exit(fixturetest.Run(m, nil))
}

func TestSlicePagesUnknownShapeNamesList(t *testing.T) {
	t.Parallel()
	out, err := exec.Command(fixturetest.FixtureBin, "--gx", fixturetest.GxBin, "--fakeclaude", fixturetest.FakeBin, "--shape", "nope", "slice-pages").CombinedOutput()
	if err == nil {
		t.Fatalf("--shape nope started:\n%s", out)
	}
	if want := "known: " + strings.Join(slicepages.Shapes, ", "); !strings.Contains(string(out), want) {
		t.Errorf("error does not say %q:\n%s", want, out)
	}
}

// Large: the seeded rows and queue could differ after the server poll, which needs the live server.
func TestSlicePagesListScenario(t *testing.T) {
	t.Parallel()
	r := fixturetest.StartWith(t, "slice-pages", nil, "--shape", "list")
	defer r.Stop(t)
	checkStore(t, filepath.Join(r.Root(), "data", "gx", "tickets", "demo"))

	// The server is polled until the held workers are up.
	claimed := func(epic string) []string {
		var detail wire.EpicDetail
		gxJSON(t, r, &detail, "server", "epics", "detail", "demo:"+epic, "--json")
		var ids []string
		for _, row := range detail.Rows {
			if row.RenderedStatus == "claimed" {
				ids = append(ids, row.Address[strings.LastIndex(row.Address, "/")+1:])
			}
		}
		slices.Sort(ids)
		return ids
	}
	var second, login []string
	if !testutil.Poll(60*time.Second, 200*time.Millisecond, func() bool {
		second, login = claimed("big-impl-2"), claimed("fix-login")
		return slices.Equal(second, []string{"04", "05"}) && slices.Equal(login, []string{"02"})
	}) {
		t.Fatalf("claimed: big-impl-2 %v, want [04 05]; fix-login %v, want [02]", second, login)
	}
	if got := claimed("big-impl-3"); len(got) != 0 {
		t.Errorf("big-impl-3 claimed %v, want none", got)
	}

	var items []wire.QueueItem
	gxJSON(t, r, &items, "server", "queue", "items", "--json")
	var queued []string
	for _, item := range items {
		queued = append(queued, item.Address)
	}
	slices.Sort(queued)
	if want := []string{"demo:big-impl-2", "demo:big-impl-3", "demo:fix-login"}; !slices.Equal(queued, want) {
		t.Errorf("queue = %v, want %v", queued, want)
	}
}

// Large: a removed epic could stay queued or lose its stopping tickets; only a live queue with running tickets shows it.
func TestSlicePagesStoppingShape(t *testing.T) {
	t.Parallel()
	r := fixturetest.StartWith(t, "slice-pages", nil, "--shape", "stopping")
	defer r.Stop(t)
	var detail wire.EpicDetail
	gxJSON(t, r, &detail, "server", "epics", "detail", "demo:big-impl-2", "--json")
	var stopping []string
	for _, s := range detail.Stopping {
		stopping = append(stopping, s.Number)
	}
	if want := []string{"04", "05"}; !slices.Equal(stopping, want) {
		t.Errorf("stopping = %v, want %v", stopping, want)
	}
	var items []wire.QueueItem
	gxJSON(t, r, &items, "server", "queue", "items", "--json")
	for _, item := range items {
		if item.Address == "demo:big-impl-2" || item.Address == "demo:big-impl-3" {
			t.Errorf("queue still holds %s", item.Address)
		}
	}
}

// gxJSON runs gx against the fixture server and decodes its JSON output into v.
func gxJSON(t *testing.T, r *fixturetest.Running, v any, args ...string) {
	t.Helper()
	if err := json.Unmarshal([]byte(r.Gx(t, args...)), v); err != nil {
		t.Fatal(err)
	}
}

// checkStore asserts the seeded Design and its Slices.
func checkStore(t *testing.T, dir string) {
	t.Helper()
	loaded, err := tickets.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	epics := map[string]tickets.Epic{}
	for _, e := range loaded {
		epics[e.Name] = e
	}

	want := []struct {
		name, title string
		needs       []string
		done, total int
	}{
		{"big-impl", "Read the list", nil, 8, 8},
		{"big-impl-2", "Change the list", []string{"big-impl"}, 3, 7},
		{"big-impl-3", "Share the list", []string{"big-impl"}, 0, 6},
		{"big-impl-4", "Export the list", []string{"big-impl-2"}, 0, 4},
		{"big-impl-5", "Print the list", []string{"big-impl-4"}, 0, 3},
		{"big-impl-6", "Archive old lists", []string{"big-impl-2"}, 0, 5},
	}
	var entries []sliceslist.Entry
	var previous []string
	for _, w := range want {
		entries = append(entries, sliceslist.Entry{Epic: w.name, Branch: w.name, Title: w.title, Needs: w.needs})
		e := epics[w.name]
		done := 0
		for _, tk := range e.Tickets {
			if tk.Status == "done" {
				done++
			}
		}
		if done != w.done || len(e.Tickets) != w.total {
			t.Errorf("%s: %d of %d done, want %d of %d", w.name, done, len(e.Tickets), w.done, w.total)
		}
		if !slices.Equal(e.BlockedBy, previous) {
			t.Errorf("%s: BlockedBy = %v, want %v", w.name, e.BlockedBy, previous)
		}
		if merged := !e.MergedAt.IsZero(); merged != (w.name == "big-impl") {
			t.Errorf("%s: merged = %v", w.name, merged)
		}
		previous = []string{w.name}
	}
	if got := epics["big"].Slices; !reflect.DeepEqual(got, entries) {
		t.Errorf("big slices = %+v, want %+v", got, entries)
	}

	ticket := func(epic, id string) tickets.Ticket {
		for _, tk := range epics[epic].Tickets {
			if tk.Identifier == id {
				return tk
			}
		}
		t.Errorf("no ticket %s/%s", epic, id)
		return tickets.Ticket{}
	}
	if got := ticket("big-impl-6", "02").Base; got != "big-impl-5/01" {
		t.Errorf("big-impl-6/02 base = %q, want big-impl-5/01", got)
	}
	for _, c := range []struct{ epic, id, blocker string }{
		{"big-impl-2", "06", "04"}, {"big-impl-3", "02", "01"},
	} {
		if got := ticket(c.epic, c.id).BlockedBy; !slices.Equal(got, []string{c.blocker}) {
			t.Errorf("%s/%s BlockedBy = %v, want [%s]", c.epic, c.id, got, c.blocker)
		}
	}
	for id, title := range map[string]string{"04": "Rename an item", "05": "Delete an item"} {
		if got := ticket("big-impl-2", id).Title; got != title {
			t.Errorf("big-impl-2/%s title = %q, want %q", id, got, title)
		}
	}
}
