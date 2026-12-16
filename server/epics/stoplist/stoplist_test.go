package stoplist

import (
	"slices"
	"testing"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/tickets"
)

type fakeQueue struct {
	removed bool
	owed    []string
}

func (f fakeQueue) Removed(queue.RootRef) bool { return f.removed }
func (f fakeQueue) Owed() []string             { return f.owed }

type fakeRuns []string

func (f fakeRuns) Has(a string) bool { return slices.Contains(f, a) }

func ticket(id, status string) tickets.Ticket {
	return tickets.Ticket{Identifier: id, Status: status, Title: "title " + id}
}

func TestTickets(t *testing.T) {
	t.Parallel()
	root := queue.RootRef{Project: "p", Epic: "work"}
	e := tickets.Epic{Name: "work", Tickets: []tickets.Ticket{
		ticket("01", "done"), ticket("02", "claimed"), ticket("03", "claimed"), ticket("04", "open"),
	}}
	cases := []struct {
		name string
		q    fakeQueue
		runs fakeRuns
		want []string
	}{
		{"running tickets in ticket order, done one skipped", fakeQueue{removed: true}, fakeRuns{"p:work/03", "p:work/02", "p:work/01"}, []string{"p:work/02", "p:work/03"}},
		{"owed ticket counts as running", fakeQueue{removed: true, owed: []string{"p:work/04"}}, nil, []string{"p:work/04"}},
		{"queued epic is not stopping", fakeQueue{}, fakeRuns{"p:work/02"}, nil},
		{"removed epic with no run is not stopping", fakeQueue{removed: true}, nil, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var got []string
			for _, s := range Tickets(c.q, c.runs, root, e) {
				got = append(got, s.Address)
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("stopping = %v, want %v", got, c.want)
			}
		})
	}
}
