package mockreview_test

import (
	"context"
	"io"
	"path/filepath"
	"slices"
	"testing"

	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/server/mockreview"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/mockmisses"
	reviewdata "github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/mockrun"
)

var (
	keptColor = reviewdata.Difference{Part: "pill", Property: "color", MockValue: "red", BuiltValue: "blue"}
	fixWidth  = reviewdata.Difference{Part: "pill", Property: "width", MockValue: "1px", BuiltValue: "2px"}
)

// checkUpdates runs the check with diffs in the down state, and gives the
// states it took again from the built page.
func (u unionEpic) checkUpdates(t *testing.T, diffs ...reviewdata.Difference) (mockreview.Result, []string) {
	t.Helper()
	var updated []string
	result := u.check(t, func(d *mockrun.Deps) {
		d.Repair = func(_ context.Context, _ mockcapture.Browser, req mockcapture.RepairRequest, _ io.Writer) error {
			updated = append(updated, req.State)
			return nil
		}
	}, func(state string, parts []string) (mockcapture.Compared, error) {
		got, err := passingParts(state, parts)
		if state == "down" {
			got.Parts[0].Differences = slices.Clone(diffs)
		}
		return got, err
	})
	return result, updated
}

// finishWith checks the epic, answers each difference of the down state with its
// choice, and finishes the review through the route.
func finishWith(t *testing.T, store string, u unionEpic, answers map[reviewdata.Difference]reviewdata.Choice) []string {
	t.Helper()
	var diffs []reviewdata.Difference
	round := reviewdata.Round{Number: 1}
	for _, d := range []reviewdata.Difference{keptColor, fixWidth} {
		choice, ok := answers[d]
		if !ok {
			continue
		}
		diffs = append(diffs, d)
		round.Groups = append(round.Groups, reviewdata.Group{ID: d.Property, Title: d.Property, Screens: []reviewdata.GroupScreen{{
			Screen: reviewdata.Screen{File: u.mock, State: "down", Width: "390"}, Differences: []reviewdata.Difference{d},
		}}})
		round.Answers = append(round.Answers, reviewdata.Answer{Group: d.Property, Choice: choice})
	}
	u.checkUpdates(t, diffs...)
	if err := reviewdata.Update(u.epic, func(data *reviewdata.Data) error {
		data.Rounds = []reviewdata.Round{round}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	servertest.WriteTicketWith(t, store, "proj", "epic", "03", "mock-review",
		servertest.TicketOpts{Type: "mock-review", PauseReason: "mock-review"})
	return mustFinish(t, servertest.StartWithStore(t, store))
}

func newStoredUnionEpic(t *testing.T) (string, unionEpic) {
	t.Helper()
	store := t.TempDir()
	return store, newUnionEpicIn(t, filepath.Join(store, "proj"), "epic")
}

func approvalCount(t *testing.T, epicDir string) int {
	t.Helper()
	data, err := reviewdata.Load(epicDir)
	if err != nil {
		t.Fatal(err)
	}
	return len(data.Approvals)
}

func TestFinish_AKeptStateIsUpdatedByTheReviewTicketsCheck(t *testing.T) {
	t.Parallel()
	store, u := newStoredUnionEpic(t)

	finishWith(t, store, u, map[reviewdata.Difference]reviewdata.Choice{keptColor: reviewdata.KeepBuild})

	if _, review := fixTickets(t, u.epic); review.Status != "open" {
		t.Errorf("review status = %q, want open so its check updates the mock", review.Status)
	}
	result, updated := u.checkUpdates(t, keptColor)
	if !slices.Equal(updated, []string{"down"}) {
		t.Errorf("updated = %q, want only down", updated)
	}
	if result.Outcome != mockreview.Clean {
		t.Errorf("outcome = %q (%v), want clean", result.Outcome, result.Cause)
	}
	data, err := reviewdata.Load(u.epic)
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Measurements) != 0 {
		t.Errorf("measurements after the update = %+v, want none", data.Measurements)
	}
}

func TestFinish_AMixedStateIsUpdatedOnlyAfterTheFixes(t *testing.T) {
	t.Parallel()
	store, u := newStoredUnionEpic(t)

	ids := finishWith(t, store, u, map[reviewdata.Difference]reviewdata.Choice{
		keptColor: reviewdata.KeepBuild, fixWidth: reviewdata.FixBuild,
	})

	if len(ids) != 1 || approvalCount(t, u.epic) != 1 {
		t.Errorf("fix tickets = %v, approvals = %d, want one of each", ids, approvalCount(t, u.epic))
	}
	if _, updated := u.checkUpdates(t, keptColor, fixWidth); len(updated) != 0 {
		t.Errorf("updated with a fix still open = %q", updated)
	}
	if _, updated := u.checkUpdates(t, keptColor); !slices.Equal(updated, []string{"down"}) {
		t.Errorf("updated after the fix = %q, want down", updated)
	}
}

func TestCheck_AStateCoveredByAnotherScreensKeepIsUpdated(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)
	if err := reviewdata.Update(u.epic, func(d *reviewdata.Data) error {
		d.Approve(reviewdata.Approval{
			Screen: reviewdata.Screen{File: u.mock, State: "up", Width: "390"}, Part: keptColor.Part,
			Property: keptColor.Property, MockValue: keptColor.MockValue, BuiltValue: keptColor.BuiltValue,
		})
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if _, updated := u.checkUpdates(t, keptColor, fixWidth); len(updated) != 0 {
		t.Errorf("updated with a difference still open = %q", updated)
	}
	if _, updated := u.checkUpdates(t, keptColor); !slices.Equal(updated, []string{"down"}) {
		t.Errorf("updated = %q, want down", updated)
	}
}

func TestCheck_AKeptMissingPartOnAScreenMeasuredLaterIsUpdated(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)
	if err := reviewdata.Update(u.epic, func(d *reviewdata.Data) error {
		approval := absentPill(u)
		approval.Screen.State = "up"
		d.Approve(approval)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	dropped := false
	update := func(d *mockrun.Deps) {
		d.Repair = func(_ context.Context, _ mockcapture.Browser, req mockcapture.RepairRequest, _ io.Writer) error {
			dropped = req.MayDrop("pill")
			return nil
		}
	}

	if got := u.check(t, update, pillAbsent); got.Outcome != mockreview.Clean || !dropped {
		t.Fatalf("check = %+v, dropped pill = %v, want clean without the pill", got, dropped)
	}

	var compared []string
	got := u.check(t, update, func(state string, parts []string) (mockcapture.Compared, error) {
		if state == "down" {
			compared = parts
		}
		return passingParts(state, parts)
	})
	if got.Outcome != mockreview.Clean || !slices.Equal(compared, []string{"strip"}) {
		t.Errorf("check after the update = %+v, compared = %q, want clean with only strip", got, compared)
	}
}

func TestFinish_AStateALaterEpicBuildsIsNotUpdated(t *testing.T) {
	t.Parallel()
	store, u := newStoredUnionEpic(t)
	testutil.WriteFile(t, u.project, "design/ticket.md", "---\nkind: map\nstatus: open\nslices:\n  - {epic: epic}\n  - {epic: later-impl}\n---\n# map")
	testutil.WriteFile(t, u.project, "later-impl/issues/01-strip.md",
		"---\nid: \"01\"\nstatus: open\ntype: implement\n---\n\n# strip\n\n## Mock check\n\n- "+u.mock+", down, 390px, parts: drawer\n")

	// The variant lets the check still measure the state without the later part.
	testutil.WriteFile(t, u.project, "epic/mocks/01.html", unionMock+
		`<section data-mock-state="down" data-mock-width="390" data-mock-scenario="s" `+mockmisses.LeftOutAttr+`="drawer"><b data-mock-part="pill"></b></section>`)

	finishWith(t, store, u, map[reviewdata.Difference]reviewdata.Choice{keptColor: reviewdata.KeepBuild})
	_, updated := u.checkUpdates(t, keptColor)

	if len(updated) != 0 || approvalCount(t, u.epic) != 1 {
		t.Errorf("updated = %q, approvals = %d, want none updated and one approval", updated, approvalCount(t, u.epic))
	}
}
