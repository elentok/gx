package ticketmigrate_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketmigrate"
)

func TestRecomputeEpicTotals(t *testing.T) {
	t.Parallel()
	recordingStarted := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	const stamp = "total_tokens: 220\nactual_cost: 2.5\n"
	const mapFront = "kind: map\ncreated_at: 2026-02-01T00:00:00Z\n"
	const ticket = "status: done\ntype: implement\ntotal_tokens: 100\nactual_cost: 1\n"
	chat := func(id, addr string, totals *conversations.Totals) conversations.Record {
		return conversations.Record{ID: id, Harness: "claude", Ticket: addr, Totals: totals}
	}
	sum := func() *conversations.Totals { return &conversations.Totals{TotalTokens: 30, Cost: 0.5} }

	for name, tc := range map[string]struct {
		dir         string
		frontmatter string
		tickets     []string
		records     []conversations.Record
		wantTokens  int64
		wantCost    float64
		wantChanges int
	}{
		"loop epic lowered to the ticket sum": {
			frontmatter: stamp, tickets: []string{ticket, ticket},
			wantTokens: 200, wantCost: 2, wantChanges: 1,
		},
		"unstamped ticket skips": {
			frontmatter: stamp, tickets: []string{ticket, "status: done\ntype: implement\n"},
			wantTokens: 220, wantCost: 2.5,
		},
		"higher sum kept": {
			frontmatter: "total_tokens: 50\nactual_cost: 0.5\n", tickets: []string{ticket},
			wantTokens: 50, wantCost: 0.5,
		},
		"each field lowered on its own": {
			frontmatter: "total_tokens: 50\nactual_cost: 2\n", tickets: []string{ticket},
			wantTokens: 50, wantCost: 1, wantChanges: 1,
		},
		"tiny cost difference is equal": {
			frontmatter: "total_tokens: 100\nactual_cost: 1.0000001\n", tickets: []string{ticket},
			wantTokens: 100, wantCost: 1.0000001,
		},
		"backlog epic kept": {
			frontmatter: "kind: backlog\n" + stamp, tickets: []string{ticket},
			wantTokens: 220, wantCost: 2.5,
		},
		"archived epic": {
			dir: ".archive/e", frontmatter: stamp, tickets: []string{ticket},
			wantTokens: 100, wantCost: 1, wantChanges: 1,
		},
		"map lowered to its conversation sum": {
			frontmatter: mapFront + stamp, tickets: []string{ticket},
			records: []conversations.Record{
				chat("a", "proj:e", sum()), chat("b", "proj:e/01", sum()), chat("c", "other:e", sum()),
			},
			wantTokens: 60, wantCost: 1, wantChanges: 1,
		},
		"map with incomplete conversations kept": {
			frontmatter: mapFront + stamp,
			records:     []conversations.Record{chat("a", "proj:e", sum()), chat("b", "proj:e/01", nil)},
			wantTokens:  220, wantCost: 2.5,
		},
		"map older than recording kept": {
			frontmatter: "kind: map\ncreated_at: 2025-12-01T00:00:00Z\n" + stamp,
			records:     []conversations.Record{chat("a", "proj:e", sum())},
			wantTokens:  220, wantCost: 2.5,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root, convos := t.TempDir(), t.TempDir()
			if tc.dir == "" {
				tc.dir = "e"
			}
			epic := filepath.Join(root, tc.dir)
			testutil.WriteFile(t, epic, "ticket.md", "---\nstatus: open\n"+tc.frontmatter+"---\nBody.\n")
			for i, front := range tc.tickets {
				id := []string{"01", "02"}[i]
				testutil.WriteFile(t, epic, "issues/"+id+"-a.md", "---\nid: \""+id+"\"\n"+front+"---\nBody.\n")
			}
			if err := conversations.MarkStarted(convos, recordingStarted); err != nil {
				t.Fatal(err)
			}
			for _, r := range tc.records {
				if err := conversations.Save(convos, r); err != nil {
					t.Fatal(err)
				}
			}
			run := func() int {
				t.Helper()
				changes, err := ticketmigrate.RecomputeEpicTotals(ticketmigrate.RecomputeEpicInput{
					Root: root, Project: "proj", ConversationDir: convos,
				})
				if err != nil {
					t.Fatal(err)
				}
				return len(changes)
			}

			if got := run(); got != tc.wantChanges {
				t.Errorf("changes = %d, want %d", got, tc.wantChanges)
			}
			got := tickets.LoadEpicTicketMD(epic)
			if got.TotalTokens == nil || *got.TotalTokens != tc.wantTokens || got.ActualCost != tc.wantCost {
				t.Errorf("epic = %v/%v, want %d/%v", got.TotalTokens, got.ActualCost, tc.wantTokens, tc.wantCost)
			}
			if got := run(); got != 0 {
				t.Errorf("rerun changes = %d, want 0", got)
			}
		})
	}
}
