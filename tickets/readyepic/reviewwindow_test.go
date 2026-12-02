package readyepic_test

import (
	"testing"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/readyepic"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/typedticket"
)

func reviewWindow(t *testing.T, dir string) (got, want int) {
	t.Helper()
	epic := tickets.LoadEpic(dir, readyEpic)
	for _, tk := range epic.Tickets {
		if tk.Type == string(schema.TypeCodeReview) {
			st, err := schema.ParseTicket(tk.FilePath())
			if err != nil {
				t.Fatal(err)
			}
			return st.ExpectedContextWindow, typedticket.CodeReviewContextWindow(epic)
		}
	}
	t.Fatal("no code review ticket")
	return 0, 0
}

func TestReviewWindow_FollowsThePublishedAndRemovedTickets(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	publishAs(t, dir, "proj:follow-ups/05", "claude", nil, partOf("One", 3000), partOf("Two", 3000), partOf("Three", 3000))
	got, want := reviewWindow(t, dir)
	if base := typedticket.CodeReviewContextWindow(tickets.Epic{}); want <= base || got != want {
		t.Fatalf("after publish: window = %d, want %d (above the %d base)", got, want, base)
	}

	publishAs(t, dir, "proj:follow-ups/06", "codex", nil, partOf("Four", 3000))
	if got, want := reviewWindow(t, dir); got != want {
		t.Errorf("after a second publish: window = %d, want %d", got, want)
	}

	if err := readyepic.Remove(readyepic.RemoveRequest{Project: "proj", ProjectDir: dir, Origins: []string{"proj:follow-ups/06"}}); err != nil {
		t.Fatal(err)
	}
	if got, want := reviewWindow(t, dir); got != want {
		t.Errorf("after remove: window = %d, want %d", got, want)
	}
}
