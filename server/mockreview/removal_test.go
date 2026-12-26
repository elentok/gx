package mockreview_test

import (
	"context"
	"io"
	"path/filepath"
	"slices"
	"testing"

	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/server/mockreview"
	reviewdata "github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/mockrun"
	"github.com/elentok/gx/tickets/ticketlog"
)

// remove logs the Person's approved removal of unit on the ticket name.
func (u unionEpic) remove(t *testing.T, name, unit string) {
	t.Helper()
	path := filepath.Join(u.epic, "issues", name+".md")
	q, err := ticketlog.AppendLog(path, ticketlog.LogEvent{Type: ticketlog.EventPauseQuestion, By: "agent", Summary: "remove?", Handoff: "h", Block: "type: yes-no\nunit: " + unit + "\n"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = ticketlog.AppendLog(path, ticketlog.LogEvent{Type: ticketlog.EventPauseAnswer, By: ticketlog.SourceWeb, Summary: "answer", Question: q.Seq, Source: ticketlog.SourceWeb, Choice: "yes"})
	if err != nil {
		t.Fatal(err)
	}
}

func (u unionEpic) downScreen() reviewdata.Screen {
	return reviewdata.Screen{File: u.mock, State: "down", Width: "390"}
}

func absentPill(u unionEpic) reviewdata.Approval {
	return reviewdata.Approval{Screen: u.downScreen(), Part: "pill", Property: "part", MockValue: "present", BuiltValue: "absent"}
}

func TestUnion_LeavesOutWhatThePersonRemoved(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		units []string
		want  []string
	}{
		"a part on its state only": {units: []string{"down | pill"}, want: []string{"down 390 strip", "up 390 pill"}},
		"every part of a screen":   {units: []string{"down | pill", "down | strip"}, want: []string{"up 390 pill"}},
		"a state":                  {units: []string{"down"}, want: []string{"up 390 pill"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := newUnionEpic(t)
			for _, unit := range tc.units {
				u.remove(t, "01-a", unit)
			}

			if got := unitNames(u.load()); !slices.Equal(got, tc.want) {
				t.Errorf("union = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRegroup_ShowsNoDifferenceOfARemovedPart(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)
	err := reviewdata.Update(u.epic, func(d *reviewdata.Data) error {
		d.SetMeasurement(reviewdata.Measurement{GroupScreen: reviewdata.GroupScreen{
			Screen:      u.downScreen(),
			Differences: []reviewdata.Difference{{Part: "pill", Property: "color", MockValue: "red", BuiltValue: "blue"}},
		}})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	u.remove(t, "01-a", "down | pill")

	if err := mockreview.Regroup(u.load(), nil); err != nil {
		t.Fatal(err)
	}

	data, err := reviewdata.Load(u.epic)
	if err != nil {
		t.Fatal(err)
	}
	if got := data.Unfinished(); len(got) != 0 {
		t.Errorf("groups = %+v, want none", got)
	}
}

// answerUnshowablePill finishes a round that answered the pill, which the mock
// could not show in the up state.
func (u unionEpic) answerUnshowablePill(t *testing.T, answer reviewdata.Answer) {
	t.Helper()
	u.check(t, nil, cannotShow("hidden", []string{"pill"}, "up"))
	if err := reviewdata.Update(u.epic, func(d *reviewdata.Data) error {
		answer.Group = d.Rounds[0].Groups[0].ID
		d.Rounds[0].Answers = []reviewdata.Answer{answer}
		d.Rounds[0].Finished = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestCheck_AnAnsweredUnshowablePartIsNotAskedOnAScreenMeasuredLater(t *testing.T) {
	t.Parallel()
	for name, answer := range map[string]reviewdata.Answer{
		"keep":        {Choice: reviewdata.KeepBuild},
		"a noted fix": {Choice: reviewdata.FixBuild, Note: "add the pill"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := newUnionEpic(t)
			u.answerUnshowablePill(t, answer)

			got := u.check(t, nil, cannotShow("hidden", []string{"pill"}, "down", "up"))

			if got.Outcome != mockreview.Clean {
				t.Errorf("check = %+v, want clean", got)
			}
			data, err := reviewdata.Load(u.epic)
			if err != nil {
				t.Fatal(err)
			}
			if len(data.Rounds) != 1 {
				t.Errorf("rounds = %+v, want no new one", data.Rounds)
			}
		})
	}
}

func TestCheck_AnAnsweredUnshowablePartLeavesOtherScreensChecked(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		later func(state string, parts []string) (mockcapture.Compared, error)
		group string
	}{
		"a mock that shows the part": {later: colorDiffers, group: "g1 down at 390px []: down color"},
		"a screen that does not open": {
			later: func(state string, parts []string) (mockcapture.Compared, error) {
				if state == "down" {
					return mockcapture.Compared{}, &mockcapture.StateFailure{Kind: "open", Message: "no page"}
				}
				return passingParts(state, parts)
			},
			group: "g1 down at 390px did not open [fix]: down",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := newUnionEpic(t)
			u.answerUnshowablePill(t, reviewdata.Answer{Choice: reviewdata.KeepBuild})
			if got := u.check(t, nil, cannotShow("hidden", []string{"pill"}, "down")); got.Outcome != mockreview.Clean {
				t.Fatalf("check of the answered part = %+v, want clean", got)
			}

			got := u.check(t, nil, tc.later)

			if got.Outcome != mockreview.NeedsReview || !got.Open {
				t.Errorf("check = %+v, want an open review", got)
			}
			if groups := u.groups(t); !slices.Equal(groups, []string{tc.group}) {
				t.Errorf("groups = %q, want %q", groups, tc.group)
			}
		})
	}
}

// pillAbsent has no pill in the down state.
func pillAbsent(state string, parts []string) (mockcapture.Compared, error) {
	got, err := passingParts(state, parts)
	if state == "down" && slices.Contains(parts, "pill") {
		i := slices.Index(parts, "pill")
		got.Parts[i].Differences = []reviewdata.Difference{{Part: "pill", Property: "part", MockValue: "present", BuiltValue: "absent"}}
	}
	return got, err
}

func TestCheck_AKeptMissingPartLeavesTheStoredMockThenTheRun(t *testing.T) {
	t.Parallel()
	u := newUnionEpic(t)
	if got := u.check(t, nil, pillAbsent); got.Outcome != mockreview.NeedsReview {
		t.Fatalf("first check = %+v, want needs review", got)
	}
	err := reviewdata.Update(u.epic, func(d *reviewdata.Data) error {
		d.Approvals = []reviewdata.Approval{absentPill(u)}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var updated []string
	var dropped bool
	update := func(d *mockrun.Deps) {
		d.Repair = func(_ context.Context, _ mockcapture.Browser, req mockcapture.RepairRequest, _ io.Writer) error {
			updated = append(updated, req.State)
			dropped = req.MayDrop("pill") && !req.MayDrop("strip")
			return nil
		}
	}

	if got := u.check(t, update, pillAbsent); got.Outcome != mockreview.Clean {
		t.Fatalf("check after Keep = %+v, want clean", got)
	}
	if !slices.Equal(updated, []string{"down"}) || !dropped {
		t.Errorf("updated = %q, dropped pill = %v, want the down state without its pill", updated, dropped)
	}

	var compared []string
	u.check(t, update, func(state string, parts []string) (mockcapture.Compared, error) {
		if state == "down" {
			compared = parts
		}
		return passingParts(state, parts)
	})
	if !slices.Equal(compared, []string{"strip"}) {
		t.Errorf("compared after the update = %q, want only strip", compared)
	}
}
