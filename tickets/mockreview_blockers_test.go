package tickets

import (
	"slices"
	"testing"
)

func TestUnresolvedBlockers_MockReview(t *testing.T) {
	parent := func(id string) *string { return &id }
	tk := func(n int, id, kind string) Ticket {
		return Ticket{Number: n, Identifier: id, Type: kind, Status: "open"}
	}
	fork := func(n int, id, of string) Ticket {
		child := tk(n, id, "implement")
		child.Parent = parent(of)
		return child
	}
	verify := tk(3, "03", "verify")
	verify.BlockedBy = []string{"01", "04", "04a"}
	epic := Epic{Tickets: []Ticket{
		tk(1, "01", "implement"),
		fork(1, "01a", "01"),
		tk(2, "02", "code-review"),
		verify,
		fork(3, "03a", "03"),
		tk(4, "04", "mock-review"),
		fork(4, "04a", "04"),
	}}

	for _, c := range []struct {
		name   string
		ticket int
		want   []string
	}{
		{"mock review waits on every other ticket", 5, []string{"01", "01a", "02", "03", "03a"}},
		{"code review skips the mock review subtree", 2, []string{"01", "01a"}},
		{"verify drops literal mock review tokens", 3, []string{"01", "02"}},
	} {
		if got := epic.UnresolvedBlockers(epic.Tickets[c.ticket]); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
