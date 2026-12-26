package mockapprovals

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

var approval = Approval{Mock: "/p/m.html", State: "empty", Part: "card", Property: "border-radius", Citation: "ticket proj:map/02"}

func fixture(t *testing.T) string {
	t.Helper()
	return writeTicket(t, "# First\n")
}

// writeTicket writes an open ticket with body. servertest cannot be used here:
// server/ticketops imports this package.
func writeTicket(t *testing.T, body string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "proj", "epic-a", "issues")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "01-first.md")
	if err := os.WriteFile(path, []byte("---\nid: \"01\"\nstatus: open\ntype: implement\n---\n"+body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func body(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestWrite_AddsLineAndEventThatRoundTrip(t *testing.T) {
	path := fixture(t)
	if err := Write(path, approval, ticketlog.SourceCLI); err != nil {
		t.Fatal(err)
	}
	evs, err := ticketlog.ReadLog(path)
	if err != nil || len(evs) != 1 || evs[0].Type != ticketlog.EventMockApproval || evs[0].Summary != approval.Key() || evs[0].Note != approval.Citation {
		t.Fatalf("events = %+v, %v", evs, err)
	}
	if got := Backed(body(t, path), evs); len(got) != 1 || got[0] != approval {
		t.Errorf("Backed = %+v", got)
	}
	if err := Write(path, approval, ticketlog.SourceCLI); !errors.Is(err, ErrDuplicate) {
		t.Errorf("second write = %v, want ErrDuplicate", err)
	}
	if evs, _ := ticketlog.ReadLog(path); len(evs) != 1 {
		t.Errorf("a refused duplicate logged %d events", len(evs))
	}
}

func TestWrite_FailedEventWriteLeavesNoLine(t *testing.T) {
	path := fixture(t)
	old := appendEvent
	appendEvent = func(string, ticketlog.LogEvent) error { return errors.New("disk full") }
	t.Cleanup(func() { appendEvent = old })
	if err := Write(path, approval, ticketlog.SourceCLI); err == nil {
		t.Fatal("write succeeded")
	}
	if strings.Contains(body(t, path), Heading) {
		t.Errorf("a line was written:\n%s", body(t, path))
	}
}

func TestBacked_HandWrittenLineHasNoEvent(t *testing.T) {
	path := fixture(t)
	err := schema.UpdateTicketWithBody(path, func(_ *schema.Ticket, b *string) {
		*b = schema.SetSection(*b, Heading, approval.Line())
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := Backed(body(t, path), nil); len(got) != 0 {
		t.Errorf("Backed = %+v, want none", got)
	}
}

func TestKept(t *testing.T) {
	screen := func(state, width string) mockreview.Screen {
		return mockreview.Screen{File: state + ".html", State: state, Width: width}
	}
	keptOn, fixedOn, third := screen("a", "390"), screen("b", "1280"), screen("c", "390")
	diff := mockreview.Difference{Part: "card", Property: "color", MockValue: "grey", BuiltValue: "red"}
	approval := mockreview.Approval{Screen: keptOn, Part: "card", Property: "color", MockValue: "grey", BuiltValue: "red"}
	fixRound := func(number int, finished bool) mockreview.Round {
		return mockreview.Round{
			Number: number, Finished: finished,
			Groups:  []mockreview.Group{{ID: "g1", Screens: []mockreview.GroupScreen{{Screen: fixedOn, Differences: []mockreview.Difference{diff}}}}},
			Answers: []mockreview.Answer{{Group: "g1", Choice: mockreview.FixBuild}},
		}
	}
	other := func(change func(*mockreview.Difference)) mockreview.Difference {
		d := diff
		change(&d)
		return d
	}
	kept := mockreview.Data{Approvals: []mockreview.Approval{approval}}
	both := mockreview.Data{Approvals: kept.Approvals, Rounds: []mockreview.Round{fixRound(1, true)}}
	later := mockreview.Data{Approvals: kept.Approvals, Rounds: []mockreview.Round{{Number: 1, Finished: true}, fixRound(2, true)}}
	draft := mockreview.Data{Approvals: kept.Approvals, Rounds: []mockreview.Round{fixRound(1, false)}}
	element := mockreview.Data{Approvals: []mockreview.Approval{
		{Screen: keptOn, Part: "card", Property: "b[1]", MockValue: "present", BuiltValue: "absent"},
	}}

	for name, tc := range map[string]struct {
		data   mockreview.Data
		screen mockreview.Screen
		diff   mockreview.Difference
		want   bool
	}{
		"another state, file and width": {kept, third, diff, true},
		"another value":                 {kept, third, other(func(d *mockreview.Difference) { d.BuiltValue = "blue" }), false},
		"another element path":          {kept, third, other(func(d *mockreview.Difference) { d.Property = "b[1] color" }), false},
		"kept here, fixed elsewhere":    {both, keptOn, diff, true},
		"fixed here, kept elsewhere":    {both, fixedOn, diff, false},
		"kept and fixed, third screen":  {both, third, diff, false},
		"answers in different rounds":   {later, third, diff, false},
		"a fix not yet finished":        {draft, third, diff, true},
		"element words":                 {element, keptOn, mockreview.Difference{Part: "card", Property: "b[1]", MockValue: "Archive", BuiltValue: "absent"}, false},
	} {
		if got := Kept(tc.data, tc.screen, tc.diff); got != tc.want {
			t.Errorf("%s: Kept = %v, want %v", name, got, tc.want)
		}
	}
}

func TestUsed(t *testing.T) {
	evs := []ticketlog.LogEvent{{Type: ticketlog.EventMockApproval, Question: 4}, {Type: ticketlog.EventMockApproval}}
	if !Used(evs, 4) || Used(evs, 5) || Used(evs, 0) {
		t.Error("Used must match only a non-zero answered seq")
	}
}
