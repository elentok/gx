package judgeplay

import (
	"encoding/json"
	"strings"
	"testing"

	wirejudges "github.com/elentok/gx/server/wire/judges"
)

const sampleAssignment = "# Assignment, part 1 of 1\n# Title of it\n\njudge: %s\n\n## Backlogs\n\n- ideas\n\n## Open follow-ups\n\n- demo:follow-ups/01: older\n\n## Unbuilt tickets\n\nNone.\n"

func decide(t *testing.T, directive string, refuse bool) []wirejudges.Result {
	t.Helper()
	raws, err := Decide(strings.Replace(sampleAssignment, "%s", directive, 1), refuse)
	if err != nil {
		t.Fatal(err)
	}
	var out []wirejudges.Result
	for _, raw := range raws {
		var r wirejudges.Result
		if err := json.Unmarshal(raw, &r); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

func TestDecide_PicksTheResultFromTheDirective(t *testing.T) {
	t.Parallel()
	if got := decide(t, "close duplicate follow-up", false)[0]; got.CloseReason != wirejudges.CloseDuplicate || got.DuplicateOf != "demo:follow-ups/01" {
		t.Errorf("duplicate = %+v", got)
	}
	if got := decide(t, "backlog research", false)[0]; got.Backlog != "ideas" || got.BacklogType != wirejudges.BacklogResearch {
		t.Errorf("backlog = %+v", got)
	}
	got := decide(t, "ready cause=lock files=a.go,b.go estimate=90000 parts=3", false)[0]
	if len(got.Parts) != 3 || got.Parts[1].Estimate != 30000 || got.Parts[2].BlockedBy[0] != 2 || got.Parts[0].Files[1] != "b.go" {
		t.Errorf("ready = %+v", got)
	}
	if got := decide(t, "ready same=demo:ready-follow-ups/01", false)[0]; got.SameCause != "demo:ready-follow-ups/01" {
		t.Errorf("same cause = %q", got.SameCause)
	}
	if got := decide(t, "ready-question", false)[0]; got.Question == nil || got.Result != wirejudges.ResultReadyQuestion {
		t.Errorf("question = %+v", got)
	}
}

func TestDecide_RefusesFirstAndAnswersWithReadyAfterANote(t *testing.T) {
	t.Parallel()
	if got := decide(t, "close fixed", true); len(got) != 2 || got[0].CloseReason != "" || got[1].CloseReason != wirejudges.CloseFixed {
		t.Errorf("refuse first = %+v", got)
	}
	raws, err := Decide("=== gx person note k ===\nx\n=== end gx person note k ===\n"+strings.Replace(sampleAssignment, "%s", "ready-question", 1), false)
	if err != nil {
		t.Fatal(err)
	}
	var r wirejudges.Result
	_ = json.Unmarshal(raws[0], &r)
	if r.Result != wirejudges.ResultReady || r.Question != nil {
		t.Errorf("after a note = %+v", r)
	}
}
