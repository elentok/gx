package prstate

import (
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

func TestActions_AttachPROnlyOnTheDetailOfAnEligibleEpic(t *testing.T) {
	t.Parallel()
	root := queue.RootRef{Project: "proj", Epic: "epic"}
	cases := []struct {
		name     string
		root     queue.RootRef
		e        tickets.Epic
		state    wire.EpicListState
		delivery string
		want     bool
	}{
		{"awaiting pr", root, tickets.Epic{}, wire.EpicListAwaitingPR, "pr", true},
		{"ready", root, tickets.Epic{}, wire.EpicListReady, "pr", true},
		{"running", root, tickets.Epic{}, wire.EpicListRunning, "pr", true},
		{"paused", root, tickets.Epic{}, wire.EpicListPaused, "pr", true},
		{"pr text failed", root, tickets.Epic{}, wire.EpicListPRTextFailed, "pr", true},
		{"merge project", root, tickets.Epic{}, wire.EpicListAwaitingPR, "merge", false},
		{"one-off", queue.RootRef{Project: "proj", Epic: queue.OneOffsEpic}, tickets.Epic{}, wire.EpicListRunning, "pr", false},
		{"map", root, tickets.Epic{IsMap: true}, wire.EpicListRunning, "pr", false},
		{"backlog", root, tickets.Epic{IsBacklog: true}, wire.EpicListRunning, "pr", false},
		{"initiative", root, tickets.Epic{IsInitiative: true}, wire.EpicListRunning, "pr", false},
		{"draft", root, tickets.Epic{Status: string(schema.StatusDraft)}, wire.EpicListRunning, "pr", false},
		{"has a pr", root, tickets.Epic{PRNumber: 5}, wire.EpicListPROpen, "pr", false},
		{"merged", root, tickets.Epic{MergedAt: time.Unix(1, 0)}, wire.EpicListRunning, "pr", false},
	}
	attaches := func(a wire.CardAction) bool { return a.Kind == wire.CardActionAttachPR }
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var info *wire.PRInfo
			if tc.e.PRNumber != 0 {
				info = &wire.PRInfo{Number: tc.e.PRNumber}
			}
			detail := Actions(tc.root, tc.e, tc.state, tc.delivery, info, true)
			if got := slices.ContainsFunc(detail, attaches); got != tc.want {
				t.Errorf("detail actions = %v, want attach-pr %v", detail, tc.want)
			}
			if row := Actions(tc.root, tc.e, tc.state, tc.delivery, info, false); slices.ContainsFunc(row, attaches) {
				t.Errorf("row actions = %v, want no attach-pr", row)
			}
		})
	}
}

func TestActions_NoneOnAOneOff(t *testing.T) {
	t.Parallel()
	root := queue.RootRef{Project: "p", Epic: queue.OneOffsEpic}
	if got := Actions(root, tickets.Epic{}, wire.EpicListAwaitingPR, "pr", nil, true); got != nil {
		t.Errorf("one-off actions = %v", got)
	}
}
