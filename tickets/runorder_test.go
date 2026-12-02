package tickets

import (
	"slices"
	"strings"
	"testing"
	"time"
)

type roOpt func(*Ticket)

func roTicket(id, status string, opts ...roOpt) Ticket {
	number, _ := splitBlockedByToken(id)
	t := Ticket{Number: number, Identifier: id, Status: status}
	for _, opt := range opts {
		opt(&t)
	}
	return t
}

func roAt(hour int) time.Time { return time.Date(2026, 1, 1, hour, 0, 0, 0, time.UTC) }

func roClaimed(hour int) roOpt   { return func(t *Ticket) { t.ClaimedAt = roAt(hour) } }
func roDone(hour int) roOpt      { return func(t *Ticket) { t.DoneAt = roAt(hour) } }
func roCancelled(hour int) roOpt { return func(t *Ticket) { t.CancelledAt = roAt(hour) } }
func roBy(ids ...string) roOpt   { return func(t *Ticket) { t.BlockedBy = ids } }
func roUnder(id string) roOpt    { return func(t *Ticket) { t.Parent = &id } }
func roType(kind string) roOpt   { return func(t *Ticket) { t.Type = kind } }

func TestEpic_RunOrder(t *testing.T) {
	t.Parallel()
	review, verify := roType("code-review"), roType("verify")
	cases := []struct {
		name    string
		tickets []Ticket
		want    string
	}{
		{"started by claim time, else close time, else first by id", []Ticket{
			roTicket("01", "done", roClaimed(5)),
			roTicket("02", "done", roDone(3)),
			roTicket("03", "cancelled", roCancelled(4)),
			roTicket("05", "done"),
			roTicket("04", "error"),
			roTicket("06", "done", roClaimed(2), roDone(9)),
			roTicket("08", "claimed", roClaimed(1)),
			roTicket("07", "claimed", roClaimed(1)),
		}, "04 05 07 08 06 02 03 01"},
		{"paused sorts at its claim time, reopened is not started", []Ticket{
			roTicket("01", "open", roClaimed(1)),
			roTicket("02", "done", roClaimed(4)),
			roTicket("03", "paused", roClaimed(3)),
			roTicket("04", "claimed", roClaimed(2), roBy("01")),
		}, "03 02 01 04"},
		{"blockers first, then the lowest free id", []Ticket{
			roTicket("01", "open", roBy("03")),
			roTicket("02", "open"),
			roTicket("03", "open"),
			roTicket("04", "open", roBy("99")),
		}, "02 03 01 04"},
		{"code review after ordinary, verify after code review", []Ticket{
			roTicket("01", "open", verify),
			roTicket("02", "open", review),
			roTicket("03", "open"),
		}, "03 02 01"},
		{"verify is ordinary with no unfinished code review", []Ticket{
			roTicket("01", "done", review),
			roTicket("02", "cancelled", review),
			roTicket("03", "open", verify),
			roTicket("04", "open"),
		}, "01 02 03 04"},
		{"drafts and what they hold come last", []Ticket{
			roTicket("01", "draft"),
			roTicket("02", "open", roBy("01")),
			roTicket("03", "open", roBy("02")),
			roTicket("04", "open", roBy("05")),
			roTicket("05", "done"),
			roTicket("05a", "draft", roUnder("05")),
			roTicket("06", "open"),
		}, "05 05a 06 01 02 03 04"},
		{"a draft parent holds its fork", []Ticket{
			roTicket("01", "draft"),
			roTicket("01a", "open", roUnder("01")),
			roTicket("01b", "open", roUnder("01"), roType("investigate")),
		}, "01 01b 01a"},
		{"a blocked_by cycle next to a draft", []Ticket{
			roTicket("01", "open", roBy("02")),
			roTicket("02", "open", roBy("01", "03")),
			roTicket("03", "draft"),
			roTicket("04", "open"),
		}, "04 03 01 02"},
		{"a cycle held through a chain to a draft, and a cycle with no draft", []Ticket{
			roTicket("05", "open", roBy("06")),
			roTicket("06", "open", roBy("05", "07")),
			roTicket("07", "open", roBy("08")),
			roTicket("08", "draft"),
			roTicket("09", "open", roBy("10")),
			roTicket("10", "open", roBy("09")),
			roTicket("11", "open"),
		}, "11 09 10 08 07 05 06"},
		{"a done code review passes no draft on", []Ticket{
			roTicket("01", "draft"),
			roTicket("02", "done", review),
			roTicket("02a", "open", roUnder("02")),
			roTicket("03", "open", verify),
		}, "02 02a 03 01"},
		{"forks under their parents, in run order", []Ticket{
			roTicket("01", "done", roClaimed(2)),
			roTicket("02", "done", roClaimed(1)),
			roTicket("01a", "open", roUnder("01"), roBy("01b")),
			roTicket("01b", "open", roUnder("01")),
			roTicket("01c", "done", roUnder("01"), roClaimed(3)),
			roTicket("01b1", "open", roUnder("01b")),
		}, "02 01 01c 01b 01b1 01a"},
		{"a blocker that is a fork of a sibling", []Ticket{
			roTicket("01", "open", roBy("02a1")),
			roTicket("02", "open"),
			roTicket("02a", "open", roUnder("02")),
			roTicket("02a1", "open", roUnder("02a")),
		}, "02 02a 02a1 01"},
		{"own forks and fork blockers do not place a ticket", []Ticket{
			roTicket("01", "open", roBy("01a", "01")),
			roTicket("01a", "open", roUnder("01"), roBy("03")),
			roTicket("02", "open"),
			roTicket("03", "open"),
		}, "01 01a 02 03"},
		{"no free sibling takes the first by class and id", []Ticket{
			roTicket("01", "open", review),
			roTicket("02", "open", roBy("03a")),
			roTicket("02a", "open", roUnder("02")),
			roTicket("03", "open", roBy("02")),
			roTicket("03a", "open", roUnder("03")),
		}, "02 02a 03 03a 01"},
		{"two files with one id", []Ticket{
			roTicket("01", "open"),
			roTicket("01", "open"),
		}, "01 01"},
		{"a whole epic", []Ticket{
			roTicket("01", "done", roClaimed(1)),
			roTicket("01a", "done", roUnder("01")),
			roTicket("02", "done", roClaimed(2)),
			roTicket("03", "done", roClaimed(4)),
			roTicket("03a", "done", roUnder("03")),
			roTicket("04", "done", roClaimed(3)),
			roTicket("05", "cancelled", roCancelled(5)),
			roTicket("06", "done", roClaimed(6)),
			roTicket("07", "paused", roClaimed(7)),
			roTicket("08", "done", review, roClaimed(8)),
			roTicket("08a", "done", roUnder("08")),
			roTicket("08b", "done", roUnder("08")),
			roTicket("08c", "done", roUnder("08")),
			roTicket("08d", "done", roUnder("08")),
			roTicket("08e", "done", roUnder("08")),
			roTicket("08f", "claimed", roUnder("08")),
			roTicket("09", "claimed", roClaimed(9)),
			roTicket("09a", "open", roUnder("09")),
			roTicket("10", "open", roBy("11")),
			roTicket("11", "open"),
			roTicket("12", "open", roBy("09")),
			roTicket("13", "open", verify),
			roTicket("14", "open"),
			roTicket("15", "draft"),
			roTicket("16", "open", roBy("15")),
		}, "01 01a 02 04 03 03a 05 06 07 08 08a 08b 08c 08d 08e 08f 09 09a 11 10 12 13 14 15 16"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			epic := Epic{Tickets: tc.tickets}
			before := slices.Clone(tc.tickets)
			var got []string
			for _, ticket := range epic.RunOrder() {
				got = append(got, ticket.Identifier)
			}
			if joined := strings.Join(got, " "); joined != tc.want {
				t.Errorf("RunOrder = %s, want %s", joined, tc.want)
			}
			for i, ticket := range epic.Tickets {
				if ticket.Identifier != before[i].Identifier {
					t.Fatalf("RunOrder reordered e.Tickets at %d", i)
				}
			}
		})
	}
}
