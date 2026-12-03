package candidates_test

import (
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/candidates"
	"github.com/elentok/gx/tickets/schema"
)

func ticket(id, status string, originals ...string) tickets.Ticket {
	return tickets.Ticket{Identifier: id, Title: "T" + id, Status: status, OriginalAddress: schema.OriginalAddresses(originals)}
}

func epic(name string, ts ...tickets.Ticket) tickets.Epic {
	return tickets.Epic{Name: name, Tickets: ts}
}

func rows(list []candidates.Candidate) []string {
	var out []string
	for _, c := range list {
		out = append(out, string(c.Kind)+" "+c.Address.String()+" "+c.Ticket.Title)
	}
	slices.Sort(out)
	return out
}

func TestList_Candidates(t *testing.T) {
	merged := epic("merged", ticket("01", "done", "p:follow-ups/09"))
	merged.MergedAt = time.Now()
	backlog := epic("later", ticket("01", "open"), ticket("02", "done"), ticket("03", "open", "p:follow-ups/08"))
	backlog.IsBacklog = true
	promoted := ticket("04", "cancelled", "p:follow-ups/04")
	promoted.Body = "## Resolution\n\n- reason: promoted\n"
	live := []tickets.Epic{
		epic("follow-ups", ticket("01", "draft"), ticket("02", "open"), ticket("03", "claimed")),
		epic("follow-ups-archived", promoted, ticket("07", "done", "p:follow-ups/07")),
		epic("work", ticket("01", "done", "p:follow-ups/04", "p:follow-ups/05"), ticket("02", "cancelled", "p:follow-ups/06"), ticket("03", "open")),
		merged,
		backlog,
	}
	archived := []tickets.Epic{epic("old", ticket("01", "done", "p:follow-ups/10"))}

	got := rows(candidates.List("p", live, archived, false))
	want := []string{
		"backlog p:later/01 T01",
		"backlog p:later/03 T03",
		"follow-up p:follow-ups/01 T01",
		"follow-up p:follow-ups/02 T02",
		"unbuilt p:follow-ups-archived/04 T04",
		// A follow-up that no loaded epic holds keeps its row under the batch title.
		"unbuilt p:follow-ups/05 T01",
		"unbuilt p:old/01 T01",
		"unbuilt p:work/01 T01",
	}
	if !slices.Equal(got, want) {
		t.Errorf("List() =\n%q\nwant\n%q", got, want)
	}
}

func TestUnbuilt(t *testing.T) {
	merged := tickets.Epic{MergedAt: time.Now()}
	for _, tc := range []struct {
		name   string
		epic   tickets.Epic
		status string
		noGit  bool
		want   bool
	}{
		{"done, not merged", tickets.Epic{}, "done", false, true},
		{"merged", merged, "done", false, false},
		{"cancelled", tickets.Epic{}, "cancelled", false, false},
		{"done without git", tickets.Epic{}, "done", true, false},
		{"open without git", tickets.Epic{}, "open", true, true},
	} {
		if got := candidates.Unbuilt(tc.epic, ticket("01", tc.status), tc.noGit); got != tc.want {
			t.Errorf("%s: Unbuilt() = %v, want %v", tc.name, got, tc.want)
		}
	}

	for _, name := range []string{tickets.OneOffsEpic, tickets.ArchivedOneOffsEpic} {
		for _, tc := range []struct {
			name     string
			status   string
			mergedAt time.Time
			want     bool
		}{
			{"done", "done", time.Time{}, false},
			{"open", "open", time.Time{}, true},
			{"open, merged", "open", merged.MergedAt, true},
			{"cancelled", "cancelled", time.Time{}, false},
		} {
			e := tickets.Epic{Name: name, MergedAt: tc.mergedAt}
			if got := candidates.Unbuilt(e, ticket("01", tc.status), false); got != tc.want {
				t.Errorf("%s, %s: Unbuilt() = %v, want %v", name, tc.name, got, tc.want)
			}
		}
	}
}

func TestList_ADoneOneOffIsNotACandidate(t *testing.T) {
	promoted := func(id string, orig string) tickets.Ticket {
		f := ticket(id, "cancelled", orig)
		f.Body = "## Resolution\n\n- reason: promoted\n"
		return f
	}
	live := []tickets.Epic{
		epic(tickets.ArchivedFollowUpsEpic, promoted("04", "p:follow-ups/04"), promoted("05", "p:follow-ups/05")),
		epic(tickets.OneOffsEpic,
			ticket("01", "done", "p:follow-ups/04"),
			ticket("02", "open", "p:follow-ups/05")),
	}

	got := rows(candidates.List("p", live, nil, false))
	if want := []string{"unbuilt p:one-offs/02 T02"}; !slices.Equal(got, want) {
		t.Errorf("List() = %q, want %q", got, want)
	}

	var made []string
	for _, m := range candidates.MadeFrom("p", live, nil, false) {
		made = append(made, m.Address.String())
	}
	if want := []string{"p:one-offs/02"}; !slices.Equal(made, want) {
		t.Errorf("MadeFrom() = %q, want %q", made, want)
	}
}
