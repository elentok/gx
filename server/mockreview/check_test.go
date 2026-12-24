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
