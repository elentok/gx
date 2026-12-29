package webflows

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	sliceslist "github.com/elentok/gx/tickets/slices"
)

func epicNamed(t *testing.T, epics []tickets.Epic, name string) tickets.Epic {
	t.Helper()
	for _, e := range epics {
		if e.Name == name {
			return e
		}
	}
	t.Fatalf("epic %q not loaded", name)
	return tickets.Epic{}
}

func TestTwoSliceScenario(t *testing.T) {
	t.Parallel()
	r := start(t, "two-slice")
	defer r.Stop(t)
	epics, err := tickets.Load(filepath.Join(r.Root(), "data", "gx", "tickets", "demo"))
	if err != nil {
		t.Fatal(err)
	}

	want := []sliceslist.Entry{{Epic: "two-impl", Branch: "two-impl"}, {Epic: "two-part-2", Branch: "two-part-2"}}
	if got := epicNamed(t, epics, "two").Slices; !reflect.DeepEqual(got, want) {
		t.Errorf("two slices = %v, want %v", got, want)
	}

	first := epicNamed(t, epics, "two-impl")
	done := 0
	for _, tk := range first.Tickets {
		if tk.Status == "done" {
			done++
		}
	}
	if len(first.Tickets) != 3 || done != 2 {
		t.Errorf("two-impl has %d tickets, %d done; want 3 and 2", len(first.Tickets), done)
	}

	second := epicNamed(t, epics, "two-part-2")
	if !slices.Equal(second.BlockedBy, []string{"two-impl"}) {
		t.Errorf("two-part-2 BlockedBy = %v, want [two-impl]", second.BlockedBy)
	}
	open := 0
	for _, tk := range second.Tickets {
		if tk.Status == "open" {
			open++
		}
	}
	if len(second.Tickets) != 2 || open != 2 {
		t.Errorf("two-part-2 has %d tickets, %d open; want 2 and 2", len(second.Tickets), open)
	}

	var detail wire.EpicDetail
	if err := json.Unmarshal([]byte(r.Gx(t, "server", "epics", "detail", "demo:two-part-2", "--json")), &detail); err != nil {
		t.Fatal(err)
	}
	if len(detail.Blockers) != 1 || detail.Blockers[0].Name != "two-impl" {
		t.Errorf("server blockers of two-part-2 = %+v, want two-impl", detail.Blockers)
	}
}

// Large: a seeded epic could lose its slice list on disk or gain another's; no flow reads these lists.
func TestOneSliceFixturesHoldTheirList(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		scenario, live, archived string
	}{
		{"map-page", "map-live", "map-old"},
		{"retro-links", "rl-done", "rl-archived"},
	} {
		t.Run(c.scenario, func(t *testing.T) {
			t.Parallel()
			r := start(t, c.scenario)
			defer r.Stop(t)
			store := filepath.Join(r.Root(), "data", "gx", "tickets", "demo")
			live, err := tickets.Load(store)
			if err != nil {
				t.Fatal(err)
			}
			archived, err := tickets.LoadArchived(store)
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range []struct {
				epics []tickets.Epic
				name  string
			}{{live, c.live}, {archived, c.archived}} {
				want := []sliceslist.Entry{{Epic: d.name + "-impl", Branch: d.name + "-impl"}}
				if got := epicNamed(t, d.epics, d.name).Slices; !reflect.DeepEqual(got, want) {
					t.Errorf("%s slices = %v, want %v", d.name, got, want)
				}
			}
			if c.scenario == "map-page" {
				if got := epicNamed(t, live, "map-solo").Slices; len(got) != 0 {
					t.Errorf("map-solo slices = %v, want none", got)
				}
				for _, e := range live {
					if len(e.Slices) > 0 && slices.ContainsFunc(e.Slices, func(s sliceslist.Entry) bool { return s.Epic == "no-map-impl" }) {
						t.Errorf("%s lists no-map-impl", e.Name)
					}
				}
			}
		})
	}
}
