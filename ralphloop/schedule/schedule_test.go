package schedule

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
)

func TestFrontier_MixedStatuses(t *testing.T) {
	t.Parallel()
	epic := tickets.Epic{Tickets: []tickets.Ticket{
		{Number: 3, Status: "draft"},
		{Number: 1, Status: "open"},
		{Number: 2, Status: "claimed"},
		{Number: 4, Status: "done"},
		{Number: 5, Status: "paused"},
	}}

	got := Frontier(epic)
	want := []int{1}
	assertNumbers(t, got, want)
}

func TestFrontier_VerifyEntersOnlyAfterCodeReviewDone(t *testing.T) {
	t.Parallel()
	epic := tickets.Epic{Tickets: []tickets.Ticket{
		{Number: 1, Identifier: "01", Status: "done"},
		{Number: 2, Identifier: "02", Type: "code-review", Status: "open"},
		{Number: 3, Identifier: "03", Type: "verify", Status: "open"},
	}}
	if got := Frontier(epic); len(got) != 1 || got[0].Number != 2 {
		t.Fatalf("Frontier = %v, want only the code-review ticket", got)
	}
	epic.Tickets[1].Status = "done"
	if got := Frontier(epic); len(got) != 1 || got[0].Number != 3 {
		t.Fatalf("Frontier = %v, want only the verify ticket once review is done", got)
	}
}

func TestFrontier_VerifyRound1PartsEnterTogetherAfterCodeReview(t *testing.T) {
	t.Parallel()
	epic := tickets.Epic{Tickets: []tickets.Ticket{
		{Number: 2, Identifier: "02", Type: "code-review", Status: "open"},
		{Number: 3, Identifier: "03", Type: "verify", Status: "open"},
		{Number: 4, Identifier: "04", Type: "verify", Status: "open"},
	}}
	assertNumbers(t, Frontier(epic), []int{2})
	epic.Tickets[0].Status = "done"
	assertNumbers(t, Frontier(epic), []int{3, 4})
}

func TestFrontier_AgreesWithRunOrder(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		tickets []tickets.Ticket
		want    []int
	}{
		{"ordinary", []tickets.Ticket{
			{Number: 3, Identifier: "03", Status: "open"},
			{Number: 1, Identifier: "01", Status: "done"},
			{Number: 4, Identifier: "04", Status: "open", BlockedBy: []string{"01"}},
			{Number: 2, Identifier: "02", Status: "open"},
		}, []int{2, 3, 4}},
		{"verify with no code review", []tickets.Ticket{
			{Number: 3, Identifier: "03", Status: "open"},
			{Number: 2, Identifier: "02", Type: "verify", Status: "open"},
		}, []int{2, 3}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			epic := tickets.Epic{Tickets: tc.tickets}
			assertNumbers(t, Frontier(epic), tc.want)
			listed := slices.DeleteFunc(epic.RunOrder(), func(tk tickets.Ticket) bool {
				return !slices.Contains(tc.want, tk.Number)
			})
			assertNumbers(t, listed, tc.want)
		})
	}
}

func TestFrontier_MapEpicHasNone(t *testing.T) {
	t.Parallel()
	epic := tickets.Epic{IsMap: true, Tickets: []tickets.Ticket{{Number: 1, Status: "open"}}}
	assertNumbers(t, Frontier(epic), nil)
}

func TestFrontier_RebasingEpicHasNone(t *testing.T) {
	t.Parallel()
	for _, state := range []string{tickets.RebaseStateRebasing, tickets.RebaseStateFailed} {
		epic := tickets.Epic{RebaseState: state, Tickets: []tickets.Ticket{{Number: 1, Status: "open"}}}
		assertNumbers(t, Frontier(epic), nil)
	}
}

func TestFrontier_BacklogHasNone(t *testing.T) {
	t.Parallel()
	epic := tickets.Epic{IsBacklog: true, Tickets: []tickets.Ticket{{Number: 1, Status: "open"}}}
	assertNumbers(t, Frontier(epic), nil)
}

func TestFrontier_PartiallyBlockedIsExcluded(t *testing.T) {
	t.Parallel()
	epic := tickets.Epic{Tickets: []tickets.Ticket{
		{Number: 1, BlockedBy: []string{"2", "3"}},
		{Number: 2, Status: "done"},
		{Number: 3, Status: "open"}, // still open, so 1 stays blocked
	}}

	got := Frontier(epic)
	assertNumbers(t, got, []int{3})
}

func TestFrontier_ClaimedAndDoneExcluded(t *testing.T) {
	t.Parallel()
	epic := tickets.Epic{Tickets: []tickets.Ticket{
		{Number: 1, Status: "claimed"},
		{Number: 2, Status: "done"},
		{Number: 6, Status: "done", Commitless: true},
		{Number: 8, Status: "paused"},
		{Number: 9, Status: "open"},
	}}

	got := Frontier(epic)
	assertNumbers(t, got, []int{9})
}

func TestFrontier_OrderedByTicketNumber(t *testing.T) {
	t.Parallel()
	epic := tickets.Epic{Tickets: []tickets.Ticket{
		{Number: 5, Status: "open"},
		{Number: 1, Status: "open"},
		{Number: 3, Status: "open"},
	}}

	got := Frontier(epic)
	assertNumbers(t, got, []int{1, 3, 5})
}

func TestFrontier_BlockerChain(t *testing.T) {
	t.Parallel()
	// 1 <- 2 <- 3: only 1 is unblocked until each link resolves in turn.
	epic := tickets.Epic{Tickets: []tickets.Ticket{
		{Number: 1, Status: "open"},
		{Number: 2, Status: "open", BlockedBy: []string{"1"}},
		{Number: 3, Status: "open", BlockedBy: []string{"2"}},
	}}
	assertNumbers(t, Frontier(epic), []int{1})

	epic.Tickets[0].Status = "done"
	assertNumbers(t, Frontier(epic), []int{2})

	epic.Tickets[1].Status = "done"
	assertNumbers(t, Frontier(epic), []int{3})
}

// TestFrontier_NoStatusIsNotSchedulable pins the contraction's central
// safety property: status is required, so a ticket with none is an error
// rather than an open ticket an agent can be handed.
func TestFrontier_NoStatusIsNotSchedulable(t *testing.T) {
	t.Parallel()
	epic := tickets.Epic{Tickets: []tickets.Ticket{{Number: 1}}}
	assertNumbers(t, Frontier(epic), nil)
}

func TestFrontier_EmptyEpic(t *testing.T) {
	t.Parallel()
	got := Frontier(tickets.Epic{})
	if len(got) != 0 {
		t.Errorf("Frontier(empty epic) = %v, want empty", got)
	}
}

// TestFrontier_AgainstFixtureEpicDirectory exercises Frontier end-to-end
// through tickets.Load against real files on disk, not just in-memory Epic
// literals, per the ticket's "fully unit-testable against fixture ticket
// directories" requirement.
func TestFrontier_AgainstFixtureEpicDirectory(t *testing.T) {
	t.Parallel()
	scratchDir := t.TempDir()
	issuesDir := filepath.Join(scratchDir, "my-epic", "issues")
	if err := os.MkdirAll(issuesDir, 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	testutil.EnsureEpicTicketMD(t, filepath.Dir(issuesDir))

	files := map[string]string{
		"01-first.md":       "---\nid: \"01\"\nstatus: open\ntype: implement\n---\n# First\n",
		"02-second.md":      "---\nid: \"02\"\nstatus: open\ntype: implement\nblocked_by: [\"01\"]\n---\n# Second\n",
		"03-third.md":       "---\nid: \"03\"\nstatus: open\ntype: implement\n---\n# Third\n",
		"04-fourth.md":      "---\nid: \"04\"\nstatus: claimed\ntype: implement\n---\n# Fourth\n",
		"05-fifth.md":       "---\nid: \"05\"\nstatus: done\ntype: implement\n---\n# Fifth\n",
		"06-blocked-off.md": "---\nid: \"06\"\nstatus: open\ntype: implement\nblocked_by: [\"04\"]\n---\n# Blocked off\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(issuesDir, name), []byte(content), 0644); err != nil {
			t.Fatalf("WriteFile %s: %v", name, err)
		}
	}

	epics, err := tickets.Load(scratchDir)
	if err != nil {
		t.Fatalf("tickets.Load: %v", err)
	}
	if len(epics) != 1 {
		t.Fatalf("tickets.Load returned %d epics, want 1", len(epics))
	}

	got := Frontier(epics[0])
	// 02 stays blocked (its blocker 01 is open, not done); 03 is open with no
	// blockers; 04/claimed, 05/done, and 06 (blocked on the claimed 04) are
	// all excluded.
	assertNumbers(t, got, []int{1, 3})
}

func TestFrontier_DraftIsExcluded(t *testing.T) {
	t.Parallel()
	epic := tickets.Epic{Tickets: []tickets.Ticket{
		{Number: 1, Status: "draft"},
		{Number: 2, Status: "open"},
	}}

	assertNumbers(t, Frontier(epic), []int{2})
}

func TestFrontier_TicketBlockedOnDraftStaysBlocked(t *testing.T) {
	t.Parallel()
	epic := tickets.Epic{Tickets: []tickets.Ticket{
		{Number: 1, Status: "draft"},
		{Number: 2, Status: "open", BlockedBy: []string{"1"}},
	}}

	if got := Frontier(epic); len(got) != 0 {
		t.Fatalf("Frontier() = %v, want empty: a draft blocker is not done", numbers(got))
	}
}

func TestTicketVerdict_TicketHeldByItsEpicNamesTheBlockerEpic(t *testing.T) {
	t.Parallel()
	epic := tickets.Epic{
		UnreleasedBlockers: []string{"dep-a", "dep-b"},
		Tickets:            []tickets.Ticket{{Number: 1, Status: "open"}},
	}
	d := TicketVerdict(epic, WholeEpicScope(), epic.Tickets[0], false, false)
	if d.Decision != runlog.DecisionBlocked || d.Reason != "dep-a, dep-b" {
		t.Errorf("verdict = %q %q, want blocked by %q", d.Decision, d.Reason, "dep-a, dep-b")
	}
}

func assertNumbers(t *testing.T, got []tickets.Ticket, want []int) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d tickets %v, want %d %v", len(got), numbers(got), len(want), want)
	}
	for i, n := range want {
		if got[i].Number != n {
			t.Fatalf("got %v, want %v", numbers(got), want)
		}
	}
}

func numbers(ts []tickets.Ticket) []int {
	ns := make([]int, len(ts))
	for i, t := range ts {
		ns[i] = t.Number
	}
	return ns
}
