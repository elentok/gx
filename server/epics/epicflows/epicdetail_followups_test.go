package epicflows_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/tickets/readyepic"
)

// readyEpicRig writes a Ready epic with one ticket made from two follow-ups, one
// of which holds a choice the Judge made alone, and a plain epic beside it.
// stamps are extra frontmatter lines of the Ready epic.
func readyEpicRig(t *testing.T, stamps string) *servertest.Harness {
	t.Helper()
	store := t.TempDir()
	for _, epic := range []string{"ready-follow-ups", "plain"} {
		if err := servertest.WriteEpic(store, "proj", epic); err != nil {
			t.Fatal(err)
		}
	}
	md := "---\nstatus: open\nkind: loop\nready_follow_ups: true\n" + stamps + "---\n"
	if err := os.WriteFile(filepath.Join(store, "proj", "ready-follow-ups", "ticket.md"), []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}
	body := readyepic.Render("Fix both", "## What to build\n\nBuild it.\n", readyepic.FollowUp{
		Address: "proj:follow-ups/05", Decisions: []string{"used the small store"}, Evidence: "e5",
	}) + "\n### From proj:follow-ups/06\n\n- Title: Second one\n\n#### Evidence\n\ne6\n"
	servertest.WriteTicketWith(t, store, "proj", "ready-follow-ups", "01", "fix-both", servertest.TicketOpts{Sections: body})
	servertest.WriteTicketWith(t, store, "proj", "plain", "01", "plain", servertest.TicketOpts{Sections: "\n## Follow-ups\n\n### From proj:follow-ups/07\n\n- Title: Not shown\n"})
	return servertest.StartWithStore(t, store)
}

func TestEpicDetail_ReadyEpicCarriesItsFollowUps(t *testing.T) {
	t.Parallel()
	h := readyEpicRig(t, "")
	d, err := h.Client.Reads.EpicDetail(context.Background(), "proj:ready-follow-ups")
	if err != nil {
		t.Fatal(err)
	}
	if !d.FollowUpActions {
		t.Error("FollowUpActions = false on an open Ready epic")
	}
	if len(d.Rows) != 1 || len(d.Rows[0].FollowUps) != 2 {
		t.Fatalf("rows = %+v, want one row with two follow-ups", d.Rows)
	}
	first, second := d.Rows[0].FollowUps[0], d.Rows[0].FollowUps[1]
	if first.Address != "proj:follow-ups/05" || first.Number != "05" || first.Title != "Fix both" ||
		!slices.Equal(first.Decisions, []string{"used the small store"}) {
		t.Errorf("first follow-up = %+v", first)
	}
	if second.Address != "proj:follow-ups/06" || second.Title != "Second one" || len(second.Decisions) != 0 {
		t.Errorf("second follow-up = %+v", second)
	}
}

func TestEpicDetail_ReadyEpicActionsStopOnceQueuedAlsoAfterItLeftTheQueue(t *testing.T) {
	t.Parallel()
	for name, stamps := range map[string]string{
		"queued": "queued_at: 2026-01-01T00:00:00Z\n",
		"merged": "queued_at: 2026-01-01T00:00:00Z\nmerged_at: 2026-01-02T00:00:00Z\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := readyEpicRig(t, stamps)
			d, err := h.Client.Reads.EpicDetail(context.Background(), "proj:ready-follow-ups")
			if err != nil {
				t.Fatal(err)
			}
			if d.FollowUpActions {
				t.Error("FollowUpActions = true")
			}
			if len(d.Rows) != 1 || len(d.Rows[0].FollowUps) != 2 {
				t.Errorf("follow-ups lost: %+v", d.Rows)
			}
		})
	}
}

func TestEpicDetail_OtherEpicCarriesNoFollowUps(t *testing.T) {
	t.Parallel()
	h := readyEpicRig(t, "")
	d, err := h.Client.Reads.EpicDetail(context.Background(), "proj:plain")
	if err != nil {
		t.Fatal(err)
	}
	if d.FollowUpActions || len(d.Rows) != 1 || len(d.Rows[0].FollowUps) != 0 {
		t.Errorf("plain epic detail = %+v", d)
	}
}
