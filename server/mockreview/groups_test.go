package mockreview_test

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/mockapprovals"
	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/server/mockreview"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/mockresults"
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
func (u unionEpic) colorGroup() mockreview.GivenGroup {
	return mockreview.GivenGroup{
		Title: "Pill colour", Reason: "token", Recommendation: string(reviewdata.FixBuild),
		Screens: []mockreview.GivenScreen{{
			Screen:      reviewdata.Screen{File: u.mock, State: "down", Width: "390"},
			Differences: []string{pillID("color", "red", "blue")},
		}},
	}
}

func pillID(property, mock, built string) string {
	return mockreview.DifferenceID(reviewdata.Difference{Part: "pill", Property: property, MockValue: mock, BuiltValue: built})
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

func TestRegroup_AnUncoveredDifferenceOfTwoScreensIsOneGroup(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)
	u.check(t, nil, pillDiffers("14px"))

	u.check(t, nil, func(state string, parts []string) (mockcapture.Compared, error) {
		if state == "up" {
			return colorDiffersEverywhere(state, parts)
		}
		return pillDiffers("14px")(state, parts)
	})

	want := []string{"g2 pill color on 2 screens []: down color up color", "g3 down at 390px []: down box-x"}
	if got := u.groups(t); !slices.Equal(got, want) {
		t.Fatalf("groups = %q, want %q", got, want)
	}

	if err := mockreview.Regroup(u.load(), []mockreview.GivenGroup{u.colorGroup()}); err != nil {
		t.Fatal(err)
	}
	want = []string{"g4 Pill colour [fix]: down color", "g3 down at 390px []: down box-x", "g5 up at 390px []: up color"}
	if got := u.groups(t); !slices.Equal(got, want) {
		t.Errorf("groups with a written one = %q, want %q", got, want)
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

// The older note is on the higher ticket ID, so only the time can pick the newer.
func TestRegroup_AHandedScreenThatFailsToOpenCarriesTheNewestNote(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)
	result := mockresults.Result{File: u.mock, State: "up", Width: "390", Part: "pill", Verdict: "unchecked", Binding: "tree:x"}.Line()
	u.writeTicket(t, "04-t", "implement", "## Mock results\n\n"+result+"\n")
	u.writeTicket(t, "05-t", "implement", "")
	at := time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)
	for _, h := range []struct {
		ticket, note string
		at           time.Time
	}{
		{"04-t", "click Open\n\nthen wait", at.Add(time.Hour)},
		{"05-t", "older", at},
	} {
		if err := mockapprovals.HandToReview(filepath.Join(u.epic, "issues", h.ticket+".md"), []mockmisses.StateKey{{File: u.mock, State: "up"}}, h.note, h.at); err != nil {
			t.Fatal(err)
		}
	}

	u.check(t, nil, func(state string, parts []string) (mockcapture.Compared, error) {
		if state == "up" {
			return mockcapture.Compared{}, &mockcapture.StateFailure{Kind: "click", Click: "#go", Message: "gone"}
		}
		return passingParts(state, parts)
	})

	groups := u.round(t).Groups
	if len(groups) != 1 || len(groups[0].Screens) != 1 {
		t.Fatalf("groups = %+v, want one for the up screen only", groups)
	}
	if got := groups[0]; !strings.Contains(got.Reason, "gone") {
		t.Errorf("reason = %q, want gx's error", got.Reason)
	}
	if got, want := groups[0].Screens[0].Note, "click Open\n\nthen wait"; got != want {
		t.Errorf("note = %q, want %q", got, want)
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

// cannotShow makes the mock unable to show the named parts of the named states,
// and passes everything else.
func cannotShow(why string, parts []string, states ...string) func(string, []string) (mockcapture.Compared, error) {
	return func(state string, listed []string) (mockcapture.Compared, error) {
		got, err := passingParts(state, listed)
		for i := range got.Parts {
			if slices.Contains(parts, got.Parts[i].Name) && slices.Contains(states, state) {
				got.Parts[i].InvalidMock = why
			}
		}
		return got, err
	}
}

// twoWidths adds a wide state beside down and up, with the strip on all four. A
// state has one width, so each width needs its own.
func (u unionEpic) twoWidths(t *testing.T) {
	t.Helper()
	var mock, check string
	for _, s := range [][2]string{{"down", "390"}, {"wide-down", "1280"}, {"up", "390"}, {"wide-up", "1280"}} {
		mock += fmt.Sprintf(`<section data-mock-state=%q data-mock-width=%q data-mock-scenario="s">`+
			`<b data-mock-part="pill"></b><i data-mock-part="strip"></i></section>`+"\n", s[0], s[1])
		check += fmt.Sprintf("- %s, %s, %spx, parts: strip, pill\n", u.mock, s[0], s[1])
	}
	testutil.WriteFile(t, u.epic, "mocks/01.html", mock)
	u.writeTicket(t, "02-b", "implement", "## Mock check\n\n"+check)
}

// stateWidths are the screens of a group as "state width".
func stateWidths(g reviewdata.Group) []string {
	var out []string
	for _, s := range g.Screens {
		out = append(out, s.Screen.State+" "+s.Screen.Width)
	}
	return out
}

func TestRegroup_APartTheMockCannotShowIsOneGroupForAllItsScreens(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)
	u.twoWidths(t)

	u.check(t, nil, cannotShow("hidden", []string{"strip"}, "down", "wide-down", "up", "wide-up"))

	groups := u.round(t).Groups
	if len(groups) != 1 {
		t.Fatalf("groups = %q, want one", u.groups(t))
	}
	want := []string{"down 390", "up 390", "wide-down 1280", "wide-up 1280"}
	if got := stateWidths(groups[0]); !slices.Equal(got, want) {
		t.Errorf("screens = %q, want %q", got, want)
	}
	if got := groups[0].Recommendation; got != string(reviewdata.KeepBuild) {
		t.Errorf("recommendation = %q, want keep", got)
	}
	if got, want := groups[0].Reason, "The mock part strip is hidden."; got != want {
		t.Errorf("reason = %q, want %q", got, want)
	}
}

func TestRegroup_TwoPartsTheMockCannotShowOnOneScreenAreTwoGroups(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)

	u.check(t, nil, cannotShow("missing", []string{"pill", "strip"}, "down", "up"))

	want := []string{
		"g1 The mock cannot show pill [keep]: down  up",
		"g2 The mock cannot show strip [keep]: down",
	}
	if got := u.groups(t); !slices.Equal(got, want) {
		t.Errorf("groups = %q, want %q", got, want)
	}
}

func TestRegroup_APartTheMockCannotShowIsItsOwnGroupAgainAfterAFinish(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)
	want := []string{"g1 The mock cannot show strip [keep]: down"}

	u.check(t, nil, stripHidden)

	if got := u.groups(t); !slices.Equal(got, want) {
		t.Fatalf("groups = %q, want %q", got, want)
	}
	reason := "The mock part strip is hidden."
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

	if err := mockreview.Regroup(u.load(), []mockreview.GivenGroup{u.colorGroup()}); err != nil {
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
		change func(*mockreview.GivenGroup)
		want   string
	}{
		"no title":       {func(g *mockreview.GivenGroup) { g.Title = " " }, "title"},
		"unknown answer": {func(g *mockreview.GivenGroup) { g.Recommendation = "maybe" }, "recommendation"},
		"not open":       {func(g *mockreview.GivenGroup) { g.Screens[0].Differences[0] = pillID("color", "red", "green") }, "not open"},
		"listed twice": {func(g *mockreview.GivenGroup) {
			g.Screens[0].Differences = append(g.Screens[0].Differences, g.Screens[0].Differences[0])
		}, "not open"},
		"no screens":     {func(g *mockreview.GivenGroup) { g.Screens = nil }, `"Pill colour" has no screens`},
		"no differences": {func(g *mockreview.GivenGroup) { g.Screens[0].Differences = nil }, `"Pill colour": down 390 has no differences`},
	} {
		group := u.colorGroup()
		tc.change(&group)
		err := mockreview.Regroup(u.load(), []mockreview.GivenGroup{group})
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
		group.Screens[0].Differences = []string{pillID("box-x", "10px", "14px")}
		if err := mockreview.Regroup(u.load(), []mockreview.GivenGroup{group}); err != nil {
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
