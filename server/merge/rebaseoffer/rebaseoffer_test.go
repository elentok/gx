package rebaseoffer

import (
	"reflect"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire/rebaseprogress"
	"github.com/elentok/gx/tickets"
)

func TestOffer(t *testing.T) {
	base := tickets.Epic{Name: "A"}
	mergedBase := tickets.Epic{Name: "A", MergedAt: time.Unix(1, 0)}
	plain := tickets.Epic{Name: "B"}
	offered := &rebaseprogress.RebaseOffer{}

	tests := []struct {
		name string
		in   Input
		want *rebaseprogress.RebaseOffer
	}{
		{"plain eligible", Input{Epic: plain, BranchExists: true, Base: "main"}, offered},
		{"no feature branch", Input{Epic: plain, Base: "main"}, nil},
		{"merged", Input{Epic: mergedBase, BranchExists: true}, nil},
		{
			"failed",
			Input{Epic: tickets.Epic{Name: "B", RebaseState: tickets.RebaseStateFailed}, BranchExists: true, Merging: true},
			nil,
		},
		{
			"rebasing",
			Input{Epic: tickets.Epic{Name: "B", RebaseState: tickets.RebaseStateRebasing}, BranchExists: true},
			&rebaseprogress.RebaseOffer{Reason: "A rebase is already running"},
		},
		{
			"merging",
			Input{Epic: plain, BranchExists: true, Base: "main", Merging: true},
			&rebaseprogress.RebaseOffer{Reason: "This epic is merging into trunk"},
		},
		{
			"only the merge ticket remains",
			Input{Epic: tickets.Epic{Name: "B", Tickets: []tickets.Ticket{{Type: "merge", Status: "open"}}}, BranchExists: true, Base: "main"},
			&rebaseprogress.RebaseOffer{Reason: "This epic is merging into trunk"},
		},
		{
			"base epic unmerged",
			Input{Epic: plain, Epics: []tickets.Epic{base, plain}, BranchExists: true, Base: "A"},
			&rebaseprogress.RebaseOffer{Reason: "This epic is based on epic A. Merge A first"},
		},
		{
			"base merged",
			Input{Epic: plain, Epics: []tickets.Epic{mergedBase, plain}, BranchExists: true, Base: "A"},
			offered,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Offer(tt.in); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Offer(%s) = %+v, want %+v", tt.name, got, tt.want)
			}
		})
	}
}
