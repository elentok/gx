package mockapprovals

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/tickets/forkprogress"
	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/mockresults"
	"github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

const (
	origAddr = "proj:epic/02"
	citation = "ticket proj:map/05"
	forkMock = `<div data-mock-state="down">d</div><div data-mock-state="up">u</div><div data-mock-state="err">e</div>`
)

// forkFixture is a project (no project.json, so not exempt) with an original
// ticket 02 and a mock file. States: down has pill and strip fresh and card
// missing, up is fully passed, err has a failed (so checked) pill with one
// approved difference.
type forkFixture struct {
	project, mock, orig string
	approval            Approval
}

func newForkFixture(t *testing.T) forkFixture {
	t.Helper()
	old := currentIDs
	currentIDs = func(string) (mockresults.IDs, error) { return mockresults.IDs{Web: "w1"}, nil }
	t.Cleanup(func() { currentIDs = old })

	// A short root: the approval event summary holds the mock path and is capped.
	project, err := os.MkdirTemp("/tmp", "mk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(project) })
	mock := filepath.Join(project, "mocks", "01.html")
	writeFile(t, mock, forkMock)
	result := func(state, part, verdict, note string) string {
		return mockresults.Result{File: mock, State: state, Width: "390", Part: part, Verdict: verdict,
			Binding: "web:w1", MockHash: mockresults.Hashes{}.Of(mock, state, false, nil), Note: note}.Line()
	}
	body := "# T\n\n## Mock check\n\n" +
		fmt.Sprintf("- `%s`, down, 390px, parts: pill, strip, card\n", mock) +
		fmt.Sprintf("- `%s`, up, 390px, parts: pill\n", mock) +
		fmt.Sprintf("- `%s`, err, 390px, parts: pill\n", mock) +
		"\n## Mock results\n\n" + strings.Join([]string{
		result("down", "pill", "pass", ""), result("down", "strip", "pass", ""),
		result("up", "pill", "pass", ""), result("err", "pill", "fail", "pill border-radius"),
	}, "\n") + "\n"
	orig := filepath.Join(project, "epic", "issues", "02-orig.md")
	writeFile(t, orig, "---\nid: \"02\"\nstatus: claimed\ntype: implement\n---\n"+body)
	a := Approval{Mock: mock, State: "err", Part: "pill", Property: "border-radius", Citation: citation}
	if err := Write(orig, a, ticketlog.SourceCLI); err != nil {
		t.Fatal(err)
	}
	return forkFixture{project, mock, orig, a}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (f forkFixture) child(t *testing.T, id string) string {
	t.Helper()
	path := filepath.Join(f.project, "epic", "issues", id+"-child.md")
	writeFile(t, path, fmt.Sprintf("---\nid: %q\nstatus: open\ntype: implement\nparent: \"02\"\n---\n# C\n", id))
	return path
}

func (f forkFixture) read(addr string) ([]ticketlog.LogEvent, error) {
	if addr != origAddr {
		return nil, fmt.Errorf("no ticket %s", addr)
	}
	return ticketlog.ReadLog(f.orig)
}

func (f forkFixture) fork(t *testing.T, child string) {
	t.Helper()
	childAddr := "proj:epic/" + strings.SplitN(filepath.Base(child), "-", 2)[0]
	if err := Fork(f.project, "wt", origAddr, f.orig, childAddr, child, f.read); err != nil {
		t.Fatal(err)
	}
}

// unsettledOf lists the unsettled states of the ticket at path, as "state".
func (f forkFixture) unsettledOf(t *testing.T, path string, ids mockresults.IDs) []string {
	t.Helper()
	body := body(t, path)
	var out []string
	for _, s := range unsettledStates(f.project, "x", body, ids, nil, Removals{}) {
		out = append(out, s.State)
	}
	slices.Sort(out)
	return out
}

// uncheckErr adds a part with no result to "err", so it moves with its approval.
func (f forkFixture) uncheckErr(t *testing.T) {
	t.Helper()
	if err := schema.UpdateTicketWithBody(f.orig, func(_ *schema.Ticket, b *string) {
		*b = strings.Replace(*b, ", err, 390px, parts: pill\n", ", err, 390px, parts: pill, strip\n", 1)
	}); err != nil {
		t.Fatal(err)
	}
}

func TestFork_FailedEventAppendChangesNeitherTicket(t *testing.T) {
	f := newForkFixture(t)
	f.uncheckErr(t)
	child := f.child(t, "03")
	old := appendEvent
	appendEvent = func(string, ticketlog.LogEvent) error { return errors.New("disk full") }
	t.Cleanup(func() { appendEvent = old })
	childBefore, origBefore := body(t, child), body(t, f.orig)

	err := Fork(f.project, "wt", origAddr, f.orig, "proj:epic/03", child, f.read)

	if err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Fatalf("Fork err = %v, want the append failure", err)
	}
	if got := body(t, child); got != childBefore {
		t.Errorf("child changed:\n%s", got)
	}
	if got := body(t, f.orig); got != origBefore {
		t.Errorf("original changed:\n%s", got)
	}
}

func TestFork_FailedParentWritePutsTheChildBack(t *testing.T) {
	f := newForkFixture(t)
	child := f.child(t, "03")
	// A status that the reads ignore and the write's validation refuses.
	writeFile(t, f.orig, strings.Replace(body(t, f.orig), "status: claimed", "status: bogus", 1))
	writeFile(t, child, body(t, child)+"\n## Notes\n\nold text\n")
	childBefore := strings.TrimSpace(schema.ParseBody(body(t, child)))
	states, err := Read(f.project, "wt", origAddr, f.orig, f.read)
	if err != nil {
		t.Fatal(err)
	}

	err = states.Fork().Move("proj:epic/03", child,
		Section{Heading: "Notes", Content: "new text"}, Section{Heading: "Added", Content: "added text"})

	if err == nil {
		t.Fatal("Fork succeeded, want the parent write to fail")
	}
	if got := strings.TrimSpace(schema.ParseBody(body(t, child))); got != childBefore {
		t.Errorf("child = %q, want it as before %q", got, childBefore)
	}
	if strings.Contains(body(t, f.orig), mockresults.HandedPrefix) {
		t.Errorf("original holds a handed line:\n%s", body(t, f.orig))
	}
}

func TestFork_CopiesOnlyUnsettledStatesAndOriginalFinishPasses(t *testing.T) {
	f := newForkFixture(t)
	ids := mockresults.IDs{Web: "w1"}
	if got := f.unsettledOf(t, f.orig, ids); !slices.Equal(got, []string{"down"}) {
		t.Fatalf("original unsettled before the fork = %v, want [down]", got)
	}
	child := f.child(t, "03")
	f.fork(t, child)

	cb := body(t, child)
	check := schema.Section(cb, mockCheckHeading)
	if !strings.Contains(check, ", down, 390px, parts: pill, strip, card") || strings.Contains(check, ", up,") || strings.Contains(check, ", err,") {
		t.Errorf("child mock check:\n%s", check)
	}
	if res := schema.Section(cb, mockresults.Heading); strings.Contains(res, "| up |") || strings.Contains(res, "| err |") {
		t.Errorf("child holds results of settled states:\n%s", res)
	}
	if got := f.unsettledOf(t, f.orig, ids); len(got) != 0 {
		t.Errorf("original unsettled after the fork = %v, want none", got)
	}
	if !mockresults.HandedStates(body(t, f.orig))[mockmisses.StateKey{File: f.mock, State: "down"}] {
		t.Errorf("original does not mark down as handed:\n%s", body(t, f.orig))
	}
}

func TestForkOpen_MovesOnlyStatesWithAnUnapprovedFail(t *testing.T) {
	f := newForkFixture(t)
	fail := func(state, part, note string) string {
		return mockresults.Result{File: f.mock, State: state, Width: "390", Part: part, Verdict: "fail",
			Binding: "web:old", MockHash: "old", Note: note}.Line()
	}
	// "down" gets a stale fail. "err" keeps only its approved fail.
	if err := schema.UpdateTicketWithBody(f.orig, func(_ *schema.Ticket, b *string) {
		addLines(b, mockresults.Heading, []string{fail("down", "card", "card color")})
	}); err != nil {
		t.Fatal(err)
	}
	child := f.child(t, "03")
	open := func() []string {
		t.Helper()
		keys, err := OpenDifferenceKeys(f.project, "wt", origAddr, f.orig, f.read)
		if err != nil {
			t.Fatal(err)
		}
		return keys
	}
	if got, want := open(), []string{f.mock + "|down"}; !slices.Equal(got, want) {
		t.Fatalf("open states = %v, want %v", got, want)
	}
	if err := ForkOpenDifferences(f.project, "wt", origAddr, f.orig, "proj:epic/03", child, f.read); err != nil {
		t.Fatal(err)
	}

	check := schema.Section(body(t, child), mockCheckHeading)
	if !strings.Contains(check, ", down,") || strings.Contains(check, ", up,") || strings.Contains(check, ", err,") {
		t.Errorf("child mock check:\n%s", check)
	}
	handed := mockresults.HandedStates(body(t, f.orig))
	if len(handed) != 1 || !handed[mockmisses.StateKey{File: f.mock, State: "down"}] {
		t.Errorf("handed states = %v, want only down", handed)
	}
	if got := open(); len(got) != 0 {
		t.Errorf("open states after the fork = %v, want none", got)
	}
}

func TestFork_LeavesAnUnreachableStateBehind(t *testing.T) {
	f := newForkFixture(t)
	// "open" has no result, and only the later ticket 09 builds its strip.
	writeFile(t, f.mock, forkMock+`<div data-mock-state="open"><b data-mock-part="pill"></b><i data-mock-part="strip"></i></div>`+
		`<div data-mock-state="open" data-mock-left-out="strip" data-mock-unreachable="true" hidden></div>`)
	if err := schema.UpdateTicketWithBody(f.orig, func(_ *schema.Ticket, b *string) {
		addLines(b, mockCheckHeading, []string{fmt.Sprintf("- `%s`, open, 390px, parts: pill", f.mock)})
	}); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(f.project, "epic", "issues", "09-later.md"),
		"---\nid: \"09\"\nstatus: open\ntype: implement\nblocked_by: [\"02\"]\n---\n# L\n\n## Mock check\n\n"+
			fmt.Sprintf("- `%s`, open, 390px, parts: strip\n", f.mock))

	keys, err := UnsettledKeys(f.project, "wt", origAddr, f.orig, f.read)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{f.mock + "|down"}; !slices.Equal(keyStrings(keys), want) {
		t.Errorf("UnsettledKeys = %v, want %v", keys, want)
	}
	child := f.child(t, "03")
	f.fork(t, child)
	if check := schema.Section(body(t, child), mockCheckHeading); strings.Contains(check, ", open,") {
		t.Errorf("child mock check holds the unreachable state:\n%s", check)
	}
}

func TestForkOpen_ADifferenceKeptInTheReviewIsNotOpen(t *testing.T) {
	for name, tc := range map[string]struct {
		builtNow string
		keptOn   string
		open     bool
	}{
		"same built value":       {builtNow: "red", keptOn: "down"},
		"kept on another screen": {builtNow: "red", keptOn: "up"},
		"another built value":    {builtNow: "blue", keptOn: "down", open: true},
	} {
		t.Run(name, func(t *testing.T) {
			f := newForkFixture(t)
			screen := mockreview.Screen{File: f.mock, State: "down", Width: "390"}
			if err := mockreview.Update(filepath.Join(f.project, "epic"), func(d *mockreview.Data) error {
				d.SetMeasurement(mockreview.Measurement{GroupScreen: mockreview.GroupScreen{
					Screen:      screen,
					Differences: []mockreview.Difference{{Part: "card", Property: "color", MockValue: "grey", BuiltValue: tc.builtNow}},
				}})
				kept := mockreview.Screen{File: f.mock, State: tc.keptOn, Width: "390"}
				d.Approve(mockreview.Approval{Screen: kept, Part: "card", Property: "color", MockValue: "grey", BuiltValue: "red"})
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if err := schema.UpdateTicketWithBody(f.orig, func(_ *schema.Ticket, b *string) {
				addLines(b, mockresults.Heading, []string{mockresults.Result{File: f.mock, State: "down", Width: "390",
					Part: "card", Verdict: "fail", Binding: "web:old", MockHash: "old", Note: "card color"}.Line()})
			}); err != nil {
				t.Fatal(err)
			}

			keys, err := OpenDifferenceKeys(f.project, "wt", origAddr, f.orig, f.read)
			if err != nil {
				t.Fatal(err)
			}
			var want []string
			if tc.open {
				want = []string{f.mock + "|down"}
			}
			if !slices.Equal(keys, want) {
				t.Errorf("OpenDifferenceKeys = %v, want %v", keys, want)
			}
		})
	}
}

func TestFork_PartlySettledStateKeepsFreshResultsThatGoStale(t *testing.T) {
	f := newForkFixture(t)
	child := f.child(t, "03")
	f.fork(t, child)
	cb := body(t, child)
	if n := strings.Count(schema.Section(cb, mockresults.Heading), "| down |"); n != 2 {
		t.Fatalf("child holds %d down results, want 2:\n%s", n, cb)
	}
	freshN := func(web string) (n int) {
		for _, s := range mockresults.Statuses(f.project, "c", cb, mockresults.IDs{Web: web}) {
			if s.Freshness == mockresults.Fresh {
				n++
			}
		}
		return n
	}
	for _, c := range []struct {
		change, mock, web string
		want              int
	}{
		{"nothing", forkMock, "w1", 2},
		{"another state", strings.Replace(forkMock, ">u<", ">changed<", 1), "w1", 2},
		{"tree id", forkMock, "w2", 0},
		{"its state", strings.Replace(forkMock, ">d<", ">changed<", 1), "w1", 0},
	} {
		writeFile(t, f.mock, c.mock)
		if got := freshN(c.web); got != c.want {
			t.Errorf("after a %s change: fresh results in the child = %d, want %d", c.change, got, c.want)
		}
	}
}

func TestFork_TakesAStateWithAnUnapprovedTerminalFail(t *testing.T) {
	f := newForkFixture(t)
	old := currentIDs
	currentIDs = func(string) (mockresults.IDs, error) { return mockresults.IDs{Web: "w1", Whole: "t1"}, nil }
	t.Cleanup(func() { currentIDs = old })
	line := mockresults.Result{File: f.mock, State: "up", Width: "390", Part: "pill", Verdict: "fail",
		Binding: "tree:t1", MockHash: mockresults.Hashes{}.Of(f.mock, "up", true, nil), Note: "pill colour"}.Line()
	if err := schema.UpdateTicketWithBody(f.orig, func(_ *schema.Ticket, b *string) {
		addLines(b, mockresults.Heading, []string{line})
	}); err != nil {
		t.Fatal(err)
	}
	child := f.child(t, "03")
	f.fork(t, child)

	if check := schema.Section(body(t, child), mockCheckHeading); !strings.Contains(check, ", up,") {
		t.Errorf("child mock check lacks up:\n%s", check)
	}
}

func TestFork_ApprovedFailMovesWithItsLineAndCopyEvent(t *testing.T) {
	f := newForkFixture(t)
	if err := Write(f.orig, Approval{Mock: f.mock, State: "up", Part: "pill", Property: "gap", Citation: citation}, ticketlog.SourceCLI); err != nil {
		t.Fatal(err)
	}
	// The approval of the settled state "up" stays behind. A second part with no
	// result makes err unsettled, so it is copied with its approval.
	err := schema.UpdateTicketWithBody(f.orig, func(_ *schema.Ticket, b *string) {
		*b = strings.Replace(*b, ", err, 390px, parts: pill\n", ", err, 390px, parts: pill, strip\n", 1)
	})
	if err != nil {
		t.Fatal(err)
	}
	child := f.child(t, "03")
	f.fork(t, child)

	cb := body(t, child)
	if got := schema.Section(cb, Heading); !strings.Contains(got, f.approval.Line()) || strings.Contains(got, "| up |") {
		t.Fatalf("child approvals:\n%s", got)
	}
	evs, err := ticketlog.ReadLog(child)
	if err != nil || len(evs) != 1 || evs[0].Type != ticketlog.EventMockCopy || evs[0].SourceTicket != origAddr {
		t.Fatalf("child events = %+v, %v", evs, err)
	}
	origEvs, _ := ticketlog.ReadLog(f.orig)
	if want := sourceSeq(origEvs, f.approval); want == 0 || evs[0].SourceSeq != want {
		t.Errorf("copy event names seq %d, want %d", evs[0].SourceSeq, want)
	}
	if got := Accepted(cb, evs, f.read); len(got) != 1 || got[0] != f.approval {
		t.Errorf("child accepts %+v, want the copied approval", got)
	}
	d := mockreview.Difference{Part: "pill", Property: "border-radius"}
	if !AcceptedApprover(child, f.read)(cb, f.mock, "err", d) {
		t.Error("the child's finish does not count the copied approval")
	}
}

func TestFork_FreshUnapprovedFailCountsAsProgress(t *testing.T) {
	for verdict, wantProgress := range map[string]bool{"fail": true, "unchecked": false} {
		t.Run(verdict, func(t *testing.T) {
			f := newForkFixture(t)
			// "up" is the only inherited state; its one result has no approval.
			err := schema.UpdateTicketWithBody(f.orig, func(_ *schema.Ticket, b *string) {
				*b = strings.Replace(*b, "| up | 390 | pill | pass |", "| up | 390 | pill | "+verdict+" |", 1)
			})
			if err != nil {
				t.Fatal(err)
			}
			unchecked, err := UnsettledKeys(f.project, "wt", origAddr, f.orig, f.read)
			if err != nil {
				t.Fatal(err)
			}
			marker, err := forkprogress.Check(forkprogress.Input{
				Parent:    forkprogress.Marker{Inherited: []mockmisses.StateKey{{File: f.mock, State: "up"}}},
				Unsettled: unchecked,
			})
			if progress := err == nil && marker.NoProgress == 0; progress != wantProgress {
				t.Fatalf("progress = %v (%v), want %v", progress, err, wantProgress)
			}
		})
	}
}

func TestFork_SkippedChildLeavesStatesForTheNextOne(t *testing.T) {
	f := newForkFixture(t)
	skipped := f.child(t, "03") // --no-mock-check: the add never calls Fork for it
	next := f.child(t, "04")
	f.fork(t, next)
	if strings.Contains(body(t, skipped), "down") {
		t.Errorf("skipped child took the states:\n%s", body(t, skipped))
	}
	if !strings.Contains(schema.Section(body(t, next), mockCheckHeading), ", down,") {
		t.Errorf("next child lacks the states:\n%s", body(t, next))
	}
	// Once handed, a later child gets nothing more.
	third := f.child(t, "05")
	f.fork(t, third)
	if strings.Contains(body(t, third), "down") {
		t.Errorf("a handed state was copied twice:\n%s", body(t, third))
	}
}

func TestAccepted_RefusesUnbackedCopyLines(t *testing.T) {
	f := newForkFixture(t)
	origEvs, _ := ticketlog.ReadLog(f.orig)
	seq := sourceSeq(origEvs, f.approval)
	withLine := func(t *testing.T, id string, lines ...string) string {
		child := f.child(t, id)
		err := schema.UpdateTicketWithBody(child, func(_ *schema.Ticket, b *string) {
			*b = schema.SetSection(*b, Heading, strings.Join(lines, "\n"))
		})
		if err != nil {
			t.Fatal(err)
		}
		return child
	}
	copyEvent := func(srcSeq int) ticketlog.LogEvent {
		return ticketlog.LogEvent{Type: ticketlog.EventMockCopy, By: ticketlog.SourceGx, Source: ticketlog.SourceGx,
			Summary: f.approval.Key(), Note: f.approval.Citation, SourceTicket: origAddr, SourceSeq: srcSeq}
	}
	accepted := func(child string) []Approval {
		evs, _ := ticketlog.ReadLog(child)
		return Accepted(body(t, child), evs, f.read)
	}

	t.Run("hand-written line with no copy event", func(t *testing.T) {
		if got := accepted(withLine(t, "03", f.approval.Line())); len(got) != 0 {
			t.Errorf("accepted %+v", got)
		}
	})
	t.Run("copy event whose source event is missing", func(t *testing.T) {
		child := withLine(t, "04", f.approval.Line())
		if _, err := ticketlog.AppendLog(child, copyEvent(seq+50)); err != nil {
			t.Fatal(err)
		}
		if got := accepted(child); len(got) != 0 {
			t.Errorf("accepted %+v", got)
		}
	})
	t.Run("one source event backs one line", func(t *testing.T) {
		child := withLine(t, "05", f.approval.Line(), f.approval.Line())
		for range 2 {
			if _, err := ticketlog.AppendLog(child, copyEvent(seq)); err != nil {
				t.Fatal(err)
			}
		}
		if got := accepted(child); len(got) != 1 {
			t.Errorf("accepted %d lines, want 1: %+v", len(got), got)
		}
	})
}
