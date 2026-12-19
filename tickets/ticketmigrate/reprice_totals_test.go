package ticketmigrate_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketmigrate"
)

func TestRepriceTotals(t *testing.T) {
	t.Parallel()
	// Sessions "s" and "c" are readable, "gone" is not.
	readable := map[string]conversations.Totals{
		"s": {TotalTokens: 100, Cost: 1},
		"c": {TotalTokens: 10, Cost: 0.25},
	}
	totals := func(ids []string) (int64, float64, error) {
		var tokens int64
		var cost float64
		for _, id := range ids {
			got, ok := readable[id]
			if !ok {
				return 0, 0, fmt.Errorf("session %s: %w", id, ticketmigrate.ErrUnreadable)
			}
			tokens += int64(got.TotalTokens)
			cost += got.Cost
		}
		return tokens, cost, nil
	}
	chat := func(id, harness, ticket string, tokens int, cost float64) conversations.Record {
		return conversations.Record{ID: id, Harness: harness, Ticket: ticket, Totals: &conversations.Totals{TotalTokens: tokens, Cost: cost}}
	}
	ticket := func(tokens int, cost float64, sessions string) string {
		return fmt.Sprintf("status: done\ntype: implement\ntotal_tokens: %d\nactual_cost: %v\nsession_ids: [%s]\n", tokens, cost, sessions)
	}
	stamp := func(tokens int, cost float64) string {
		return fmt.Sprintf("total_tokens: %d\nactual_cost: %v\n", tokens, cost)
	}
	const mapFront = "kind: map\ncreated_at: 2026-02-01T00:00:00Z\n"

	for name, tc := range map[string]struct {
		epic    string
		tickets []string
		records []conversations.Record
		dryRun  bool
		// Costs only: no case may change a token figure.
		wantTicket  float64
		wantEpic    float64
		wantRecords map[string]float64
		wantChanges int
	}{
		"cost falls": {
			epic: stamp(100, 2.5), tickets: []string{ticket(100, 2.5, "s")},
			wantTicket: 1, wantEpic: 1, wantChanges: 2,
		},
		"cost rises": {
			epic: stamp(100, 0.5), tickets: []string{ticket(100, 0.5, "s")},
			wantTicket: 1, wantEpic: 1, wantChanges: 2,
		},
		"longer transcript covers": {
			epic: stamp(50, 2.5), tickets: []string{ticket(50, 2.5, "s")},
			wantTicket: 1, wantEpic: 1, wantChanges: 2,
		},
		"short source keeps": {
			epic: stamp(200, 2.5), tickets: []string{ticket(200, 2.5, "s")},
			wantTicket: 2.5, wantEpic: 2.5,
		},
		"unreadable source keeps": {
			epic: stamp(100, 2.5), tickets: []string{ticket(100, 2.5, "s, gone")},
			wantTicket: 2.5, wantEpic: 2.5,
		},
		"epic sum adds repriced and kept tickets": {
			epic: stamp(300, 5), tickets: []string{ticket(100, 2.5, "s"), ticket(200, 2.5, "gone")},
			wantTicket: 1, wantEpic: 3.5, wantChanges: 2,
		},
		"unstamped ticket keeps the epic": {
			epic: stamp(100, 2.5), tickets: []string{ticket(100, 2.5, "s"), "status: done\ntype: implement\n"},
			wantTicket: 1, wantEpic: 2.5, wantChanges: 1,
		},
		"epic with more tokens than its sum stays": {
			epic: stamp(500, 2.5), tickets: []string{ticket(100, 2.5, "s")},
			wantTicket: 1, wantEpic: 2.5, wantChanges: 1,
		},
		"conversation repriced and counted": {
			epic: stamp(110, 9), tickets: []string{ticket(110, 9, "s")},
			records:    []conversations.Record{chat("c", "claude", "proj:e/01", 10, 3)},
			wantTicket: 1.25, wantEpic: 1.25, wantChanges: 3,
			wantRecords: map[string]float64{"c": 0.25},
		},
		"short conversation keeps record and ticket": {
			epic: stamp(120, 9), tickets: []string{ticket(120, 9, "s")},
			records:    []conversations.Record{chat("c", "claude", "proj:e/01", 20, 3)},
			wantTicket: 9, wantEpic: 9, wantRecords: map[string]float64{"c": 3},
		},
		// The grilling backfill saves such records so that they add to no sum.
		"conversation without tokens stays unpriced": {
			epic: stamp(100, 2.5), tickets: []string{ticket(100, 2.5, "s")},
			records:    []conversations.Record{chat("c", "claude", "proj:e/01", 0, 0)},
			wantTicket: 1, wantEpic: 1, wantChanges: 2,
			wantRecords: map[string]float64{"c": 0},
		},
		"unreadable conversation keeps the ticket": {
			epic: stamp(110, 9), tickets: []string{ticket(110, 9, "s")},
			records:    []conversations.Record{chat("gone", "claude", "proj:e/01", 10, 3)},
			wantTicket: 9, wantEpic: 9, wantRecords: map[string]float64{"gone": 3},
		},
		"codex conversation counts as stored": {
			epic: stamp(110, 9), tickets: []string{ticket(110, 9, "s")},
			records:    []conversations.Record{chat("c", "codex", "proj:e/01", 10, 3)},
			wantTicket: 4, wantEpic: 4, wantChanges: 2, wantRecords: map[string]float64{"c": 3},
		},
		"marked empty-ticket record is not repriced as own": {
			epic: stamp(100, 1), tickets: []string{ticket(100, 1, "s")},
			records: []conversations.Record{func() conversations.Record {
				r := chat("c", "claude", "", 10, 3)
				r.Kind = conversations.KindSession
				return r
			}()},
			wantTicket: 1, wantEpic: 1, wantRecords: map[string]float64{"c": 3},
		},
		"unmarked empty-ticket record is still repriced": {
			epic: stamp(100, 1), tickets: []string{ticket(100, 1, "s")},
			records:    []conversations.Record{chat("c", "claude", "", 10, 3)},
			wantTicket: 1, wantEpic: 1, wantChanges: 1, wantRecords: map[string]float64{"c": 0.25},
		},
		"only own and unfiled records are repriced": {
			epic: stamp(100, 1), tickets: []string{ticket(100, 1, "s")},
			records:     []conversations.Record{chat("c", "claude", "", 10, 3), chat("s", "claude", "other:e/01", 100, 3)},
			wantTicket:  1,
			wantEpic:    1,
			wantChanges: 1,
			wantRecords: map[string]float64{"c": 0.25, "s": 3},
		},
		"map sums its repriced conversations": {
			epic: mapFront + stamp(10, 3), records: []conversations.Record{chat("c", "claude", "proj:e", 10, 3)},
			wantEpic: 0.25, wantChanges: 2, wantRecords: map[string]float64{"c": 0.25},
		},
		"dry run writes nothing": {
			epic: stamp(110, 9), tickets: []string{ticket(110, 9, "s")},
			records: []conversations.Record{chat("c", "claude", "proj:e/01", 10, 3)},
			dryRun:  true, wantTicket: 9, wantEpic: 9, wantChanges: 3,
			wantRecords: map[string]float64{"c": 3},
		},
		"dry run reports the map sum": {
			epic: mapFront + stamp(10, 3), records: []conversations.Record{chat("c", "claude", "proj:e", 10, 3)},
			dryRun: true, wantEpic: 3, wantChanges: 2, wantRecords: map[string]float64{"c": 3},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root, convos := t.TempDir(), t.TempDir()
			epic := filepath.Join(root, "e")
			testutil.WriteFile(t, epic, "ticket.md", "---\nstatus: done\n"+tc.epic+"---\n")
			for i, front := range tc.tickets {
				id := fmt.Sprintf("%02d", i+1)
				testutil.WriteFile(t, epic, "issues/"+id+"-a.md", "---\nid: \""+id+"\"\n"+front+"---\nBody.\n")
			}
			if err := conversations.MarkStarted(convos, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)); err != nil {
				t.Fatal(err)
			}
			for _, r := range tc.records {
				if err := conversations.Save(convos, r); err != nil {
					t.Fatal(err)
				}
			}
			before := tickets.LoadEpicTicketMD(epic)
			run := func() int {
				t.Helper()
				changes, err := ticketmigrate.RepriceTotals(ticketmigrate.RecomputeInput{
					Root: root, Project: "proj", ConversationDir: convos, DryRun: tc.dryRun,
					Totals:           totals,
					ConflictSessions: func(string, string) ([]string, error) { return nil, nil },
				})
				if err != nil {
					t.Fatal(err)
				}
				return len(changes)
			}
			files := func() string {
				t.Helper()
				paths := []string{filepath.Join(epic, "ticket.md")}
				for i := range tc.tickets {
					paths = append(paths, filepath.Join(epic, "issues", fmt.Sprintf("%02d-a.md", i+1)))
				}
				var all string
				for _, path := range paths {
					data, err := os.ReadFile(path)
					if err != nil {
						t.Fatal(err)
					}
					all += string(data)
				}
				return all
			}
			written := files()

			if got := run(); got != tc.wantChanges {
				t.Errorf("changes = %d, want %d", got, tc.wantChanges)
			}
			if len(tc.tickets) > 0 {
				st, err := schema.ParseTicket(filepath.Join(epic, "issues", "01-a.md"))
				if err != nil {
					t.Fatal(err)
				}
				if st.ActualCost != tc.wantTicket {
					t.Errorf("ticket cost = %v, want %v", st.ActualCost, tc.wantTicket)
				}
				if want := ticketTokens(t, tc.tickets[0]); st.TotalTokens == nil || *st.TotalTokens != want {
					t.Errorf("ticket tokens = %v, want %d", st.TotalTokens, want)
				}
			}
			after := tickets.LoadEpicTicketMD(epic)
			if after.ActualCost != tc.wantEpic {
				t.Errorf("epic cost = %v, want %v", after.ActualCost, tc.wantEpic)
			}
			if *after.TotalTokens != *before.TotalTokens {
				t.Errorf("epic tokens = %d, want %d", *after.TotalTokens, *before.TotalTokens)
			}
			if tc.dryRun {
				if got := files(); got != written {
					t.Errorf("dry run rewrote files:\n%s", got)
				}
			}
			for id, want := range tc.wantRecords {
				r, err := conversations.Read(convos, id)
				if err != nil {
					t.Fatal(err)
				}
				var tokens int
				for _, saved := range tc.records {
					if saved.ID == id {
						tokens = saved.Totals.TotalTokens
					}
				}
				if got := (conversations.Totals{TotalTokens: tokens, Cost: want}); r.Totals == nil || *r.Totals != got {
					t.Errorf("conversation %s totals = %+v, want %+v", id, r.Totals, got)
				}
			}
			if !tc.dryRun {
				if got := run(); got != 0 {
					t.Errorf("rerun changes = %d, want 0", got)
				}
			}
		})
	}
}

// ticketTokens reads total_tokens back from a case's ticket frontmatter.
func ticketTokens(t *testing.T, front string) int64 {
	t.Helper()
	var tokens int64
	if _, err := fmt.Sscanf(front, "status: done\ntype: implement\ntotal_tokens: %d", &tokens); err != nil {
		t.Fatal(err)
	}
	return tokens
}
