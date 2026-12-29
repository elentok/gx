package rebaseoffer

import (
	"reflect"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire/rebaseprogress"
	"github.com/elentok/gx/tickets"
)

func TestCheck(t *testing.T) {
	plain := tickets.Epic{Name: "B"}
	merged := tickets.Epic{Name: "B", MergedAt: time.Unix(1, 0)}
	mergedRebasing := tickets.Epic{Name: "B", MergedAt: time.Unix(1, 0), RebaseState: tickets.RebaseStateRebasing}
	failed := tickets.Epic{Name: "B", RebaseState: tickets.RebaseStateFailed}
	rebasing := tickets.Epic{Name: "B", RebaseState: tickets.RebaseStateRebasing}
	mergeOnly := tickets.Epic{Name: "B", Tickets: []tickets.Ticket{{Type: "merge", Status: "open"}}}
	onA := []tickets.Epic{{Name: "A"}, plain}

	tests := []struct {
		name  string
		in    Input
		again bool
		want  Refusal
	}{
		{"allowed", Input{Epic: plain, BranchExists: true, Base: "main"}, false, Refusal{}},
		{"merged", Input{Epic: merged, BranchExists: true}, false, Refusal{Code: Merged}},
		{"failed", Input{Epic: failed, BranchExists: true}, false, Refusal{Code: Failed}},
		{"no branch", Input{Epic: plain}, false, Refusal{Code: NoBranch}},
		{"rebasing", Input{Epic: rebasing, BranchExists: true}, false, Refusal{Code: Rebasing}},
		{"merging", Input{Epic: plain, BranchExists: true, Merging: true}, false, Refusal{Code: MergingTrunk}},
		{"only merge tickets", Input{Epic: mergeOnly, BranchExists: true}, false, Refusal{Code: MergingTrunk}},
		{"base unmerged", Input{Epic: plain, Epics: onA, BranchExists: true, Base: "A"}, false, Refusal{Code: BaseUnmerged, Base: "A"}},
		{"merged and rebasing", Input{Epic: mergedRebasing, BranchExists: true}, false, Refusal{Code: Merged}},
		{"no branch and only merge tickets", Input{Epic: mergeOnly}, false, Refusal{Code: NoBranch}},
		{"try again", Input{Epic: failed, BranchExists: true}, true, Refusal{}},
		{"try again merged", Input{Epic: merged, BranchExists: true}, true, Refusal{Code: Merged}},
		{"try again no branch", Input{Epic: failed}, true, Refusal{Code: NoBranch}},
		{"try again merging", Input{Epic: failed, BranchExists: true, Merging: true}, true, Refusal{Code: MergingTrunk}},
		{"try again base unmerged", Input{Epic: failed, Epics: onA, BranchExists: true, Base: "A"}, true, Refusal{Code: BaseUnmerged, Base: "A"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Check(tt.in, tt.again); got != tt.want {
				t.Errorf("Check = %+v, want %+v", got, tt.want)
			}
		})
	}
}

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
