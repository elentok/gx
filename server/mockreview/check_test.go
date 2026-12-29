package mockreview_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/mockapprovals"
	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/server/mockreview"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/mockresults"
	reviewdata "github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/mockrun"
)

const unionMock = `<section data-mock-state="down" data-mock-width="390" data-mock-scenario="s">
  <b data-mock-part="pill"></b><i data-mock-part="strip"></i>
</section>
<section data-mock-state="up" data-mock-width="390" data-mock-scenario="s"><b data-mock-part="pill"></b></section>`

type unionEpic struct{ repo, project, epic, mock, review string }

// newUnionEpic has two tickets that both list the down state, and a review ticket.
func newUnionEpic(t *testing.T) unionEpic {
	t.Helper()
	return newUnionEpicIn(t, t.TempDir(), "demo")
}

func newUnionEpicIn(t *testing.T, project, epic string) unionEpic {
	t.Helper()
	u := unionEpic{repo: testutil.TempRepo(t), project: project}
	testutil.WriteFile(t, u.repo, "webui/src/a.ts", "a")
	testutil.WriteFile(t, u.repo, "testutil/gxfixture/f.go", "package gxfixture")
	testutil.GitOutput(t, u.repo, "add", ".")
	testutil.GitOutput(t, u.repo, "commit", "-m", "web")

	testutil.WriteFile(t, u.project, "project.json", fmt.Sprintf(`{"repo": %q}`, u.repo))
	testutil.WriteFile(t, u.project, epic+"/mocks/01.html", unionMock)
	u.epic = filepath.Join(u.project, epic)
	u.mock = filepath.Join(u.epic, "mocks", "01.html")
	u.writeTicket(t, "01-a", "implement", "## Mock check\n\n- "+u.mock+", down, 390px, parts: pill\n")
	u.writeTicket(t, "02-b", "implement", "## Mock check\n\n- "+u.mock+", down, 390px, parts: strip, pill\n- "+u.mock+", up, 390px, parts: pill\n")
	u.writeTicket(t, "03-mock-review", "mock-review", "")
	u.review = filepath.Join(u.epic, "issues", "03-mock-review.md")
	return u
}

func (u unionEpic) writeTicket(t *testing.T, name, kind, body string) {
	t.Helper()
	id, _, _ := strings.Cut(name, "-")
	testutil.WriteFile(t, u.epic, "issues/"+name+".md",
		fmt.Sprintf("---\nid: %q\nstatus: open\ntype: %s\n---\n\n# %s\n\n%s", id, kind, name, body))
}

func (u unionEpic) load() tickets.Epic { return tickets.LoadEpicAt(u.epic) }

// check runs Check with compare answering per state name; a nil compare passes.
func (u unionEpic) check(t *testing.T, change func(*mockrun.Deps), compare func(state string, parts []string) (mockcapture.Compared, error)) mockreview.Result {
	t.Helper()
	if compare == nil {
		compare = passingParts
	}
	deps := mockrun.Deps{
		Prepare: func(context.Context, string) error { return nil },
		Start: func(context.Context, string, []string, string) (mockcapture.Fixture, error) {
			return mockcapture.Fixture{WebURL: "https://x", Stop: func() error { return nil }}, nil
		},
		Compare: func(_ context.Context, _ mockcapture.Browser, req mockcapture.CompareRequest) (mockcapture.Compared, error) {
			return compare(req.State.Name, req.Parts)
		},
	}
	if change != nil {
		change(&deps)
	}
	return mockreview.Check(context.Background(), u.load(), mockcapture.Browser{Dir: u.repo}, io.Discard, deps)
}

func passingParts(_ string, parts []string) (mockcapture.Compared, error) {
	var got mockcapture.Compared
	for _, p := range parts {
		got.Parts = append(got.Parts, mockcapture.ComparedPart{Name: p})
	}
	return got, nil
}

// colorDiffers fails the pill's colour in the down state.
func colorDiffers(state string, parts []string) (mockcapture.Compared, error) {
	got, err := passingParts(state, parts)
	if state == "down" {
		got.Parts[0].Differences = []reviewdata.Difference{{Part: "pill", Property: "color", MockValue: "red", BuiltValue: "blue"}}
	}
	return got, err
}

// colorDiffersEverywhere fails the pill's colour in every state.
func colorDiffersEverywhere(_ string, parts []string) (mockcapture.Compared, error) {
	return colorDiffers("down", parts)
}

func TestCheck_AnUnlistedMissingPartIsAnOpenDifferenceUntilKept(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)
	u.writeTicket(t, "02-b", "implement", "## Mock check\n\n- "+u.mock+", up, 390px, parts: pill\n")
	stripAbsent := reviewdata.Difference{Part: "strip", Property: "part", MockValue: "present", BuiltValue: "absent"}
	var dropped bool
	deps := func(d *mockrun.Deps) {
		d.Compare = func(_ context.Context, _ mockcapture.Browser, req mockcapture.CompareRequest) (mockcapture.Compared, error) {
			got, err := passingParts(req.State.Name, req.Parts)
			// The stored mock holds the strip until the update takes it out.
			if req.Unlisted && req.State.Name == "down" && !dropped {
				got.Parts = append(got.Parts, mockcapture.ComparedPart{Name: "strip", Unlisted: true, Differences: []reviewdata.Difference{stripAbsent}})
			}
			return got, err
		}
		d.Repair = func(_ context.Context, _ mockcapture.Browser, req mockcapture.RepairRequest, _ io.Writer) error {
			dropped = req.MayDrop("strip")
			return nil
		}
	}

	if got := u.check(t, deps, nil); got.Outcome != mockreview.NeedsReview || !got.Open {
		t.Fatalf("check = %+v, want an open review", got)
	}

	if err := reviewdata.Update(u.epic, func(d *reviewdata.Data) error {
		d.Approve(reviewdata.Approval{
			Screen: reviewdata.Screen{File: u.mock, State: "down", Width: "390"},
			Part:   "strip", Property: "part", MockValue: "present", BuiltValue: "absent",
		})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := u.check(t, deps, nil); got.Outcome != mockreview.Clean || !dropped {
		t.Errorf("check after Keep = %+v, dropped strip = %v, want clean without the strip", got, dropped)
	}
}

func TestCheck_OneKeepCoversTheDifferenceOnAScreenMeasuredLater(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)
	u.check(t, nil, colorDiffers)
	if err := reviewdata.Update(u.epic, func(d *reviewdata.Data) error {
		d.Rounds[0].Finished = true
		d.Approve(reviewdata.Approval{
			Screen: reviewdata.Screen{File: u.mock, State: "down", Width: "390"},
			Part:   "pill", Property: "color", MockValue: "red", BuiltValue: "blue",
		})
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	got := u.check(t, func(d *mockrun.Deps) {
		d.Repair = func(context.Context, mockcapture.Browser, mockcapture.RepairRequest, io.Writer) error { return nil }
	}, colorDiffersEverywhere)

	if got.Outcome != mockreview.Clean {
		t.Errorf("result = %+v, want clean", got)
	}
}

// reviewResults are the review ticket's results as "state part verdict".
func (u unionEpic) reviewResults(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile(u.review)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for line := range strings.Lines(string(raw)) {
		if r, ok := mockresults.ParseLine(line); ok {
			out = append(out, r.State+" "+r.Part+" "+r.Verdict)
		}
	}
	return out
}

func unitNames(e tickets.Epic) []string {
	var out []string
	for _, u := range mockreview.Union(e) {
		out = append(out, u.State+" "+u.Width+" "+strings.Join(u.Parts, "+"))
	}
	return out
}

func TestUnion_ListsEachScreenOnceWithEveryPart(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)

	want := []string{"down 390 pill+strip", "up 390 pill"}
	if got := unitNames(u.load()); !slices.Equal(got, want) {
		t.Errorf("union = %q, want %q", got, want)
	}
}

func TestUnion_LeavesOutAStateRecordedAsTerminal(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)
	line := mockresults.Result{File: u.mock, State: "up", Width: "390", Part: "pill", Verdict: "pass", Binding: "tree:x"}.Line()
	u.writeTicket(t, "04-t", "implement", "## Mock results\n\n"+line+"\n")

	want := []string{"down 390 pill+strip"}
	if got := unitNames(u.load()); !slices.Equal(got, want) {
		t.Errorf("union = %q, want %q", got, want)
	}
}

func TestUnion_LeavesOutAnUnhandedScreenTheTerminalMockCannotShow(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)
	line := mockresults.Result{File: u.mock, State: "up", Width: "390", Part: "pill", Verdict: "unchecked",
		Binding: "tree:x", Note: mockresults.UnshowableMark + "broken"}.Line()
	u.writeTicket(t, "04-t", "implement", "## Mock results\n\n"+line+"\n")

	want := []string{"down 390 pill+strip"}
	if got := unitNames(u.load()); !slices.Equal(got, want) {
		t.Errorf("union = %q, want %q", got, want)
	}
}

func TestUnion_JudgesAHandedTerminalScreenByItsResults(t *testing.T) {
	t.Parallel()
	both, pillOnly := []string{"down 390 pill+strip", "up 390 pill"}, []string{"down 390 pill+strip"}
	cases := []struct {
		name, to, verdict, note string
		approve                 bool
		want                    []string
	}{
		{name: "a pass leaves", to: mockresults.ReviewTarget, verdict: "pass", want: pillOnly},
		{name: "an approved fail leaves", to: mockresults.ReviewTarget, verdict: "fail", note: "pill color", approve: true, want: pillOnly},
		{name: "an unapproved fail stays", to: mockresults.ReviewTarget, verdict: "fail", note: "pill color", want: both},
		{name: "an unchecked result stays", to: mockresults.ReviewTarget, verdict: "unchecked", note: "no terminal", want: both},
		{name: "a marked unchecked result stays", to: mockresults.ReviewTarget, verdict: "unchecked", note: mockresults.UnshowableMark + "hover", want: both},
		{name: "no result stays", to: mockresults.ReviewTarget, want: both},
		{name: "handed to a ticket, any result leaves", to: "demo/05", verdict: "fail", note: "pill color", want: pillOnly},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			// An approval's log line holds the mock path, so the subtest's own
			// temp folder would make it too long.
			project, err := os.MkdirTemp("", "u")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.RemoveAll(project) })
			u := newUnionEpicIn(t, project, "demo")
			lines := mockresults.HandedPrefix + c.to + " | " + u.mock + " | up\n"
			if c.verdict != "" {
				lines += mockresults.Result{File: u.mock, State: "up", Width: "390", Part: "pill", Verdict: c.verdict, Binding: "tree:x", Note: c.note}.Line() + "\n"
			}
			u.writeTicket(t, "04-t", "implement", "## Mock results\n\n"+lines)
			if c.approve {
				err := mockapprovals.Write(filepath.Join(u.epic, "issues", "04-t.md"),
					mockapprovals.Approval{Mock: u.mock, State: "up", Part: "pill", Property: "color", Citation: "question 1"}, "web")
				if err != nil {
					t.Fatal(err)
				}
			}

			if got := unitNames(u.load()); !slices.Equal(got, c.want) {
				t.Errorf("union = %q, want %q", got, c.want)
			}
		})
	}
}

func TestUnion_LeavesOutAHandedTerminalScreenWithItsOtherPartRemoved(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)
	line := mockresults.Result{File: u.mock, State: "down", Width: "390", Part: "pill", Verdict: "pass", Binding: "tree:x"}.Line()
	u.writeTicket(t, "04-t", "implement", "## Mock results\n\n"+mockresults.HandedPrefix+mockresults.ReviewTarget+" | "+u.mock+" | down\n"+line+"\n")
	u.remove(t, "04-t", "down | strip")

	if got, want := unitNames(u.load()), []string{"up 390 pill"}; !slices.Equal(got, want) {
		t.Errorf("union = %q, want %q", got, want)
	}
}

func TestCheck_AHandedTerminalScreenThatMatchesIsRunAndClean(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)
	line := mockresults.Result{File: u.mock, State: "up", Width: "390", Part: "pill", Verdict: "unchecked", Binding: "tree:x"}.Line()
	u.writeTicket(t, "04-t", "implement", "## Mock results\n\n"+mockresults.HandedPrefix+mockresults.ReviewTarget+" | "+u.mock+" | up\n"+line+"\n")

	got := u.check(t, nil, nil)

	if got.Outcome != mockreview.Clean {
		t.Errorf("result = %+v, want clean", got)
	}
	if lines := u.reviewResults(t); !slices.Contains(lines, "up pill pass") {
		t.Errorf("results = %q, want the up screen run", lines)
	}
	if groups := u.round(t).Groups; len(groups) != 0 {
		t.Errorf("groups = %+v, want none", groups)
	}
}

func TestCheck_PassingStatesAreCleanAndRecordedOnTheReviewTicket(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)

	got := u.check(t, nil, nil)

	if got.Outcome != mockreview.Clean || got.Cause != nil {
		t.Errorf("result = %+v, want clean", got)
	}
	want := []string{"down pill pass", "down strip pass", "up pill pass"}
	if lines := u.reviewResults(t); !slices.Equal(lines, want) {
		t.Errorf("results = %q, want %q", lines, want)
	}
}

func TestCheck_AStateThatFailsToOpenNeedsReviewAndKeepsTheOthers(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)

	got := u.check(t, nil, func(state string, parts []string) (mockcapture.Compared, error) {
		if state == "down" {
			return mockcapture.Compared{}, &mockcapture.StateFailure{Kind: "click", Click: "#go", Message: "gone"}
		}
		return passingParts(state, parts)
	})

	if got.Outcome != mockreview.NeedsReview || !got.Open {
		t.Errorf("result = %+v, want needs review, open", got)
	}
	want := []string{"down pill unchecked", "down strip unchecked", "up pill pass"}
	if lines := u.reviewResults(t); !slices.Equal(lines, want) {
		t.Errorf("results = %q, want %q", lines, want)
	}
}

func TestCheck_APartTheMockCannotShowNeedsReview(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)

	got := u.check(t, nil, func(state string, parts []string) (mockcapture.Compared, error) {
		c, err := passingParts(state, parts)
		c.Parts[0].InvalidMock = "hidden"
		return c, err
	})

	if got.Outcome != mockreview.NeedsReview {
		t.Errorf("result = %+v, want needs review", got)
	}
}

func TestCheck_AnOpenDifferenceNeedsReview(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)

	got := u.check(t, nil, colorDiffers)

	if got.Outcome != mockreview.NeedsReview || !got.Open {
		t.Errorf("result = %+v, want needs review, open", got)
	}
}

func TestCheck_ADifferenceTheReviewApprovedIsClean(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)
	err := reviewdata.Update(u.epic, func(d *reviewdata.Data) error {
		d.Approvals = []reviewdata.Approval{{
			Screen: reviewdata.Screen{File: u.mock, State: "down", Width: "390"},
			Part:   "pill", Property: "color", MockValue: "red", BuiltValue: "blue",
		}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// A kept state is updated from the built page, which needs a real capture.
	update := func(d *mockrun.Deps) {
		d.Repair = func(context.Context, mockcapture.Browser, mockcapture.RepairRequest, io.Writer) error { return nil }
	}
	got := u.check(t, update, colorDiffers)

	if got.Outcome != mockreview.Clean {
		t.Errorf("result = %+v, want clean", got)
	}
	changed := u.check(t, update, func(state string, parts []string) (mockcapture.Compared, error) {
		got, err := colorDiffers(state, parts)
		if state == "down" {
			got.Parts[0].Differences[0].BuiltValue = "green"
		}
		return got, err
	})
	if changed.Outcome != mockreview.NeedsReview {
		t.Errorf("a changed built value: result = %+v, want needs review", changed)
	}
}

func TestCheck_ADifferenceATicketApprovedIsClean(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)
	err := mockapprovals.Write(filepath.Join(u.epic, "issues", "01-a.md"),
		mockapprovals.Approval{Mock: u.mock, State: "down", Part: "pill", Property: "color", Citation: "question 1"}, "web")
	if err != nil {
		t.Fatal(err)
	}

	got := u.check(t, nil, colorDiffers)

	if got.Outcome != mockreview.Clean {
		t.Errorf("result = %+v, want clean", got)
	}
}

func TestCheck_AMockRepairNeedsReview(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)
	err := reviewdata.Update(u.epic, func(d *reviewdata.Data) error {
		d.Repairs = []reviewdata.Repair{{ID: "r1"}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	got := u.check(t, nil, nil)

	if got.Outcome != mockreview.NeedsReview || got.Open {
		t.Errorf("result = %+v, want needs review with nothing open", got)
	}
}

func TestCheck_ARepairOfAFinishedReviewIsClean(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)
	err := reviewdata.Update(u.epic, func(d *reviewdata.Data) error {
		d.Repairs = []reviewdata.Repair{{ID: "r1"}}
		d.Rounds = []reviewdata.Round{{Number: 1, ShownRepairs: []string{"r1"}, Finished: true}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	got := u.check(t, nil, nil)

	if got.Outcome != mockreview.Clean {
		t.Errorf("result = %+v, want clean", got)
	}
}

func TestCheck_ACompareThatFailsForEveryStateCannotRun(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)
	broken := errors.New("browser crashed")

	got := u.check(t, nil, func(string, []string) (mockcapture.Compared, error) {
		return mockcapture.Compared{}, broken
	})

	if got.Outcome != mockreview.CannotRun || !errors.Is(got.Cause, broken) {
		t.Errorf("result = %+v, want cannot run: %v", got, broken)
	}
	data, err := reviewdata.Load(u.epic)
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Rounds) != 0 {
		t.Errorf("rounds = %+v, want no groups", data.Rounds)
	}
}

// A plain error for one state says nothing about the browser.
func TestCheck_APlainErrorForOneStateNeedsReview(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)

	got := u.check(t, nil, func(state string, parts []string) (mockcapture.Compared, error) {
		if state == "down" {
			return mockcapture.Compared{}, errors.New("page closed")
		}
		return passingParts(state, parts)
	})

	if got.Outcome != mockreview.NeedsReview || !got.Open {
		t.Errorf("result = %+v, want needs review, open", got)
	}
}

func TestCheck_CannotRunNamesTheCause(t *testing.T) {
	t.Parallel()
	broken := errors.New("vite broke")
	for name, change := range map[string]func(*mockrun.Deps){
		"build": func(d *mockrun.Deps) {
			d.Prepare = func(context.Context, string) error { return broken }
		},
		"fixture": func(d *mockrun.Deps) {
			d.Start = func(context.Context, string, []string, string) (mockcapture.Fixture, error) {
				return mockcapture.Fixture{}, broken
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := newUnionEpic(t)

			got := u.check(t, change, nil)

			if got.Outcome != mockreview.CannotRun || !errors.Is(got.Cause, broken) {
				t.Errorf("result = %+v, want cannot run: %v", got, broken)
			}
		})
	}
}
