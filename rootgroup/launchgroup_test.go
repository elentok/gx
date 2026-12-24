package rootgroup

import (
	"testing"

	"github.com/elentok/gx/tickets/schema"
)

func TestClassify_MockReviewSkillCountsAsCodeReview(t *testing.T) {
	got := Classify(Input{Opening: Opening{Found: true, Command: "gx-mock-review"}})
	if got.Group != LaunchGroup(schema.TypeCodeReview) {
		t.Errorf("Classify(gx-mock-review) = %q, want the code review group", got.Group)
	}
}

func TestLaunchGroup_MockReviewCountsAsCodeReview(t *testing.T) {
	if got, want := LaunchGroup(schema.TypeMockReview), LaunchGroup(schema.TypeCodeReview); got != want {
		t.Errorf("LaunchGroup(mock-review) = %q, want %q", got, want)
	}
}
