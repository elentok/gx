package index

import (
	"reflect"
	"testing"
	"time"

	"github.com/elentok/gx/tickets"
)

func TestChangedEpicMeta(t *testing.T) {
	t.Parallel()
	scan := func(step string, loop tickets.Epic) map[string][]tickets.Epic {
		loop.Path = "/store/p/loop"
		return map[string][]tickets.Epic{
			"/store/p": {{Path: "/store/p/design", DesignStep: step}, loop},
		}
	}
	none := tickets.Epic{}
	blocked := tickets.Epic{MergeBlockKind: "dirty-trunk", MergeBlockReason: "trunk is dirty", MergeBlockFiles: []string{"a.go"}}
	withBlockers := func(refs ...string) tickets.Epic { return tickets.Epic{BlockedBy: refs} }
	moreFiles := blocked
	moreFiles.MergeBlockFiles = []string{"a.go", "b.go"}
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	// every sets card fields to values equal across calls but not shared, as two
	// scans of one unedited file do.
	every := func() tickets.Epic {
		lines := 3
		return tickets.Epic{
			Status: "open", Body: "body", Initiative: "i", PRNumber: 1,
			BlockedBy: []string{"a"}, MergeBlockFiles: []string{"a.go"},
			StartedAt: at, DesignStartedAt: at.In(time.FixedZone("", 3600)),
			LinesAdded: &lines,
		}
	}
	statusDone := every()
	statusDone.Status = "done"
	renumbered := every()
	renumbered.PRNumber = 2
	tests := []struct {
		name      string
		old, next map[string][]tickets.Epic
		want      []string
	}{
		{"all fields unchanged", scan("Plan", every()), scan("Plan", every()), nil},
		{"design started", scan("", none), scan("", tickets.Epic{DesignStartedAt: at}), []string{"p:loop"}},
		{"status changed", scan("", every()), scan("", statusDone), []string{"p:loop"}},
		{"pr number changed", scan("", every()), scan("", renumbered), []string{"p:loop"}},
		{"epic added", nil, scan("", none), []string{"p:design", "p:loop"}},
		{"epic removed", scan("", none), nil, []string{"p:design", "p:loop"}},
		{"unchanged", scan("Plan", none), scan("Plan", none), nil},
		{"step moved", scan("Plan", none), scan("Branch", none), []string{"p:design"}},
		{"step first set", scan("", none), scan("Plan", none), []string{"p:design"}},
		{"step cleared", scan("Plan", none), scan("", none), []string{"p:design"}},
		{"merge paused", scan("", none), scan("", blocked), []string{"p:loop"}},
		{"merge block cleared", scan("", blocked), scan("", none), []string{"p:loop"}},
		{"block files changed", scan("", blocked), scan("", moreFiles), []string{"p:loop"}},
		{"block unchanged", scan("", blocked), scan("", blocked), nil},
		{"blocker added", scan("", none), scan("", withBlockers("a")), []string{"p:loop"}},
		{"blocker removed", scan("", withBlockers("a")), scan("", none), []string{"p:loop"}},
		{"blockers unchanged", scan("", withBlockers("a", "b")), scan("", withBlockers("a", "b")), nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := changedEpicMeta(tc.old, tc.next)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}
