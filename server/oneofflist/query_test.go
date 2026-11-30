package oneofflist_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server/oneofflist"
	"github.com/elentok/gx/server/servertest"
	wirelist "github.com/elentok/gx/server/wire/oneofflist"
	"github.com/elentok/gx/tickets"
)

func query(t *testing.T, store string, q wirelist.Query) wirelist.OneOffList {
	t.Helper()
	l := &oneofflist.Lister{ProjectCache: tickets.NewProjectCache(store, nil), Projects: diskProjects{store}, Prompts: pendingPrompts{}}
	got, err := l.List(q)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func addresses(l wirelist.OneOffList) []string {
	var out []string
	for _, r := range l.OneOffs {
		out = append(out, r.Address)
	}
	return out
}

// day is a creation stamp; a later day is a newer ticket.
func day(d int) string {
	return time.Date(2026, time.May, d, 12, 0, 0, 0, time.UTC).Format(time.RFC3339)
}

func TestOneOffList_SearchIgnoresCaseInTitleAndWholeResult(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicketWith(t, store, "proj", tickets.OneOffsEpic, "01", "Fix the Zebra", servertest.TicketOpts{CreatedAt: day(3)})
	write(t, store, "proj", tickets.OneOffsEpic, "02", servertest.TicketOpts{CreatedAt: day(2), Status: "done", Result: "First line.\n\nThen a ZEBRA appeared."})
	ageOut(t, store, "proj", tickets.OneOffsEpic, "02", time.Date(2026, time.May, 2, 0, 0, 0, 0, time.UTC))
	write(t, store, "proj", tickets.OneOffsEpic, "03", servertest.TicketOpts{CreatedAt: day(1), Status: "done", Result: "Nothing here."})

	got := query(t, store, wirelist.Query{Search: "zEbRa"})
	want := []string{"proj:one-offs/01", "proj:one-offs/02"}
	if !slices.Equal(addresses(got), want) || got.Total != 2 {
		t.Errorf("addresses %v, total %d; want %v, 2", addresses(got), got.Total, want)
	}
}

func TestOneOffList_FiltersWidenWithinAndNarrowAcross(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	write(t, store, "alpha", tickets.OneOffsEpic, "01", servertest.TicketOpts{CreatedAt: day(5), Type: "prompt", Status: "done", Result: "needle"})
	write(t, store, "alpha", tickets.OneOffsEpic, "02", servertest.TicketOpts{CreatedAt: day(4), Unique: "schedule:nightly@box"})
	write(t, store, "beta", tickets.OneOffsEpic, "01", servertest.TicketOpts{CreatedAt: day(3), Type: "evolve", Status: "cancelled"})
	write(t, store, "gamma", tickets.OneOffsEpic, "01", servertest.TicketOpts{CreatedAt: day(2), Type: "prompt"})

	cases := []struct {
		name string
		q    wirelist.Query
		want []string
	}{
		{"projects", wirelist.Query{Projects: []string{"beta", "gamma"}}, []string{"beta:one-offs/01", "gamma:one-offs/01"}},
		{"types", wirelist.Query{Types: []string{"scheduled", "evolve"}}, []string{"alpha:one-offs/02", "beta:one-offs/01"}},
		{"statuses", wirelist.Query{Statuses: []string{"done", "cancelled"}}, []string{"alpha:one-offs/01", "beta:one-offs/01"}},
		{"search and filters", wirelist.Query{Search: "needle", Projects: []string{"alpha"}, Types: []string{"prompt"}, Statuses: []string{"done"}}, []string{"alpha:one-offs/01"}},
		{"search against a filter", wirelist.Query{Search: "needle", Projects: []string{"beta"}}, nil},
		{"filter against a filter", wirelist.Query{Types: []string{"prompt"}, Statuses: []string{"cancelled"}}, nil},
	}
	for _, c := range cases {
		got := query(t, store, c.q)
		if !slices.Equal(addresses(got), c.want) || got.Total != len(c.want) {
			t.Errorf("%s: addresses %v, total %d; want %v", c.name, addresses(got), got.Total, c.want)
		}
		// The options ignore the query.
		if want := []string{"alpha", "beta", "gamma"}; !slices.Equal(got.Projects, want) {
			t.Errorf("%s: project options %v, want %v", c.name, got.Projects, want)
		}
		if want := []string{"evolve", "prompt", "scheduled"}; !slices.Equal(got.Types, want) {
			t.Errorf("%s: type options %v, want %v", c.name, got.Types, want)
		}
	}
}

func TestOneOffList_OrdersFamilies(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	add := func(id, parent string, created int, typ, status string) {
		write(t, store, "proj", tickets.OneOffsEpic, id, servertest.TicketOpts{CreatedAt: day(created), Parent: parent, Type: typ, Status: status})
	}
	add("01", "", 1, "prompt", "claimed")
	add("01a", "01", 3, "prompt", "done")
	add("01b", "01", 6, "prompt", "done")
	add("01a1", "01a", 7, "prompt", "done")
	add("02", "", 2, "prompt", "done")
	add("03", "", 4, "evolve", "done")
	add("03a", "03", 5, "prompt", "done")

	got := query(t, store, wirelist.Query{Types: []string{"prompt"}})
	// 03 is filtered out, so 03a is a root; the Running 01 is not pinned.
	want := []string{
		"proj:one-offs/03a",
		"proj:one-offs/02",
		"proj:one-offs/01", "proj:one-offs/01a", "proj:one-offs/01a1", "proj:one-offs/01b",
	}
	if !slices.Equal(addresses(got), want) {
		t.Errorf("addresses %v, want %v", addresses(got), want)
	}
}

// Nothing validates the parents of aged-out files, so they can form a loop.
func TestOneOffList_ParentLoopStaysListed(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	for i, parent := range []string{"02", "01"} {
		id := fmt.Sprintf("%02d", i+1)
		write(t, store, "proj", tickets.OneOffsEpic, id, servertest.TicketOpts{CreatedAt: day(i + 1), Status: "done", Parent: parent})
		ageOut(t, store, "proj", tickets.OneOffsEpic, id, time.Date(2026, time.May, 1, 0, 0, 0, 0, time.UTC))
	}

	got := query(t, store, wirelist.Query{})
	want := []string{"proj:one-offs/02", "proj:one-offs/01"}
	if !slices.Equal(addresses(got), want) {
		t.Errorf("addresses %v, want %v", addresses(got), want)
	}
}

func TestOneOffList_PageEndsBetweenFamilies(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	write(t, store, "proj", tickets.OneOffsEpic, "01", servertest.TicketOpts{CreatedAt: day(1)})
	write(t, store, "proj", tickets.OneOffsEpic, "02", servertest.TicketOpts{CreatedAt: day(2)})
	write(t, store, "proj", tickets.OneOffsEpic, "02a", servertest.TicketOpts{CreatedAt: day(3), Parent: "02"})
	write(t, store, "proj", tickets.OneOffsEpic, "02b", servertest.TicketOpts{CreatedAt: day(4), Parent: "02"})
	write(t, store, "proj", tickets.OneOffsEpic, "03", servertest.TicketOpts{CreatedAt: day(5)})

	got := query(t, store, wirelist.Query{Limit: 2})
	want := []string{"proj:one-offs/03", "proj:one-offs/02", "proj:one-offs/02a", "proj:one-offs/02b"}
	if !slices.Equal(addresses(got), want) || got.Total != 5 {
		t.Errorf("addresses %v, total %d; want %v, 5", addresses(got), got.Total, want)
	}
}

// A zero limit asks for the default page.
func TestOneOffList_DefaultLimit(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	for i := range wirelist.DefaultLimit + 1 {
		write(t, store, "proj", tickets.OneOffsEpic, fmt.Sprintf("%02d", i+1), servertest.TicketOpts{CreatedAt: day(1)})
	}
	got := query(t, store, wirelist.Query{})
	if len(got.OneOffs) != wirelist.DefaultLimit || got.Total != wirelist.DefaultLimit+1 {
		t.Errorf("%d rows, total %d; want %d, %d", len(got.OneOffs), got.Total, wirelist.DefaultLimit, wirelist.DefaultLimit+1)
	}
}

// Every query parameter crosses the wire.
func TestOneOffList_ServerAppliesTheQuery(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	write(t, store, "proj", tickets.OneOffsEpic, "01", servertest.TicketOpts{CreatedAt: day(1), Type: "prompt", Status: "done", Result: "needle & hay"})
	write(t, store, "proj", tickets.OneOffsEpic, "02", servertest.TicketOpts{CreatedAt: day(2), Type: "prompt", Status: "done", Result: "needle & hay"})
	write(t, store, "proj", tickets.OneOffsEpic, "03", servertest.TicketOpts{CreatedAt: day(3), Type: "evolve", Status: "done", Result: "needle & hay"})
	h := servertest.StartWithStore(t, store)

	got, err := h.Client.Reads.OneOffs(context.Background(), wirelist.Query{
		Search: "needle & hay", Projects: []string{"nope", "proj"}, Types: []string{"nope", "prompt"}, Statuses: []string{"nope", "done"}, Limit: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.OneOffs) != 1 || got.Total != 2 {
		t.Errorf("rows %v, total %d; want 1 row of 2", addresses(got), got.Total)
	}
	if _, err := h.Client.Reads.OneOffs(context.Background(), wirelist.Query{Limit: -1}); err == nil {
		t.Error("a negative limit was accepted, want an error")
	}
}
