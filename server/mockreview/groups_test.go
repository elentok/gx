package mockreview_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/server/mockreview"
	reviewdata "github.com/elentok/gx/tickets/mockreview"
)

// pillDiffers fails the pill's colour and x position in the down state.
func pillDiffers(x string) func(string, []string) (mockcapture.Compared, error) {
	return func(state string, parts []string) (mockcapture.Compared, error) {
		got, err := passingParts(state, parts)
		if state == "down" {
			got.Parts[0].Differences = []reviewdata.Difference{
				{Part: "pill", Property: "color", MockValue: "red", BuiltValue: "blue"},
				{Part: "pill", Property: "box-x", MockValue: "10px", BuiltValue: x},
			}
		}
		return got, err
	}
}

// groups are the current round's groups as "id title recommendation: state property+property".
func (u unionEpic) groups(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, g := range u.round(t).Groups {
		line := fmt.Sprintf("%s %s [%s]:", g.ID, g.Title, g.Recommendation)
		for _, s := range g.Screens {
			var props []string
			for _, d := range s.Differences {
				props = append(props, d.Property)
			}
			line += " " + s.Screen.State + " " + strings.Join(props, "+")
		}
		out = append(out, strings.TrimSpace(line))
	}
	return out
}

func (u unionEpic) round(t *testing.T) reviewdata.Round {
	t.Helper()
	data, err := reviewdata.Load(u.epic)
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Rounds) == 0 {
		return reviewdata.Round{}
	}
	return data.Rounds[len(data.Rounds)-1]
}

// colorGroup is what an agent gives: the colour difference of the down screen.
func (u unionEpic) colorGroup() reviewdata.Group {
	return reviewdata.Group{
		Title: "Pill colour", Reason: "token", Recommendation: string(reviewdata.FixBuild),
		Screens: []reviewdata.GroupScreen{{
			Screen:      reviewdata.Screen{File: u.mock, State: "down", Width: "390"},
			Differences: []reviewdata.Difference{{Part: "pill", Property: "color", MockValue: "red", BuiltValue: "blue"}},
		}},
	}
}

func TestRegroup_TheCheckPutsEveryDifferenceInAScreenGroup(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)

	u.check(t, nil, pillDiffers("14px"))

	want := []string{"g1 down at 390px []: down color+box-x"}
	if got := u.groups(t); !slices.Equal(got, want) {
		t.Fatalf("groups = %q, want %q", got, want)
	}
	reason := "gx added these differences, which no group covered. There is no recommendation."
	if got := u.round(t).Groups[0].Reason; got != reason {
		t.Errorf("reason = %q, want %q", got, reason)
	}
}

func TestRegroup_AScreenThatFailsToOpenIsItsOwnGroup(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)

	u.check(t, nil, func(state string, parts []string) (mockcapture.Compared, error) {
		if state == "up" {
			return mockcapture.Compared{}, &mockcapture.StateFailure{Kind: "click", Click: "#go", Message: "gone"}
		}
		return pillDiffers("14px")(state, parts)
	})

	want := []string{"g1 down at 390px []: down color+box-x", "g2 up at 390px did not open [fix]: up"}
	if got := u.groups(t); !slices.Equal(got, want) {
		t.Errorf("groups = %q, want %q", got, want)
	}
}

// stripHidden makes the mock unable to show the down state's strip.
func stripHidden(state string, parts []string) (mockcapture.Compared, error) {
	got, err := passingParts(state, parts)
	for i := range got.Parts {
		if got.Parts[i].Name == "strip" {
			got.Parts[i].InvalidMock = "hidden"
		}
	}
	return got, err
}

func TestRegroup_APartTheMockCannotShowIsItsOwnGroupAgainAfterAFinish(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)
	want := []string{"g1 down at 390px: the mock cannot show strip [fix]: down"}

	u.check(t, nil, stripHidden)

	if got := u.groups(t); !slices.Equal(got, want) {
		t.Fatalf("groups = %q, want %q", got, want)
	}
	reason := "The mock part strip is hidden. Save the mock state again, or remove the part with a question."
	if got := u.round(t).Groups[0].Reason; got != reason {
		t.Errorf("reason = %q, want %q", got, reason)
	}

	if err := reviewdata.Update(u.epic, func(d *reviewdata.Data) error {
		d.Rounds[0].Finished = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	u.check(t, nil, stripHidden)

	if got := u.round(t); got.Number != 2 || got.Finished {
		t.Errorf("round = %+v, want an unfinished round 2", got)
	}
	if got := u.groups(t); !slices.Equal(got, want) {
		t.Errorf("round 2 groups = %q, want %q", got, want)
	}
}

func TestRegroup_LeftOutDifferencesGoToTheirScreenGroup(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)
	u.check(t, nil, pillDiffers("14px"))

	if err := mockreview.Regroup(u.load(), []reviewdata.Group{u.colorGroup()}); err != nil {
		t.Fatal(err)
	}

	want := []string{"g2 Pill colour [fix]: down color", "g3 down at 390px []: down box-x"}
	if got := u.groups(t); !slices.Equal(got, want) {
		t.Fatalf("groups = %q, want %q", got, want)
	}
	if got := u.round(t).Groups[0]; got.Reason != "token" {
		t.Errorf("reason = %q, want %q", got.Reason, "token")
	}
}

func TestRegroup_RefusesABadGroup(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)
	u.check(t, nil, pillDiffers("14px"))
	before := u.groups(t)

	for name, tc := range map[string]struct {
		change func(*reviewdata.Group)
		want   string
	}{
		"no title":       {func(g *reviewdata.Group) { g.Title = " " }, "title"},
		"unknown answer": {func(g *reviewdata.Group) { g.Recommendation = "maybe" }, "recommendation"},
		"not open":       {func(g *reviewdata.Group) { g.Screens[0].Differences[0].BuiltValue = "green" }, "not open"},
		"listed twice": {func(g *reviewdata.Group) {
			g.Screens[0].Differences = append(g.Screens[0].Differences, g.Screens[0].Differences[0])
		}, "not open"},
		"no screens":     {func(g *reviewdata.Group) { g.Screens = nil }, `"Pill colour" has no screens`},
		"no differences": {func(g *reviewdata.Group) { g.Screens[0].Differences = nil }, `"Pill colour": down 390 has no differences`},
	} {
		group := u.colorGroup()
		tc.change(&group)
		err := mockreview.Regroup(u.load(), []reviewdata.Group{group})
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want one naming %q", name, err, tc.want)
		}
	}
	if got := u.groups(t); !slices.Equal(got, before) {
		t.Errorf("groups after refusals = %q, want %q", got, before)
	}
}

func TestRegroup_ARetryKeepsTheAgentsGroupAndItsAnswerWhileItsDifferencesHold(t *testing.T) {
	t.Parallel()
	for x, want := range map[string][]string{
		"14px": {"g2 Pill position [fix]: down box-x", "g3 down at 390px []: down color"},
		"16px": {"g3 down at 390px []: down color", "g4 down at 390px []: down box-x"},
	} {
		u := newUnionEpic(t)
		u.check(t, nil, pillDiffers("14px"))
		group := u.colorGroup()
		group.Title = "Pill position"
		group.Screens[0].Differences = []reviewdata.Difference{{Part: "pill", Property: "box-x", MockValue: "10px", BuiltValue: "14px"}}
		if err := mockreview.Regroup(u.load(), []reviewdata.Group{group}); err != nil {
			t.Fatal(err)
		}
		answer := reviewdata.Answer{Group: "g2", Choice: reviewdata.KeepBuild}
		if err := reviewdata.Update(u.epic, func(d *reviewdata.Data) error {
			d.Rounds[0].Answers, d.Rounds[0].Each = []reviewdata.Answer{answer}, []string{"g2"}
			return nil
		}); err != nil {
			t.Fatal(err)
		}

		u.check(t, nil, pillDiffers(x))

		var answers []reviewdata.Answer
		var each []string
		if x == "14px" {
			answers, each = []reviewdata.Answer{answer}, []string{"g2"}
		}
		if got := u.groups(t); !slices.Equal(got, want) {
			t.Errorf("x %s: groups = %q, want %q", x, got, want)
		}
		if got := u.round(t); !slices.Equal(got.Answers, answers) || !slices.Equal(got.Each, each) {
			t.Errorf("x %s: answers %v, each %v, want %v and %v", x, got.Answers, got.Each, answers, each)
		}
	}
}

func TestRegroup_AnAnswerStaysOnlyOnAnUnchangedGroup(t *testing.T) {
	t.Parallel()
	for x, stays := range map[string]bool{"15px": true, "16px": false} {
		u := newUnionEpic(t)
		u.check(t, nil, pillDiffers("14px"))
		answer := reviewdata.Answer{Group: "g1", Choice: reviewdata.KeepBuild}
		if err := reviewdata.Update(u.epic, func(d *reviewdata.Data) error {
			if len(d.Rounds) == 0 {
				return fmt.Errorf("the check stored no round")
			}
			d.Rounds[0].Answers = []reviewdata.Answer{answer}
			return nil
		}); err != nil {
			t.Fatal(err)
		}

		u.check(t, nil, pillDiffers(x))

		round := u.round(t)
		wantID, wantAnswers := "g2", []reviewdata.Answer(nil)
		if stays {
			wantID, wantAnswers = "g1", []reviewdata.Answer{answer}
		}
		if len(round.Groups) != 1 || round.Groups[0].ID != wantID || !slices.Equal(round.Answers, wantAnswers) {
			t.Errorf("x %s: round = %+v, want group %s with answers %v", x, round, wantID, wantAnswers)
		}
	}
}
