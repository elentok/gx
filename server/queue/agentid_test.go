package queue_test

import (
	"testing"

	"github.com/elentok/gx/server/queue"
)

func TestAgentID(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		address string
		want    string
	}{
		{"first project", "proj:one-offs/01", "queue-proj~one-offs~01"},
		{"same epic and number in another project", "other:one-offs/01", "queue-other~one-offs~01"},
		{
			"long epic name is not shortened",
			"proj:a-very-long-epic-name-that-passes-the-label-cap/01",
			"queue-proj~a-very-long-epic-name-that-passes-the-label-cap~01",
		},
		{"lettered ticket id", "proj:epic-a/12a1", "queue-proj~epic-a~12a1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := queue.AgentID(tc.address); got != tc.want {
				t.Errorf("AgentID(%q) = %q, want %q", tc.address, got, tc.want)
			}
		})
	}
}
