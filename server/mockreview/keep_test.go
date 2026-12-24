package mockreview_test

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/server/mockreview"
	reviewdata "github.com/elentok/gx/tickets/mockreview"
)

// differsWithout is pillDiffers with pictures, a colour difference in the up
// state too, and the named states not opening.
func differsWithout(closed ...string) func(string, []string) (mockcapture.Compared, error) {
	return func(state string, parts []string) (mockcapture.Compared, error) {
		if slices.Contains(closed, state) {
			failed := mockcapture.Compared{Mock: mockcapture.Picture{PNG: []byte("later mock")}}
			return failed, &mockcapture.StateFailure{Kind: "click", Click: "#go", Message: "gone"}
		}
		got, err := pillDiffers("14px")(state, parts)
		if state == "up" {
			got.Parts[0].Differences = []reviewdata.Difference{{Part: "pill", Property: "color", MockValue: "red", BuiltValue: "blue"}}
		}
		got.Mock.PNG, got.Build.PNG = []byte("mock"), []byte("build")
		return got, err
	}
}

// bothColors is what an agent gives: one group over both screens.
func (u unionEpic) bothColors() []reviewdata.Group {
	group := u.colorGroup()
	up := group.Screens[0]
	up.Screen.State = "up"
	group.Screens = append(group.Screens, up)
	return []reviewdata.Group{group}
}

func (u unionEpic) data(t *testing.T) reviewdata.Data {
	t.Helper()
	data, err := reviewdata.Load(u.epic)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func (u unionEpic) pictures(t *testing.T) map[string]string {
	t.Helper()
	dir := reviewdata.PicturesDir(u.epic)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, entry := range entries {
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		out[entry.Name()] = string(raw)
	}
	return out
}

// answerEveryGroup answers the first group screen by screen and the others whole.
func (u unionEpic) answerEveryGroup(t *testing.T) {
	t.Helper()
	err := reviewdata.Update(u.epic, func(d *reviewdata.Data) error {
		round := &d.Rounds[len(d.Rounds)-1]
		first := round.Groups[0]
		round.Each = []string{first.ID}
		for _, s := range first.Screens {
			round.Answers = append(round.Answers, reviewdata.Answer{Group: first.ID, Screen: &s.Screen, Choice: reviewdata.KeepBuild, Note: "fine"})
		}
		for _, g := range round.Groups[1:] {
			round.Answers = append(round.Answers, reviewdata.Answer{Group: g.ID, Choice: reviewdata.FixBuild})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestRegroup_AScreenThatDidNotOpenKeepsItsItemsAndAnswers(t *testing.T) {
	t.Parallel()
	for name, closed := range map[string][]string{
		"every screen":                 {"down", "up"},
		"one screen of a shared group": {"up"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := newUnionEpic(t)
			u.check(t, nil, differsWithout())
			if err := mockreview.Regroup(u.load(), u.bothColors()); err != nil {
				t.Fatal(err)
			}
			u.answerEveryGroup(t)
			before, pictures := u.data(t), u.pictures(t)

			got := u.check(t, nil, differsWithout(closed...))

			if got.Outcome != mockreview.NeedsReview || !got.Open {
				t.Errorf("result = %+v, want needs review, open", got)
			}
			if after := u.data(t); !reflect.DeepEqual(after, before) {
				t.Errorf("after the check: data = %+v, want %+v", after, before)
			}
			if after := u.pictures(t); !reflect.DeepEqual(after, pictures) {
				t.Errorf("after the check: pictures = %q, want %q", after, pictures)
			}
			if err := mockreview.Regroup(u.load(), u.bothColors()); err != nil {
				t.Fatalf("Regroup after the check: %v", err)
			}
			if after := u.data(t); !reflect.DeepEqual(after, before) {
				t.Errorf("after Regroup: data = %+v, want %+v", after, before)
			}
		})
	}
}

func TestRegroup_OnlyAScreenWithNoEarlierItemGetsADidNotOpenGroup(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)
	u.check(t, nil, pillDiffers("14px"))
	want := []string{"g1 down at 390px []: down color+box-x", "g2 up at 390px did not open [fix]: up"}

	// The second run has the earlier "did not open" item, which stays.
	for range 2 {
		u.check(t, nil, differsWithout("down", "up"))

		if got := u.groups(t); !slices.Equal(got, want) {
			t.Errorf("groups = %q, want %q", got, want)
		}
	}
}

func TestRegroup_AScreenThatDidNotOpenKeepsItsPartTheMockCannotShow(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)
	u.check(t, nil, func(state string, parts []string) (mockcapture.Compared, error) {
		got, err := pillDiffers("14px")(state, parts)
		for i := range got.Parts {
			if got.Parts[i].Name == "strip" {
				got.Parts[i].InvalidMock = "hidden"
			}
		}
		return got, err
	})
	u.answerEveryGroup(t)
	before := u.round(t)

	u.check(t, nil, differsWithout("down"))

	// The up screen differs now, so it is the one new group.
	after := u.round(t)
	if len(after.Groups) != 3 {
		t.Fatalf("groups = %+v, want the two earlier ones and one for up", after.Groups)
	}
	kept := []reviewdata.Group{after.Groups[0], after.Groups[2]}
	if !reflect.DeepEqual(kept, before.Groups) || !reflect.DeepEqual(after.Answers, before.Answers) || !slices.Equal(after.Each, before.Each) {
		t.Errorf("round = %+v, want the groups and answers of %+v", after, before)
	}
}

func TestRegroup_AfterAFinishAScreenThatDoesNotOpenGetsADidNotOpenGroup(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)
	u.check(t, nil, pillDiffers("14px"))
	if err := reviewdata.Update(u.epic, func(d *reviewdata.Data) error {
		d.Rounds[0].Finished = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	u.check(t, nil, differsWithout("down", "up"))

	want := []string{"g1 down at 390px did not open [fix]: down", "g2 up at 390px did not open [fix]: up"}
	if got := u.groups(t); !slices.Equal(got, want) {
		t.Errorf("groups = %q, want %q", got, want)
	}
	if got := u.data(t).Measurements; len(got) != 0 {
		t.Errorf("measurements = %+v, want none", got)
	}
}
