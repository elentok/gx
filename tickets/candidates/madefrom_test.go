package candidates_test

import (
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/candidates"
)

func TestMadeFrom_OneRowPerPromotedFollowUpOfAnUnbuiltTicket(t *testing.T) {
	promoted := func(id string, orig string) tickets.Ticket {
		f := ticket(id, "cancelled", orig)
		f.Body = "## Resolution\n\n- reason: promoted\n"
		return f
	}
	merged := epic("merged", ticket("01", "done", "p:follow-ups/20"))
	merged.MergedAt = time.Now()
	live := []tickets.Epic{
		epic("follow-ups-archived", promoted("04", "p:follow-ups/04"), promoted("05", "p:follow-ups/05")),
		epic("work",
			ticket("01", "done", "p:follow-ups/04", "p:follow-ups/05"),
			ticket("02", "open", "p:follow-ups/99"),
			ticket("03", "open")),
		merged,
		epic("follow-ups", ticket("01", "draft")),
	}

	var got []string
	for _, m := range candidates.MadeFrom("p", live, nil, false) {
		got = append(got, m.Address.String()+" <- "+m.Origin.String()+" ("+m.FollowUp.Identifier+")")
	}

	want := []string{"p:work/01 <- p:follow-ups/04 (04)", "p:work/01 <- p:follow-ups/05 (05)"}
	if !slices.Equal(got, want) {
		t.Errorf("MadeFrom() = %q, want %q", got, want)
	}
}

func TestList_UnbuiltRowNamesItsFollowUp(t *testing.T) {
	live := []tickets.Epic{
		epic("work", ticket("01", "done", "p:follow-ups/05", "p:follow-ups/06"), ticket("02", "done", "p:follow-ups/07")),
	}

	origins := map[string]string{}
	for _, c := range candidates.List("p", live, nil, false) {
		origins[c.Address.String()] = c.Origin.String()
	}

	// A ticket made from one follow-up keeps its own row; one made from several
	// gets a row per follow-up.
	want := map[string]string{"p:work/02": "p:follow-ups/07", "p:follow-ups/05": "p:follow-ups/05", "p:follow-ups/06": "p:follow-ups/06"}
	for a, o := range want {
		if origins[a] != o {
			t.Errorf("row %s has origin %q, want %q (all: %v)", a, origins[a], o, origins)
		}
	}
}
