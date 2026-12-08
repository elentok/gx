package verify

import (
	"errors"
	"slices"
	"testing"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/tickets"
)

// verifyFixture returns a VerifyDeps where nothing has merged and nothing is
// left behind; each test overrides only the rung it exercises.
func verifyFixture() VerifyDeps {
	return VerifyDeps{
		IsAncestor:     func(dir, ancestor, descendant string) (bool, error) { return false, nil },
		MergeBase:      func(dir, refA, refB string) (string, error) { return "base", nil },
		PatchesApplied: func(dir, upstream, base, branch string) (bool, error) { return false, nil },
		RevParse:       func(dir, ref string) (string, error) { return "", errors.New("unknown revision") },
		WorktreeExists: func(path string) (bool, error) { return false, nil },
		ListSessions:   func(string) ([]agentrunner.Session, error) { return nil, nil },
		MergedTickets:  func(dir, branch string, _ ...string) (map[string]bool, error) { return map[string]bool{}, nil },
	}
}

func TestVerifyEpic_PassesTheEpicNamesToTheTrailerLookup(t *testing.T) {
	vd := verifyFixture()
	var got []string
	vd.MergedTickets = func(dir, branch string, otherNames ...string) (map[string]bool, error) {
		got = append([]string{branch}, otherNames...)
		return nil, nil
	}

	if _, err := VerifyEpic(vd, VerifyParams{Epic: "epic", Names: []string{"old", "listed"}, Tickets: []tickets.Ticket{{Identifier: "01"}}}); err != nil {
		t.Fatalf("VerifyEpic() error = %v", err)
	}

	if want := []string{"epic", "old", "listed"}; !slices.Equal(got, want) {
		t.Errorf("trailer lookup names = %v, want %v", got, want)
	}
}

func verifyOne(t *testing.T, vd VerifyDeps, tk tickets.Ticket, events []runlog.Event) TicketVerification {
	t.Helper()
	got, err := VerifyEpic(vd, VerifyParams{Epic: "epic", Tickets: []tickets.Ticket{tk}, Events: events})
	if err != nil {
		t.Fatalf("VerifyEpic() error = %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("len(got) = %d, want 1", len(got))
	}
	return got[0]
}

func doneTicket() tickets.Ticket {
	return tickets.Ticket{Number: 3, Identifier: "03", Status: "done"}
}

func pickedEvent() []runlog.Event {
	return []runlog.Event{{Type: string(events.CherryPicked), Ticket: "03", SHA: "abc123"}}
}

func TestVerifyEpic_SHARung(t *testing.T) {
	t.Parallel()
	vd := verifyFixture()
	vd.IsAncestor = func(dir, ancestor, descendant string) (bool, error) { return true, nil }
	v := verifyOne(t, vd, doneTicket(), pickedEvent())
	if v.Merging != MergingMerged || v.Evidence != EvidenceSHA || v.SHA != "abc123" {
		t.Errorf("got %+v, want merged via sha abc123", v)
	}
}

func TestVerifyEpic_PatchIDRung(t *testing.T) {
	t.Parallel()
	vd := verifyFixture()
	vd.RevParse = func(dir, ref string) (string, error) { return "deadbeef", nil }
	vd.PatchesApplied = func(dir, upstream, base, branch string) (bool, error) { return true, nil }
	v := verifyOne(t, vd, doneTicket(), pickedEvent())
	if v.Merging != MergingMerged || v.Evidence != EvidencePatchID {
		t.Errorf("got %+v, want merged via patch-id", v)
	}
	if v.Leftovers.Branch == nil || !*v.Leftovers.Branch {
		t.Errorf("Leftovers.Branch = %v, want true", v.Leftovers.Branch)
	}
}

func TestVerifyEpic_TrailerRung(t *testing.T) {
	t.Parallel()
	vd := verifyFixture()
	vd.MergedTickets = func(dir, branch string, _ ...string) (map[string]bool, error) {
		return map[string]bool{"03": true}, nil
	}
	v := verifyOne(t, vd, doneTicket(), nil)
	if v.Merging != MergingMerged || v.Evidence != EvidenceTrailer {
		t.Errorf("got %+v, want merged via trailer", v)
	}
}

func TestVerifyEpic_NothingMerged(t *testing.T) {
	t.Parallel()
	vd := verifyFixture()
	v := verifyOne(t, vd, doneTicket(), pickedEvent())
	if v.Merging != MergingUnrecoverable || v.Evidence != EvidenceNone {
		t.Errorf("got %+v, want unrecoverable with no evidence", v)
	}

	vd.RevParse = func(dir, ref string) (string, error) { return "deadbeef", nil }
	v = verifyOne(t, vd, doneTicket(), pickedEvent())
	if v.Merging != MergingRecoverable {
		t.Errorf("Merging = %q, want recoverable while the iteration branch survives", v.Merging)
	}
}

func TestVerifyEpic_UnknownWhenCheckCannotRun(t *testing.T) {
	t.Parallel()
	vd := verifyFixture()
	vd.MergedTickets = func(dir, branch string, _ ...string) (map[string]bool, error) {
		return nil, errors.New("not a git repo")
	}
	v := verifyOne(t, vd, doneTicket(), nil)
	if v.Merging != MergingUnknown || !v.Unknown {
		t.Errorf("got %+v, want unknown when the trailer rung cannot run", v)
	}

	vd = verifyFixture()
	vd.IsAncestor = func(dir, ancestor, descendant string) (bool, error) { return false, errors.New("boom") }
	v = verifyOne(t, vd, doneTicket(), pickedEvent())
	if v.Merging != MergingUnknown || !v.Unknown {
		t.Errorf("got %+v, want unknown when IsAncestor fails", v)
	}
}

func TestVerifyEpic_EarlierRungAnswersDespiteTrailerFailure(t *testing.T) {
	t.Parallel()
	vd := verifyFixture()
	vd.IsAncestor = func(dir, ancestor, descendant string) (bool, error) { return true, nil }
	vd.MergedTickets = func(dir, branch string, _ ...string) (map[string]bool, error) {
		return nil, errors.New("not a git repo")
	}
	v := verifyOne(t, vd, doneTicket(), pickedEvent())
	if v.Merging != MergingMerged || v.Unknown {
		t.Errorf("got %+v, want merged and not unknown", v)
	}
}

func TestVerifyEpic_ClaimedTicketWithLeftoversByDesign(t *testing.T) {
	t.Parallel()
	vd := verifyFixture()
	vd.RevParse = func(dir, ref string) (string, error) { return "deadbeef", nil }
	vd.WorktreeExists = func(path string) (bool, error) { return true, nil }
	vd.ListSessions = func(string) ([]agentrunner.Session, error) {
		return []agentrunner.Session{{Label: worktree.IterationLabel("epic", "03")}}, nil
	}
	tk := tickets.Ticket{Number: 3, Identifier: "03", Status: "claimed"}
	v := verifyOne(t, vd, tk, nil)
	l := v.Leftovers
	if l.Tab == nil || !*l.Tab || l.Worktree == nil || !*l.Worktree || l.Branch == nil || !*l.Branch {
		t.Errorf("Leftovers = %+v, want tab, worktree and branch all true", l)
	}
	if v.Merging == MergingMerged {
		t.Errorf("Merging = %q, a claimed ticket with nothing merged must not read merged", v.Merging)
	}
}

func TestVerifyEpic_NotExpected(t *testing.T) {
	t.Parallel()
	vd := verifyFixture()
	commitless := tickets.Ticket{Number: 3, Identifier: "03", Status: "done", Commitless: true}
	if v := verifyOne(t, vd, commitless, nil); v.Merging != MergingNotExpected {
		t.Errorf("commitless Merging = %q, want not-expected", v.Merging)
	}
	open := tickets.Ticket{Number: 3, Identifier: "03", Status: "open"}
	if v := verifyOne(t, vd, open, nil); v.Merging != MergingNotExpected {
		t.Errorf("never-iterated Merging = %q, want not-expected", v.Merging)
	}
}

func TestVerifyEpic_NilTabListMeansTabUnanswered(t *testing.T) {
	t.Parallel()
	vd := verifyFixture()
	vd.ListSessions = nil
	v := verifyOne(t, vd, doneTicket(), nil)
	if v.Leftovers.Tab != nil {
		t.Errorf("Leftovers.Tab = %v, want nil when herdr did not answer", *v.Leftovers.Tab)
	}
	if v.Leftovers.Worktree == nil || v.Leftovers.Branch == nil {
		t.Errorf("Leftovers = %+v, git-side fields must still be answered", v.Leftovers)
	}

	vd.ListSessions = func(string) ([]agentrunner.Session, error) { return nil, errors.New("herdr down") }
	if v := verifyOne(t, vd, doneTicket(), nil); v.Leftovers.Tab != nil {
		t.Errorf("Leftovers.Tab = %v, want nil when TabList errors", *v.Leftovers.Tab)
	}
}
