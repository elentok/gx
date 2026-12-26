package mockresults

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/mockmisses"
)

func (f fixture) measured(results ...Measured) MeasuredOptions {
	return MeasuredOptions{
		TicketPath: f.ticket, WorktreeDir: f.repo, ProjectDir: f.project,
		Mock: f.mock, State: "down", Width: "390px", Results: results,
	}
}

func TestAddMeasured_WritesEachVerdict(t *testing.T) {
	f := newFixture(t, perStateCheck)
	err := AddMeasured(f.measured(
		Measured{Part: "pill", Verdict: "fail", Differences: []Difference{{"pill", "color"}, {"pill", "div[1] element"}}},
		Measured{Part: "strip", Verdict: "unchecked", Reason: "did not open"},
	))
	if err != nil {
		t.Fatal(err)
	}
	// A later run replaces the line of its unit.
	if err := AddMeasured(f.measured(Measured{Part: "strip", Verdict: "pass"})); err != nil {
		t.Fatal(err)
	}
	var got []string
	for line := range strings.Lines(f.body(t)) {
		if r, ok := ParseLine(line); ok {
			got = append(got, r.Width+" "+r.Part+" "+r.Verdict+" "+r.Note)
			if !strings.HasPrefix(r.Binding, "web:") || r.MockHash == "" {
				t.Errorf("line is not bound: %q", line)
			}
		}
	}
	want := []string{"390 pill fail pill color; pill div[1] element", "390 strip pass "}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lines = %q, want %q", got, want)
	}
}

func TestAddMeasured_SettlesVerifyRow(t *testing.T) {
	f := verifyFixture(t)
	err := AddMeasured(f.measured(
		Measured{Part: "pill", Verdict: "pass"},
		Measured{Part: "strip", Verdict: "pass"},
		Measured{Part: "strip2", Verdict: "pass"},
	))
	if err != nil {
		t.Fatal(err)
	}
	if body := f.body(t); !strings.Contains(body, "## Verified") {
		t.Errorf("row is not settled:\n%s", body)
	}
}

func TestAddMeasured_Refusals(t *testing.T) {
	cases := []struct {
		name   string
		verify bool
		result Measured
		want   string
	}{
		{"a part no implement ticket lists", true, Measured{Part: "foreign", Verdict: "pass"}, "foreign"},
		{"a fail with no difference", false, Measured{Part: "pill", Verdict: "fail"}, "difference"},
		{"an unchecked with no reason", false, Measured{Part: "pill", Verdict: "unchecked"}, "reason"},
		{"an unknown verdict", false, Measured{Part: "pill", Verdict: "ok"}, "verdict"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t, perStateCheck)
			if c.verify {
				f = verifyFixture(t)
			}
			before := f.body(t)
			err := AddMeasured(f.measured(c.result))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("error = %v, want one naming %q", err, c.want)
			}
			if f.body(t) != before {
				t.Error("a refused write changed the ticket")
			}
		})
	}
}

func TestAddMeasured_RefusesNoFixtureProject(t *testing.T) {
	f := newFixture(t, perStateCheck)
	o := f.measured(Measured{Part: "pill", Verdict: "pass"})
	testutil.GitOutput(t, f.repo, "rm", "-rq", "testutil")
	testutil.GitOutput(t, f.repo, "commit", "-m", "drop fixture")
	if err := AddMeasured(o); err == nil || !strings.Contains(err.Error(), "no gx fixture") {
		t.Errorf("error = %v, want the no-fixture refusal", err)
	}
}

func TestCheckUnits_AMockReviewTicketListsTheEpicsUnits(t *testing.T) {
	f := verifyFixture(t)
	raw, err := os.ReadFile(f.ticket)
	if err != nil {
		t.Fatal(err)
	}
	review := strings.Replace(string(raw), "type: verify", "type: mock-review", 1)
	if err := os.WriteFile(f.ticket, []byte(review), 0o644); err != nil {
		t.Fatal(err)
	}

	got, _, err := CheckUnits(f.ticket, f.project)
	if err != nil {
		t.Fatal(err)
	}

	want, err := VerifyUnits(f.ticket, f.project)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) == 0 || !reflect.DeepEqual(got, want) {
		t.Errorf("CheckUnits = %+v, want %+v", got, want)
	}
}

func TestVerifyUnits_MergesImplementTicketsOfTheEpic(t *testing.T) {
	f := verifyFixture(t)
	got, err := VerifyUnits(f.ticket, f.project)
	if err != nil {
		t.Fatal(err)
	}
	want := []mockmisses.Unit{
		{File: f.mock, State: "down", Width: "390", Parts: []string{"pill", "strip", "strip2"}},
		{File: f.mock, State: "up", Width: "390", Parts: []string{"pill"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("VerifyUnits = %+v, want %+v", got, want)
	}
}
