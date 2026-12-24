package stats_test

import (
	"testing"

	"github.com/elentok/gx/server/servertest/rigs"
)

const sliceOpen = "---\nstatus: open\n---\n"

func sliceTicket(id string, cost string, deviation bool) string {
	body := ""
	if deviation {
		body = "\n## Spec deviations\n\n- narrowed the scope\n"
	}
	return implIssue(id, "implement", "done", "total_tokens: 10\nactual_cost: "+cost+"\n", body)
}

func TestStats_DesignSlicesSumLikeOneEpic(t *testing.T) {
	t.Parallel()
	saved := "design_gx_version: v1\n" + alphaSaved[len("design_gx_version: v1.2.3\n"):]
	get := statsStore(t, func(store string) {
		rigs.WriteProjectEpic(t, store, "proj", "split", withSlices(designMap("done", 1, saved), "split-impl", "split-2-impl"), nil)
		rigs.WriteProjectEpic(t, store, "proj", "split-impl", sliceOpen, map[string]string{
			"01-a.md":      sliceTicket("01", "2", true),
			"02-review.md": implIssue("02", "code-review", "done", "", ""),
			"02a-fix.md":   implIssue("02a", "implement", "done", "parent: \"02\"\ntotal_tokens: 10\nactual_cost: 1\n", ""),
		})
		rigs.WriteProjectEpic(t, store, "proj", ".archive/split-2-impl", sliceOpen, map[string]string{
			"01-b.md": sliceTicket("01", "4", false),
		})
		rigs.WriteProjectEpic(t, store, "proj", "one", withSlices(designMap("done", 1, saved), "one-impl"), nil)
		rigs.WriteProjectEpic(t, store, "proj", "one-impl", sliceOpen, map[string]string{
			"01-a.md":      sliceTicket("01", "2", true),
			"02-b.md":      sliceTicket("02", "4", false),
			"03-review.md": implIssue("03", "code-review", "done", "", ""),
			"03a-fix.md":   implIssue("03a", "implement", "done", "parent: \"03\"\ntotal_tokens: 10\nactual_cost: 1\n", ""),
		})
	})
	rows := get("").Designs.Rows
	if len(rows) != 2 {
		t.Fatalf("rows = %v", rows)
	}
	split, one := rows[1].Values, rows[0].Values // sorted by name: one, split
	wantJSON(t, "published", split.PublishedTickets, `2`)
	wantJSON(t, "values equal one epic", split, string(mustJSON(t, one)))
}

func TestStats_DesignWithoutVersionNeedsASliceInTheStore(t *testing.T) {
	t.Parallel()
	get := statsStore(t, func(store string) {
		rigs.WriteProjectEpic(t, store, "proj", "has", withSlices(designMap("done", 1, ""), "has-impl"), nil)
		rigs.WriteProjectEpic(t, store, "proj", "has-impl", sliceOpen, map[string]string{"01-a.md": sliceTicket("01", "1", false)})
		rigs.WriteProjectEpic(t, store, "proj", "none", withSlices(designMap("done", 1, ""), "none-impl"), nil)
		rigs.WriteProjectEpic(t, store, "proj", "unlisted", designMap("done", 1, ""), nil)
	})
	wantJSON(t, "rows", designRows(get("")), `["proj/has"]`)
}

func TestStats_DesignListedSliceMissingFromTheStoreAddsNothing(t *testing.T) {
	t.Parallel()
	saved := "design_gx_version: v1\n"
	get := statsStore(t, func(store string) {
		rigs.WriteProjectEpic(t, store, "proj", "gap", withSlices(designMap("done", 1, saved), "gap-impl", "gap-2-impl"), nil)
		rigs.WriteProjectEpic(t, store, "proj", "gap-impl", sliceOpen, map[string]string{
			"01-a.md": sliceTicket("01", "1", false),
			"02-m.md": implIssue("02", "mock-review", "done", "", ""),
		})
	})
	rows := get("").Designs.Rows
	if len(rows) != 1 {
		t.Fatalf("rows = %v", rows)
	}
	wantJSON(t, "published", rows[0].Values.PublishedTickets, `1`)
}
