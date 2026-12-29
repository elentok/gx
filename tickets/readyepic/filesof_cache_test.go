package readyepic

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// Not parallel: it swaps parseTicket.
func TestNeededEpicsParsesEachTicketFileOnce(t *testing.T) {
	dir := t.TempDir()
	want := map[string]int{}
	var all []tickets.Epic
	for e := range 3 {
		epic := tickets.Epic{Name: fmt.Sprintf("ready-%d", e), ReadyFollowUps: true}
		for i := range 2 {
			path := filepath.Join(dir, fmt.Sprintf("%d-%d.md", e, i))
			if err := os.WriteFile(path, []byte("---\n---\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			want[path] = 1
			epic.Tickets = append(epic.Tickets, tickets.Ticket{
				Identifier: fmt.Sprintf("%02d", i), Type: "implement", Status: "open", File: path,
				CreatedAt:       time.Date(2026, 3, 1+e, i, 0, 0, 0, time.UTC),
				OriginalAddress: schema.OriginalAddresses{"proj:follow-ups/" + path},
			})
		}
		all = append(all, epic)
	}
	got := map[string]int{}
	real := parseTicket
	t.Cleanup(func() { parseTicket = real })
	parseTicket = func(path string) (schema.Ticket, error) {
		got[path]++
		// The fixture files are not valid tickets: only the count matters.
		return schema.Ticket{}, nil
	}

	for range 2 {
		for _, open := range all {
			NeededEpics("proj", all, false, open)
		}
	}

	if !maps.Equal(got, want) {
		t.Errorf("parses per file = %v, want one each of %d files", got, len(want))
	}
}
