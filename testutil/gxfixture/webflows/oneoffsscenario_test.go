package webflows

import (
	"encoding/json"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire/oneofflist"
	"github.com/elentok/gx/testutil"
)

func (r *running) oneOffRows(t *testing.T) []oneofflist.OneOffListRow {
	t.Helper()
	var list oneofflist.OneOffList
	if err := json.Unmarshal([]byte(r.Gx(t, "server", "one-offs", "--limit", "500", "--json")), &list); err != nil {
		t.Fatal(err)
	}
	return list.OneOffs
}

// Large: the next one-off could reuse an archived address, or the server could misread a seeded row;
// only a started server assigns addresses and lists rows.
func TestOneOffsPageScenario_FullShapeHoldsEveryRow(t *testing.T) {
	t.Parallel()
	r := startWith(t, "one-offs-page", nil)

	wantStatuses := map[oneofflist.OneOffListStatus]int{
		oneofflist.OneOffListStatusRunning: 1, oneofflist.OneOffListStatusQueued: 2,
		oneofflist.OneOffListStatusNeedsYou: 4, oneofflist.OneOffListStatusDone: 68,
		oneofflist.OneOffListStatusCancelled: 2, oneofflist.OneOffListStatusDraft: 2,
	}
	var rows []oneofflist.OneOffListRow
	var statuses map[oneofflist.OneOffListStatus]int
	// A row can show twice while the first sweep moves it, so poll.
	testutil.WaitFor(t, 30*time.Second, "the seeded status counts", func() bool {
		rows = r.oneOffRows(t)
		statuses = map[oneofflist.OneOffListStatus]int{}
		for _, row := range rows {
			statuses[row.Status]++
		}
		return maps.Equal(statuses, wantStatuses)
	})

	kinds, titles := map[string]int{}, map[oneofflist.OneOffListStatus][]string{}
	families := 0
	for _, row := range rows {
		kinds[row.Type]++
		titles[row.Status] = append(titles[row.Status], row.Title)
		if row.Parent == "" {
			families++
		}
		finished := row.Status == oneofflist.OneOffListStatusDone || row.Status == oneofflist.OneOffListStatusCancelled
		if finished && row.ElapsedTime == 0 {
			t.Errorf("%s: finished with no run time", row.Address)
		}
	}
	wantKinds := map[string]int{"prompt": 29, "implement": 24, "research": 22, "evolve": 1, "scheduled": 3}
	if !maps.Equal(kinds, wantKinds) {
		t.Errorf("types = %v, want %v", kinds, wantKinds)
	}
	for status, want := range map[oneofflist.OneOffListStatus][]string{
		oneofflist.OneOffListStatusRunning:  {"rebuild-the-search-index"},
		oneofflist.OneOffListStatusQueued:   {"announce-the-new-index", "report-the-index-size"},
		oneofflist.OneOffListStatusNeedsYou: {"decide-on-the-old-api", "pick-a-cache-layout", "verify-the-old-export", "wait-for-a-token"},
	} {
		got := titles[status]
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s = %v, want %v", status, got, want)
		}
	}
	if families <= 50 {
		t.Errorf("%d families, want more than 50", families)
	}

	// The highest number the seed names is an original_address under .archive.
	var submitted struct{ Address string }
	out := r.Gx(t, "server", "one-off", "ping", "--project", "demo", "--json")
	if err := json.Unmarshal([]byte(out), &submitted); err != nil {
		t.Fatalf("one-off = %q: %v", out, err)
	}
	if submitted.Address != "demo:one-offs/96" {
		t.Errorf("new one-off = %q, want demo:one-offs/96", submitted.Address)
	}
}

func TestOneOffsPageScenario_EmptyShapeHasNoOneOff(t *testing.T) {
	t.Parallel()
	r := startWith(t, "one-offs-page", nil, "--shape", "empty")
	if rows := r.oneOffRows(t); len(rows) != 0 {
		t.Errorf("rows = %+v, want none", rows)
	}
	if got := r.schedulesList(t); len(got) != 0 {
		t.Errorf("Schedules = %+v, want none", got)
	}
}
