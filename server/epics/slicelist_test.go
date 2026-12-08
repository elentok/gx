package epics

import (
	"testing"
	"time"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire/epicslice"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

type allQueued struct{ fakeQueue }

func (allQueued) RootQueued(queue.RootRef) bool { return true }

type allStarted struct{ fakeRuns }

func (allStarted) StartedAtOf(string) (time.Time, bool) { return time.Unix(1, 0), true }

func TestSliceState(t *testing.T) {
	t.Parallel()
	done := summaryTicket("01", "done")
	open := summaryTicket("02", "open")
	claimed := summaryTicket("02", "claimed")
	paused := pausedTicket("03", schema.PauseManual)
	finished := []tickets.Ticket{done}
	cases := []struct {
		name            string
		epic            tickets.Epic
		delivery        string
		queued, autoOff bool
		want            epicslice.SliceState
	}{
		{name: "merged beats a paused ticket", epic: tickets.Epic{MergedAt: time.Unix(1, 0), Tickets: []tickets.Ticket{done, paused}}, queued: true, want: epicslice.SliceStateMerged},
		{name: "paused beats claimed", epic: tickets.Epic{Tickets: []tickets.Ticket{claimed, paused}}, want: epicslice.SliceStateNeedsYou},
		{name: "blocked merge", epic: tickets.Epic{MergeBlockKind: "needs-rebase", MergeBlockReason: "behind", Tickets: finished}, want: epicslice.SliceStateNeedsYou},
		{name: "ready to merge, auto-merge off", epic: tickets.Epic{Tickets: finished}, autoOff: true, want: epicslice.SliceStateNeedsYou},
		{name: "ready to open a PR", epic: tickets.Epic{Tickets: finished}, delivery: "pr", queued: true, want: epicslice.SliceStateNeedsYou},
		{name: "claimed beats queued", epic: tickets.Epic{Tickets: []tickets.Ticket{claimed}}, queued: true, want: epicslice.SliceStateRunning},
		{name: "merging", epic: tickets.Epic{Tickets: []tickets.Ticket{done, mergeSummaryTicket("02", "open")}}, want: epicslice.SliceStateRunning},
		{name: "ready to merge, auto-merge on", epic: tickets.Epic{Tickets: finished}, queued: true, want: epicslice.SliceStateRunning},
		{name: "writing PR text", epic: tickets.Epic{Tickets: []tickets.Ticket{done, typed("02", "open", schema.TypePRText)}}, delivery: "pr", want: epicslice.SliceStateRunning},
		{name: "fixing CI beats the open PR", epic: tickets.Epic{PRNumber: 3, Tickets: []tickets.Ticket{done, typed("02", "open", schema.TypeCIFix)}}, delivery: "pr", want: epicslice.SliceStateRunning},
		{name: "PR open beats queued", epic: tickets.Epic{PRNumber: 3, Tickets: finished}, delivery: "pr", queued: true, want: epicslice.SliceStatePROpen},
		{name: "queued and unstarted", epic: tickets.Epic{Tickets: []tickets.Ticket{open}}, queued: true, want: epicslice.SliceStateQueued},
		{name: "unqueued and unstarted", epic: tickets.Epic{Tickets: []tickets.Ticket{open}}, want: epicslice.SliceStateWaiting},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d := fakeEpics()
			d.Runs = allStarted{}
			d.AutoFFMerge = func(string, tickets.Epic) bool { return !tc.autoOff }
			if tc.delivery != "" {
				d.Delivery = func(string) string { return tc.delivery }
			}
			if tc.queued {
				d.Queue = allQueued{}
			}
			s := New(d)
			e := tc.epic
			e.Name = "epic"
			if got := sliceState(s.epicListRow("proj", e, s.newQueueIndex())); got != tc.want {
				t.Errorf("state = %q, want %q", got, tc.want)
			}
		})
	}
}
