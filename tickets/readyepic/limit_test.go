package readyepic_test

import (
	"testing"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/readybatch"
	"github.com/elentok/gx/tickets/readyepic"
	"github.com/elentok/gx/tickets/schema"
)

const nextReadyEpic = readyEpic + "-2"

func publishLimited(t *testing.T, dir string, limit int, address, file string, parts ...readyepic.Part) {
	t.Helper()
	if len(parts) == 0 {
		parts = []readyepic.Part{partOf(address, 2000, file)}
	}
	_, _, err := readyepic.Publish(readyepic.Request{
		ConversationsDir: t.TempDir(), ProjectDir: dir, Project: "proj",
		From:    readyepic.FollowUp{Address: address, Evidence: "e", Files: []string{file}},
		Harness: "claude", Parts: parts, EpicLimit: limit,
		Limits: readybatch.Limits{MaxFollowUps: 5, MaxWork: 100000},
	})
	if err != nil {
		t.Fatal(err)
	}
}

// followUpTickets are the epic's tickets made from follow-ups.
func followUpTickets(dir, epic string) []tickets.Ticket {
	var out []tickets.Ticket
	for _, tk := range tickets.LoadEpic(dir, epic).Tickets {
		if tk.Type == "implement" {
			out = append(out, tk)
		}
	}
	return out
}

func wantCounts(t *testing.T, dir string, want map[string]int) {
	t.Helper()
	epics, err := tickets.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(epics) != len(want) {
		t.Errorf("project has %d epics, want %v", len(epics), want)
	}
	for epic, n := range want {
		if got := len(followUpTickets(dir, epic)); got != n {
			t.Errorf("%s has %d follow-up tickets, want %d", epic, got, n)
		}
	}
}

func TestPublish_AFullEpicSendsTheNextTicketToASecondOne(t *testing.T) {
	t.Parallel()
	for limit, want := range map[int]map[string]int{
		2: {readyEpic: 2, nextReadyEpic: 1},
		0: {readyEpic: 3},
	} {
		dir := t.TempDir()
		publishLimited(t, dir, limit, "proj:follow-ups/01", "a1/x.go")
		publishLimited(t, dir, limit, "proj:follow-ups/02", "b1/x.go")
		publishLimited(t, dir, limit, "proj:follow-ups/03", "c1/x.go")

		wantCounts(t, dir, want)
		for epic := range want {
			if q := tickets.LoadEpic(dir, epic).QueuedAt; !q.IsZero() {
				t.Errorf("limit %d: %s is queued at %v", limit, epic, q)
			}
		}
	}
}

func TestPublish_ASplitFollowUpThatDoesNotFitGoesWholeIntoTheNextEpic(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	second := partOf("second half", 2000, "d1/x.go")
	second.BlockedBy = []int{1}

	publishLimited(t, dir, 2, "proj:follow-ups/01", "a1/x.go")
	publishLimited(t, dir, 2, "proj:follow-ups/02", "d1/x.go", partOf("first half", 2000, "d1/x.go"), second)

	wantCounts(t, dir, map[string]int{readyEpic: 1, nextReadyEpic: 2})
	got := followUpTickets(dir, nextReadyEpic)
	if len(got) != 2 {
		return
	}
	st, err := schema.ParseTicket(got[1].FilePath())
	if err != nil {
		t.Fatal(err)
	}
	if len(st.BlockedBy) != 1 || string(st.BlockedBy[0]) != got[0].Identifier {
		t.Errorf("second part blocked_by = %v, want [%s]", st.BlockedBy, got[0].Identifier)
	}
}

func TestPublish_AnEpicWithNoFollowUpTicketTakesASplitOverTheLimit(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	publishLimited(t, dir, 1, "proj:follow-ups/01", "a1/x.go", partOf("one", 2000, "a1/x.go"), partOf("two", 2000, "a1/x.go"))
	publishLimited(t, dir, 1, "proj:follow-ups/02", "b1/x.go")

	wantCounts(t, dir, map[string]int{readyEpic: 2, nextReadyEpic: 1})
}

func TestPublish_AFullNewestEpicStillTakesAJoin(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	publishLimited(t, dir, 1, "proj:follow-ups/01", "a1/x.go")
	publishLimited(t, dir, 1, "proj:follow-ups/02", "a1/x.go")
	wantCounts(t, dir, map[string]int{readyEpic: 1})

	publishLimited(t, dir, 1, "proj:follow-ups/03", "b1/x.go")
	wantCounts(t, dir, map[string]int{readyEpic: 1, nextReadyEpic: 1})
}

func TestPublish_AQueuedNewestEpicGivesANewOneEvenWhenAnOlderOneHasRoom(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeEpic(t, dir, readyEpic, readyMD("2026-01-01", ""))
	writeEpic(t, dir, nextReadyEpic, readyMD("2026-02-01", "queued_at: 2026-02-02T00:00:00Z\n"))

	publishLimited(t, dir, 5, "proj:follow-ups/01", "a1/x.go")

	wantCounts(t, dir, map[string]int{readyEpic: 0, nextReadyEpic: 0, readyEpic + "-3": 1})
}

// readyMD is a hand-written Ready epic created on day.
func readyMD(day, extra string) string {
	return "---\nkind: loop\nstatus: open\nready_follow_ups: true\ncreated_at: " + day + "T00:00:00Z\n" + extra + "---\n\n# e\n"
}

func TestPublish_ATicketGoesIntoTheNewestEpicByCreationTime(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeEpic(t, dir, readyEpic, readyMD("2026-01-01", ""))
	writeEpic(t, dir, nextReadyEpic, readyMD("2026-02-01", ""))

	publishLimited(t, dir, 5, "proj:follow-ups/01", "a1/x.go")

	wantCounts(t, dir, map[string]int{readyEpic: 0, nextReadyEpic: 1})
}

func TestFull_CountsOnlyUncancelledTicketsMadeFromFollowUps(t *testing.T) {
	t.Parallel()
	judged := tickets.Ticket{Identifier: "02", Type: "implement", Status: "open", OriginalAddress: schema.OriginalAddresses{"proj:follow-ups/01"}}
	cancelled := judged
	cancelled.Status = string(schema.StatusCancelled)
	// gx stamps a ticket that no follow-up made with its own address.
	own := func(typ string) tickets.Ticket {
		return tickets.Ticket{Identifier: "03", Type: typ, Status: "open", OriginalAddress: schema.OriginalAddresses{"proj:e/03"}}
	}
	parent := "01"
	reviewFix := own("implement")
	reviewFix.Parent = &parent
	for _, tc := range []struct {
		name  string
		other tickets.Ticket
		limit int
		want  bool
	}{
		{"two follow-up tickets", judged, 2, true},
		{"over a lowered limit", judged, 1, true},
		{"cancelled", cancelled, 2, false},
		{"code review", own("code-review"), 2, false},
		{"review fix", reviewFix, 2, false},
		{"added by a person", own("implement"), 2, false},
		{"no limit", judged, 0, false},
	} {
		epic := tickets.Epic{Name: "e", Tickets: []tickets.Ticket{judged, tc.other}}
		if got := readyepic.Full(epic, tc.limit); got != tc.want {
			t.Errorf("Full(%s, %d) = %v, want %v", tc.name, tc.limit, got, tc.want)
		}
	}
}
