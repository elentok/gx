package mockgate_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/elentok/gx/ralphloop/mockgate"
)

func rec(ticket, part, verdict string, fresh bool, diffs ...string) mockgate.Recorded {
	return mockgate.Recorded{Ticket: ticket, Part: part, Verdict: verdict, Fresh: fresh, Diffs: diffs}
}

func row(label string, recorded ...mockgate.Recorded) mockgate.Row {
	return mockgate.Row{Label: label, Allowed: []string{"p"}, Recorded: recorded}
}

func twelveRows(verdict func(i int) mockgate.Recorded) []mockgate.Row {
	var rows []mockgate.Row
	for i := range 12 {
		rows = append(rows, row(fmt.Sprintf("row%02d", i), verdict(i)))
	}
	return rows
}

func TestUnsettled_SliceVerifyDefectPair(t *testing.T) {
	defective := twelveRows(func(i int) mockgate.Recorded {
		switch {
		case i < 2:
			return rec("11", "p", "pass", true)
		case i < 11:
			return rec("11", "p", "fail", true, "x color")
		}
		return rec("11", "p", "unchecked", true)
	})
	v := mockgate.Unsettled(mockgate.Input{Rows: defective})
	if len(v.Open) != 10 {
		t.Fatalf("open rows = %d, want 10", len(v.Open))
	}
	msg := mockgate.BlockMessage(v, "gx:e/11")
	for i := 2; i < 12; i++ {
		if !strings.Contains(msg, fmt.Sprintf("row%02d", i)) {
			t.Errorf("message does not name row%02d", i)
		}
	}
	if !strings.Contains(msg, "gx tickets mock add gx:e/11") {
		t.Errorf("message does not name mock add:\n%s", msg)
	}

	fixed := twelveRows(func(int) mockgate.Recorded { return rec("11", "p", "pass", true) })
	if v := mockgate.Unsettled(mockgate.Input{Rows: fixed}); len(v.Open) != 0 {
		t.Fatalf("fixed input is open: %+v", v.Open)
	}
}

func TestBlockMessage_AsksForUnapprovedFailOnEveryBlock(t *testing.T) {
	v := mockgate.Unsettled(mockgate.Input{Rows: []mockgate.Row{row("r", rec("11", "p", "fail", true, "p color"))}})
	first := mockgate.BlockMessage(v, "a")
	last := mockgate.BlockMessage(v, "a")
	for _, msg := range []string{first, last} {
		if !strings.Contains(msg, "`gx tickets ask`") || !strings.Contains(msg, "unapproved fail") {
			t.Errorf("message lacks the ask instruction:\n%s", msg)
		}
	}
}

func TestUnsettled_ChildTicketSkipsGate(t *testing.T) {
	rows := []mockgate.Row{row("r", rec("11", "p", "unchecked", true))}
	if v := mockgate.Unsettled(mockgate.Input{Rows: rows, HasChild: true}); len(v.Open) != 0 {
		t.Fatalf("a round with a child ticket was gated: %+v", v.Open)
	}
	if v := mockgate.Unsettled(mockgate.Input{Rows: rows}); len(v.Open) != 1 {
		t.Fatalf("a round with no live child was not gated")
	}
}

func TestUnsettled_Freshness(t *testing.T) {
	rows := []mockgate.Row{
		row("fresh", rec("part", "p", "pass", true)),
		row("stale", rec("part", "p", "pass", false)),
		row("missing"),
	}
	v := mockgate.Unsettled(mockgate.Input{Rows: rows})
	var got []string
	for _, o := range v.Open {
		got = append(got, o.Label)
	}
	if strings.Join(got, ",") != "stale,missing" {
		t.Fatalf("open = %v, want [stale missing]", got)
	}
	if !strings.Contains(v.Open[0].Reasons[0], "stale") {
		t.Errorf("reason = %q", v.Open[0].Reasons[0])
	}
}

func TestUnsettled_ApprovalComesFromTheRecordingTicket(t *testing.T) {
	rows := []mockgate.Row{row("r", rec("collect", "p", "fail", true, "p color"))}
	approve := func(ticket string) mockgate.Input {
		return mockgate.Input{
			Rows:      rows,
			Implement: map[string]bool{"impl": true},
			Approvals: []mockgate.Approval{{Ticket: ticket, Diff: "p color"}},
		}
	}
	if v := mockgate.Unsettled(approve("collect")); len(v.Open) != 0 {
		t.Errorf("an approval in the recording ticket did not settle: %+v", v.Open)
	}
	if v := mockgate.Unsettled(approve("impl")); len(v.Open) != 1 || !v.Open[0].Unapproved {
		t.Errorf("an approval in an implement ticket settled the row: %+v", v.Open)
	}
}

func TestUnsettled_RemovedUnitDropsRow(t *testing.T) {
	gone := mockgate.Row{Label: "gone", Recorded: []mockgate.Recorded{rec("11", "p", "fail", true, "p color")}}
	kept := mockgate.Row{Label: "kept", Allowed: []string{"a", "b"}, Recorded: []mockgate.Recorded{rec("11", "a", "pass", true)}}
	v := mockgate.Unsettled(mockgate.Input{Rows: []mockgate.Row{gone, kept}})
	if len(v.Removed) != 1 || !strings.Contains(v.Removed[0], "gone") {
		t.Fatalf("removed = %v", v.Removed)
	}
	if len(v.Open) != 1 || v.Open[0].Label != "kept" {
		t.Fatalf("open = %+v, want only kept", v.Open)
	}
	if !strings.Contains(mockgate.BlockMessage(v, "a"), "gone") {
		t.Errorf("message does not name the removal")
	}
}

func TestUnsettled_ImplementResultNeverSettles(t *testing.T) {
	rows := []mockgate.Row{row("r", rec("impl", "p", "pass", true))}
	v := mockgate.Unsettled(mockgate.Input{Rows: rows, Implement: map[string]bool{"impl": true}})
	if len(v.Open) != 1 {
		t.Fatalf("an implement ticket's pass settled the row")
	}
}
