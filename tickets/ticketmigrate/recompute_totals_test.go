package ticketmigrate_test

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketmigrate"
)

func TestRecomputeSessionTotals(t *testing.T) {
	t.Parallel()
	// Sessions "s" and "c" are readable, "gone" is not.
	readable := map[string]conversations.Totals{
		"s": {TotalTokens: 100, Cost: 1},
		"c": {TotalTokens: 10, Cost: 0.25},
		"p": {TotalTokens: 7, Cost: 0.125},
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
	record := func(id, ticket string, total *conversations.Totals) conversations.Record {
		return conversations.Record{ID: id, Harness: "claude", Ticket: ticket, Totals: total}
	}
	inflated := func() *conversations.Totals { return &conversations.Totals{TotalTokens: 20, Cost: 0.5} }
	const done = "status: done\ntype: implement\n"
	const stamp = "total_tokens: 220\nactual_cost: 2.5\n"
	const moved = done + stamp + "session_ids: [s]\noriginal_address: proj:old/05\n"
	oldRecord := record("c", "proj:old/05", inflated())

	for name, tc := range map[string]struct {
		epicKind    string
		frontmatter string
		body        string
		// second is the frontmatter of ticket 02, written to secondEpic.
		second      string
		secondEpic  string
		records     []conversations.Record
		dryRun      bool
		wantTokens  int64
		wantCost    float64
		wantRecords map[string]conversations.Totals
		wantChanges int
	}{
		"lowered": {
			frontmatter: done + stamp + "session_ids: [s]\n",
			wantTokens:  100, wantCost: 1, wantChanges: 1,
		},
		"marked record is skipped like a missing one": {
			frontmatter: done + stamp + "session_ids: [s]\n",
			records: []conversations.Record{
				record("c", "proj:e/01", inflated()),
				func() conversations.Record {
					r := record("p", "proj:e/01", inflated())
					r.Kind = conversations.KindSession
					return r
				}(),
			},
			wantTokens: 110, wantCost: 1.25, wantChanges: 2,
			wantRecords: map[string]conversations.Totals{"p": {TotalTokens: 20, Cost: 0.5}},
		},
		"higher kept": {
			frontmatter: done + "total_tokens: 50\nactual_cost: 0.5\nsession_ids: [s]\n",
			wantTokens:  50, wantCost: 0.5,
		},
		"each field lowered on its own": {
			frontmatter: done + "total_tokens: 50\nactual_cost: 2\nsession_ids: [s]\n",
			wantTokens:  50, wantCost: 1, wantChanges: 1,
		},
		"tiny cost difference is equal": {
			frontmatter: done + "total_tokens: 100\nactual_cost: 1.0000001\nsession_ids: [s]\n",
			wantTokens:  100, wantCost: 1.0000001,
		},
		"unreadable kept": {
			frontmatter: done + stamp + "session_ids: [s, gone]\n",
			wantTokens:  220, wantCost: 2.5,
		},
		"no sources kept": {
			frontmatter: done + stamp,
			wantTokens:  220, wantCost: 2.5,
		},
		"conversation lowered first and counted": {
			frontmatter: done + stamp + "session_ids: [s]\n",
			records:     []conversations.Record{record("c", "proj:e/01", inflated())},
			wantTokens:  110, wantCost: 1.25, wantChanges: 2,
			wantRecords: map[string]conversations.Totals{"c": {TotalTokens: 10, Cost: 0.25}},
		},
		"conversation alone": {
			frontmatter: done + stamp,
			records:     []conversations.Record{record("c", "proj:e/01", inflated())},
			wantTokens:  10, wantCost: 0.25, wantChanges: 2,
		},
		"unreadable conversation counts as stored": {
			frontmatter: done + stamp + "session_ids: [s]\n",
			records:     []conversations.Record{record("gone", "proj:e/01", inflated())},
			wantTokens:  120, wantCost: 1.5, wantChanges: 1,
			wantRecords: map[string]conversations.Totals{"gone": {TotalTokens: 20, Cost: 0.5}},
		},
		"conversation without totals keeps the ticket": {
			frontmatter: done + stamp + "session_ids: [s]\n",
			records:     []conversations.Record{record("c", "proj:e/01", nil)},
			wantTokens:  220, wantCost: 2.5,
		},
		"another project's conversation is left alone": {
			frontmatter: done + stamp + "session_ids: [s]\n",
			records:     []conversations.Record{record("c", "other:e/01", inflated())},
			wantTokens:  100, wantCost: 1, wantChanges: 1,
			wantRecords: map[string]conversations.Totals{"c": {TotalTokens: 20, Cost: 0.5}},
		},
		"codex record is left alone": {
			frontmatter: done + stamp + "session_ids: [s]\n",
			records:     []conversations.Record{{ID: "c", Harness: "codex", Ticket: "proj:e/01", Totals: inflated()}},
			wantTokens:  120, wantCost: 1.5, wantChanges: 1,
			wantRecords: map[string]conversations.Totals{"c": {TotalTokens: 20, Cost: 0.5}},
		},
		"dry run leaves conversations": {
			frontmatter: done + stamp + "session_ids: [s]\n",
			records:     []conversations.Record{record("c", "proj:e/01", inflated())},
			dryRun:      true,
			wantTokens:  110, wantCost: 1.25, wantChanges: 2,
			wantRecords: map[string]conversations.Totals{"c": {TotalTokens: 20, Cost: 0.5}},
		},
		"conflict child takes its parent's conflict sessions": {
			frontmatter: "status: done\ntype: conflict-resolution\nparent: \"05\"\n" + stamp,
			wantTokens:  7, wantCost: 0.125, wantChanges: 1,
		},
		"map ticket": {
			epicKind:    "kind: map\n",
			frontmatter: "status: done\ntype: research\n" + stamp + "session_ids: [s]\n",
			wantTokens:  100, wantCost: 1, wantChanges: 1,
		},
		"moved ticket counts its original_address record": {
			frontmatter: moved,
			records:     []conversations.Record{oldRecord},
			wantTokens:  110, wantCost: 1.25, wantChanges: 2,
		},
		"moved ticket counts its Resolution line record": {
			frontmatter: done + stamp + "session_ids: [s]\n",
			body:        "## Resolution\n\n- original: proj:old/05\n",
			records:     []conversations.Record{oldRecord},
			wantTokens:  110, wantCost: 1.25, wantChanges: 2,
		},
		"earlier address held by another ticket keeps the stamp": {
			frontmatter: done + stamp + "session_ids: [s]\noriginal_address: proj:e/02\n",
			second:      done, secondEpic: "e",
			records:    []conversations.Record{record("c", "proj:e/02", inflated())},
			wantTokens: 220, wantCost: 2.5, wantChanges: 1,
		},
		"earlier address named by an archived ticket keeps the stamp": {
			frontmatter: moved,
			second:      done + "original_address: proj:old/05\n", secondEpic: ".archive/z-2026-01-01",
			records:    []conversations.Record{oldRecord},
			wantTokens: 220, wantCost: 2.5, wantChanges: 1,
		},
		"orphan record keeps a moved ticket's stamp": {
			frontmatter: moved,
			records:     []conversations.Record{record("c", "proj:gone/09", inflated())},
			wantTokens:  220, wantCost: 2.5, wantChanges: 1,
		},
		"epic-level record is no orphan": {
			frontmatter: moved,
			records:     []conversations.Record{oldRecord, record("p", "proj:gone", inflated())},
			wantTokens:  110, wantCost: 1.25, wantChanges: 3,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root, convos := t.TempDir(), t.TempDir()
			epic := filepath.Join(root, "e")
			testutil.WriteFile(t, epic, "ticket.md", "---\nstatus: open\n"+tc.epicKind+"---\n")
			testutil.WriteFile(t, epic, "issues/01-a.md", "---\nid: \"01\"\n"+tc.frontmatter+"---\nBody.\n"+tc.body)
			if tc.second != "" {
				dir := filepath.Join(root, tc.secondEpic)
				if tc.secondEpic != "e" {
					testutil.WriteFile(t, dir, "ticket.md", "---\nstatus: done\n---\n")
				}
				testutil.WriteFile(t, dir, "issues/02-b.md", "---\nid: \"02\"\n"+tc.second+"---\nBody.\n")
			}
			for _, r := range tc.records {
				if err := conversations.Save(convos, r); err != nil {
					t.Fatal(err)
				}
			}
			run := func() int {
				t.Helper()
				changes, err := ticketmigrate.RecomputeSessionTotals(ticketmigrate.RecomputeInput{
					Root: root, Project: "proj", ConversationDir: convos, DryRun: tc.dryRun,
					Totals: totals,
					ConflictSessions: func(epicName, ticketID string) ([]string, error) {
						if epicName != "e" || ticketID != "05" {
							return nil, nil
						}
						return []string{"p"}, nil
					},
				})
				if err != nil {
					t.Fatal(err)
				}
				return len(changes)
			}

			if got := run(); got != tc.wantChanges {
				t.Errorf("changes = %d, want %d", got, tc.wantChanges)
			}
			st, err := schema.ParseTicket(filepath.Join(epic, "issues", "01-a.md"))
			if err != nil {
				t.Fatal(err)
			}
			if st.TotalTokens == nil || *st.TotalTokens != tc.wantTokens || st.ActualCost != tc.wantCost {
				t.Errorf("ticket = %v/%v, want %d/%v", st.TotalTokens, st.ActualCost, tc.wantTokens, tc.wantCost)
			}
			for id, want := range tc.wantRecords {
				r, err := conversations.Read(convos, id)
				if err != nil {
					t.Fatal(err)
				}
				if r.Totals == nil || *r.Totals != want {
					t.Errorf("conversation %s totals = %+v, want %+v", id, r.Totals, want)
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
