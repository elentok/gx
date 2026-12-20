package mockapprovals

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/tickets/mockresults"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

const (
	origAddr = "proj:epic/02"
	citation = "ticket proj:map/05"
)

// forkFixture is a project (no project.json, so not exempt) with an original
// ticket 02 and a mock file. States: down has pill and strip fresh and card
// missing, up is fully passed, err has a failed pill whose difference is approved.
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
	writeFile(t, mock, "<html>")
	hash := mockresults.MockHash(mock)
	result := func(state, part, verdict, note string) string {
		return mockresults.Result{File: mock, State: state, Width: "390", Part: part, Verdict: verdict,
			Binding: "web:w1", MockHash: hash, Note: note}.Line()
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
func (f forkFixture) unsettledOf(t *testing.T, path string, ids mockresults.IDs, hash string) []string {
	t.Helper()
	body := body(t, path)
	events, err := ticketlog.ReadLog(path)
	if err != nil {
		t.Fatal(err)
	}
	hashes := map[string]string{f.mock: hash}
	var out []string
	for _, s := range unsettledStates(f.project, "x", body, ids, hashes, Accepted(body, events, f.read)) {
		out = append(out, s.State)
	}
	slices.Sort(out)
	return out
}

func TestFork_CopiesOnlyUnsettledStatesAndOriginalFinishPasses(t *testing.T) {
	f := newForkFixture(t)
	hash := mockresults.MockHash(f.mock)
	ids := mockresults.IDs{Web: "w1"}
	if got := f.unsettledOf(t, f.orig, ids, hash); !slices.Equal(got, []string{"down"}) {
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
	if got := f.unsettledOf(t, f.orig, ids, hash); len(got) != 0 {
		t.Errorf("original unsettled after the fork = %v, want none", got)
	}
	if !mockresults.HandedStates(body(t, f.orig))[f.mock+"|down"] {
		t.Errorf("original does not mark down as handed:\n%s", body(t, f.orig))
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
	hash := mockresults.MockHash(f.mock)
	fresh := mockresults.Statuses(f.project, "c", cb, mockresults.IDs{Web: "w1"}, map[string]string{f.mock: hash})
	freshN := 0
	for _, s := range fresh {
		if s.Freshness == mockresults.Fresh {
			freshN++
		}
	}
	if freshN != 2 {
		t.Fatalf("fresh results in the child = %d, want 2", freshN)
	}
	for name, c := range map[string]struct {
		ids  mockresults.IDs
		hash string
	}{"tree id": {mockresults.IDs{Web: "w2"}, hash}, "mock hash": {mockresults.IDs{Web: "w1"}, "changed"}} {
		for _, s := range mockresults.Statuses(f.project, "c", cb, c.ids, map[string]string{f.mock: c.hash}) {
			if s.Freshness == mockresults.Fresh {
				t.Errorf("after a %s change %s %s is still fresh", name, s.State, s.Part)
			}
		}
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
	hashes := map[string]string{f.mock: mockresults.MockHash(f.mock)}
	for _, s := range mockresults.Statuses(f.project, "c", cb, mockresults.IDs{Web: "w1"}, hashes) {
		if s.State == "err" && s.Part == "pill" && !mockresults.PartSettled(s, cb, approvedIn(Accepted(cb, evs, f.read))) {
			t.Errorf("the approved fail of err pill still needs a question")
		}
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
