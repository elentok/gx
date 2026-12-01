package judges_test

import (
	"context"
	"slices"
	"testing"

	"github.com/elentok/gx/server/servertest"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
)

func (r rig) tools(t *testing.T, address tickets.Address) wirejudges.Tools {
	t.Helper()
	got, err := r.h.Client.Judges.Tools(context.Background(), address.String())
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func (r rig) isReady(t *testing.T, address tickets.Address) bool {
	t.Helper()
	ready, err := r.judges.IsReady(address)
	if err != nil {
		t.Fatal(err)
	}
	return ready
}

func TestTools_ListGitHistoryOnlyForAProjectWithGit(t *testing.T) {
	base := []string{"read_assignment", "submit_result", "open_ticket"}
	for name, c := range map[string]struct {
		seed func(t *testing.T, store string)
		want []string
	}{
		"git": {func(t *testing.T, store string) {
			servertest.SetProjectRepo(t, store, "proj", testutil.TempRepo(t))
		}, append(slices.Clone(base), "git_history")},
		"no git": {nil, base},
	} {
		t.Run(name, func(t *testing.T) {
			r := start(t, func(store string) {
				if c.seed != nil {
					c.seed(t, store)
				}
			})
			r.create(t, judge, "")

			got := r.tools(t, judge)

			if got.Refused || !slices.Equal(got.Tools, c.want) {
				t.Errorf("got %+v, want the tools %v", got, c.want)
			}
		})
	}
}

func TestReady_IsRecordedOnTheJudge(t *testing.T) {
	r := start(t, nil)
	r.create(t, judge, "")
	if r.isReady(t, judge) {
		t.Fatal("a new judge is ready")
	}

	got, err := r.h.Client.Judges.Ready(context.Background(), judge.String())

	if err != nil || got.Refused {
		t.Fatalf("got %+v, err = %v", got, err)
	}
	if !r.isReady(t, judge) {
		t.Error("the ready call was not recorded")
	}
}

func TestToolsAndReady_RefuseAnUnknownJudge(t *testing.T) {
	r := start(t, nil)

	if got := r.tools(t, judge); got.Reason != wirejudges.ReasonUnknownJudge || len(got.Tools) > 0 {
		t.Errorf("tools = %+v, want an unknown-judge refusal", got)
	}
	got, err := r.h.Client.Judges.Ready(context.Background(), judge.String())
	if err != nil || got.Reason != wirejudges.ReasonUnknownJudge {
		t.Errorf("ready = %+v, err = %v, want an unknown-judge refusal", got, err)
	}
	if r.isReady(t, judge) {
		t.Error("an unknown judge is ready")
	}
}

func TestSubmit_IsRefusedWithTheReason(t *testing.T) {
	r := start(t, nil)
	r.create(t, judge, "")
	other := tickets.Address{Project: "proj", Epic: "follow-ups", ID: "06"}

	for name, c := range map[string]struct {
		judge, followUp tickets.Address
		reason          string
	}{
		"an unknown judge":    {other, judged, wirejudges.ReasonUnknownJudge},
		"another follow-up":   {judge, other, wirejudges.ReasonWrongFollowUp},
		"the bound follow-up": {judge, judged, wirejudges.ReasonCannotSave},
	} {
		got, err := r.h.Client.Judges.Submit(context.Background(), wirejudges.SubmitRequest{
			Judge: c.judge.String(), FollowUp: c.followUp.String(),
			Result: wirejudges.Result{Result: wirejudges.ResultClose, Evidence: "abc1234"},
		})
		if err != nil {
			t.Fatal(err)
		}
		if !got.Refused || got.Reason != c.reason || got.Message == "" {
			t.Errorf("%s: got %+v, want a %s refusal", name, got, c.reason)
		}
	}
}
