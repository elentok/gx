package mockresults

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/schema"
)

// A verify row reads the values of its fail from the stored measurement, so an
// approval for other values does not settle it.
func TestVerifyRow_ApprovalSeesTheRecordedValues(t *testing.T) {
	f := verifyFixture(t)
	screen := mockreview.Screen{File: f.mock, State: "down", Width: "390"}
	err := mockreview.Update(filepath.Join(f.project, "demo"), func(d *mockreview.Data) error {
		d.SetMeasurement(mockreview.Measurement{GroupScreen: mockreview.GroupScreen{Screen: screen,
			Differences: []mockreview.Difference{{Part: "pill", Property: "color", MockValue: "red", BuiltValue: "blue"}}}})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var seen []string
	o := f.options("fail")
	o.Part, o.Note, o.Terminal = "pill", "pill color", true
	o.Approved = func(_, _, _ string, d mockreview.Difference) bool {
		seen = append(seen, d.MockValue+"/"+d.BuiltValue)
		return false
	}
	for _, part := range []string{"strip", "strip2"} {
		if err := f.record(t, part, "pass", ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := Add(o); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(seen, []string{"red/blue"}) {
		t.Errorf("the approver saw %v, want [red/blue]", seen)
	}
}

// verifyFixture is perStateCheck's implement ticket 02 (down: pill, strip), a
// second implement ticket 04 (down: strip2) and a verify ticket 03 with the
// Mock states unit "down".
func verifyFixture(t *testing.T) fixture {
	t.Helper()
	f := newFixture(t, perStateCheck)
	testutil.WriteFile(t, f.project, "demo/issues/04-t.md",
		"---\nid: \"04\"\nstatus: claimed\ntype: implement\n---\n\n# T\n\n## Mock check\n\n- "+f.mock+", down, 390px, parts: strip2\n")
	testutil.WriteFile(t, f.project, "demo/issues/03-v.md",
		"---\nid: \"03\"\nstatus: claimed\ntype: verify\n---\n\n# V\n\n## Stories\n\n"+schema.StoriesSection([]string{"Mock states: down"})+"\n")
	f.ticket = filepath.Join(f.project, "demo", "issues", "03-v.md")
	// An implement ticket of another epic must not widen the allowed parts.
	testutil.WriteFile(t, f.project, "other/issues/01-t.md",
		"---\nid: \"01\"\nstatus: claimed\ntype: implement\n---\n\n# T\n\n## Mock check\n\n- "+f.mock+", down, 390px, parts: foreign\n")
	return f
}

func (f fixture) record(t *testing.T, part, verdict, note string, approved ...string) error {
	t.Helper()
	o := f.options(verdict)
	o.Part, o.Note = part, note
	// Add takes a pass or a fail only for a terminal mock; the row rule is the same.
	o.Terminal = verdict != "unchecked"
	if verdict == "pass" {
		o.PNGs = []string{writeTestPNG(t, 32), writeTestPNG(t, 32)}
	}
	o.Approved = func(_, _, _ string, d mockreview.Difference) bool {
		return slices.Contains(approved, d.Part+" "+d.Property)
	}
	return Add(o)
}

func TestVerifyRow_RefusesPartsOutsideTheSlice(t *testing.T) {
	f := verifyFixture(t)
	for _, part := range []string{"nope", "foreign"} {
		err := f.record(t, part, "unchecked", "why")
		if err == nil || !strings.Contains(err.Error(), "allowed parts: pill, strip, strip2") {
			t.Errorf("part %q: err = %v, want the allowed parts named", part, err)
		}
	}
	if got := schema.Section(f.body(t), Heading); got != "" {
		t.Errorf("a refused part was recorded: %q", got)
	}
}

func TestVerifyRow_SettlesOnTheLastPartAndRewritesOnReRecord(t *testing.T) {
	f := verifyFixture(t)
	head, err := git.RevParse(f.repo, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	label := schema.MockRowLabel(f.mock, "down", "390")
	settled := func() (results, verified string) {
		b := schema.ParseBody(f.body(t))
		return schema.Section(b, schema.ResultsHeading), schema.Section(b, schema.VerifiedHeading)
	}
	for _, part := range []string{"pill", "strip"} {
		if err := f.record(t, part, "pass", ""); err != nil {
			t.Fatal(err)
		}
	}
	if results, verified := settled(); results != "" || verified != "" {
		t.Fatalf("row settled before its last part: %q %q", results, verified)
	}
	if err := f.record(t, "strip2", "pass", ""); err != nil {
		t.Fatal(err)
	}
	results, verified := settled()
	if want := "- " + label + ": pass, 3 parts recorded"; results != want {
		t.Errorf("Results = %q, want %q", results, want)
	}
	if want := "- Mock states: down — pass @ " + head; verified != want {
		t.Errorf("Verified = %q, want %q", verified, want)
	}

	if err := f.record(t, "pill", "fail", "pill colour"); err != nil {
		t.Fatal(err)
	}
	if results, _ := settled(); results != "- "+label+": fail, pill colour" {
		t.Errorf("an unapproved fail left Results = %q, want a fail", results)
	}
	if err := f.record(t, "pill", "fail", "pill colour", "pill colour"); err != nil {
		t.Fatal(err)
	}
	if results, _ := settled(); !strings.HasPrefix(results, "- "+label+": pass") {
		t.Errorf("an approved fail left Results = %q, want a pass", results)
	}
}

func TestVerifyRow_ImplementResultDoesNotSettle(t *testing.T) {
	f := verifyFixture(t)
	impl := f.options("unchecked")
	impl.TicketPath, impl.Note = filepath.Join(f.project, "demo", "issues", "02-t.md"), "why"
	if err := Add(impl); err != nil {
		t.Fatal(err)
	}
	b := schema.ParseBody(f.body(t))
	if schema.Section(b, schema.ResultsHeading) != "" || schema.Section(b, Heading) != "" {
		t.Errorf("an implement ticket's result reached the verify ticket:\n%s", b)
	}
}
