package mockapprovals

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

func valued(mockValue, builtValue string) Approval {
	a := approval
	a.MockValue, a.BuiltValue = mockValue, builtValue
	return a
}

func backed(t *testing.T, path string) []Approval {
	t.Helper()
	evs, err := ticketlog.ReadLog(path)
	if err != nil {
		t.Fatal(err)
	}
	return Backed(body(t, path), evs)
}

func TestWrite_ValuesRoundTrip(t *testing.T) {
	path := fixture(t)
	a := valued(`a | "b" \x7c`, "c\nd")
	if err := Write(path, a, ticketlog.SourceCLI); err != nil {
		t.Fatal(err)
	}
	if got := backed(t, path); len(got) != 1 || got[0] != a {
		t.Fatalf("Backed = %+v, want %+v", got, a)
	}
	if got := Accepted(body(t, path), nil, nil); len(got) != 0 {
		t.Errorf("Accepted with no event = %+v", got)
	}
}

func TestBacked_ChangedValueIsNotBacked(t *testing.T) {
	path := fixture(t)
	if err := Write(path, valued("red", "blue"), ticketlog.SourceCLI); err != nil {
		t.Fatal(err)
	}
	err := schema.UpdateTicketWithBody(path, func(_ *schema.Ticket, b *string) {
		*b = strings.Replace(*b, `"blue"`, `"green"`, 1)
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := backed(t, path); len(got) != 0 {
		t.Errorf("Backed = %+v, want none", got)
	}
}

func TestWrite_OtherValuesAreNotADuplicate(t *testing.T) {
	path := fixture(t)
	for _, a := range []Approval{valued("red", "blue"), valued("red", "green")} {
		if err := Write(path, a, ticketlog.SourceCLI); err != nil {
			t.Fatal(err)
		}
	}
	if got := backed(t, path); len(got) != 2 {
		t.Errorf("Backed = %+v, want both", got)
	}
	if err := Write(path, valued("red", "blue"), ticketlog.SourceCLI); !errors.Is(err, ErrDuplicate) {
		t.Errorf("exact repeat = %v, want ErrDuplicate", err)
	}
}

func TestApprover_MatchesValues(t *testing.T) {
	tests := []struct {
		name                  string
		property              string
		mockValue, builtValue string
		gotMock, gotBuilt     string
		want                  bool
	}{
		{"same values", "color", "red", "blue", "red", "blue", true},
		{"other built value", "color", "red", "blue", "red", "green", false},
		{"other mock value", "color", "red", "blue", "pink", "blue", false},
		{"position 1px off", "box-x", "10px", "20px", "11px", "19px", true},
		{"position 2px off", "box-x", "10px", "20px", "10px", "22px", false},
		{"size 1px off", "width", "10px", "20px", "10px", "21px", false},
		{"box 1px off", "box", "10px 10px", "20px 10px", "10px 10px", "21px 10px", false},
		{"inner position 1px off", "div[1] box-x", "10px", "20px", "10px", "21px", false},
		{"old line without values", "color", "", "", "red", "blue", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := fixture(t)
			a := valued(tt.mockValue, tt.builtValue)
			a.Property = tt.property
			if err := Write(path, a, ticketlog.SourceCLI); err != nil {
				t.Fatal(err)
			}
			d := mockreview.Difference{Part: a.Part, Property: a.Property, MockValue: tt.gotMock, BuiltValue: tt.gotBuilt}
			if got := Approver(path)(body(t, path), a.Mock, a.State, d); got != tt.want {
				t.Errorf("approved = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseLine_OldFiveFieldLine(t *testing.T) {
	got, ok := parseLine(approval.Line())
	if !ok || got != approval || strings.Count(approval.Line(), " | ") != 4 {
		t.Errorf("parseLine(%q) = %+v, %v", approval.Line(), got, ok)
	}
}

func TestFork_CopyKeepsValues(t *testing.T) {
	f := newForkFixture(t)
	a := f.approval
	a.MockValue, a.BuiltValue = "4px", "0px"
	if err := Write(f.orig, a, ticketlog.SourceCLI); err != nil {
		t.Fatal(err)
	}
	child := f.child(t, "03")
	// err is checked, so only an explicit hand-over moves it.
	if err := HandOver(f.project, "wt", origAddr, f.orig, "proj:epic/03", child, f.mock, "err", f.read); err != nil {
		t.Fatal(err)
	}
	evs, err := ticketlog.ReadLog(child)
	if err != nil {
		t.Fatal(err)
	}
	got := Accepted(body(t, child), evs, f.read)
	if len(got) != 2 || !slices.Contains(got, a) {
		t.Errorf("child approvals = %+v, want the valueless one and %+v", got, a)
	}
}

func TestFork_KeepsOldFormUnitsOfChild(t *testing.T) {
	f := newForkFixture(t)
	child := f.child(t, "03")
	if err := schema.UpdateTicketWithBody(child, func(_ *schema.Ticket, b *string) {
		addLines(b, mockCheckHeading, []string{"- Mock file: `" + f.mock + "`", "- States: `up` at 390px", "- Parts this ticket builds: `pill`"})
	}); err != nil {
		t.Fatal(err)
	}
	if err := HandOver(f.project, "wt", origAddr, f.orig, "proj:epic/03", child, f.mock, "err", f.read); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, u := range mockmisses.Units(f.project, body(t, child)) {
		got = append(got, u.State)
	}
	if want := []string{"up", "err"}; !slices.Equal(got, want) {
		t.Errorf("child states = %v, want %v", got, want)
	}
}

func TestApproveAnswer_StoresTheRecordedValues(t *testing.T) {
	path := writeTicket(t, answerBody)
	screen := mockreview.Screen{File: "/m/a.html", State: "default", Width: "390"}
	err := mockreview.Update(filepath.Dir(filepath.Dir(path)), func(d *mockreview.Data) error {
		d.SetMeasurement(mockreview.Measurement{GroupScreen: mockreview.GroupScreen{Screen: screen, Differences: []mockreview.Difference{
			{Part: "badge", Property: "color", MockValue: "red", BuiltValue: "blue"},
			{Part: "badge", Property: "color", MockValue: "red", BuiltValue: "green"},
		}}})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	seq := ask(t, path, diffBlock)
	answer(t, path, seq, ticketlog.SourceWeb, "yes", false)
	if err := ApproveAnswer(path, seq); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, a := range backed(t, path) {
		got = append(got, a.MockValue+"/"+a.BuiltValue)
	}
	if !slices.Equal(got, []string{"red/blue", "red/green"}) {
		t.Errorf("approved values = %v", got)
	}
}
