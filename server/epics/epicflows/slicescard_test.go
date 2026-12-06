package epicflows_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
)

// twoSliceRows serves the Design `two` with Slices two-impl (2 done of 3) and
// two-part-2 (2 open), and returns the list rows by name.
func twoSliceRows(t *testing.T, firstMerged bool) map[string]wire.EpicListRow {
	t.Helper()
	first := "---\nstatus: open\n---\n"
	if firstMerged {
		first = "---\nstatus: done\ncompleted_at: 2026-01-05T10:00:00Z\nmerged_at: 2026-01-06T10:00:00Z\n---\n"
	}
	h, base := rigs.StartEpicDetail(t, func(store string) {
		rigs.WriteEpicFiles(t, store, "two", joinedMapMD("branch", "two-impl", "two-part-2"), nil)
		rigs.WriteEpicFiles(t, store, "two-impl", first, map[string]string{
			"01-a.md": rigs.IssueMD("01", "done", "", "A"),
			"02-b.md": rigs.IssueMD("02", "done", "", "B"),
			"03-c.md": rigs.IssueMD("03", "open", "", "C"),
		})
		rigs.WriteEpicFiles(t, store, "two-part-2", "---\nstatus: open\nblocked_by: [two-impl]\n---\n", map[string]string{
			"01-d.md": rigs.IssueMD("01", "open", "", "D"),
			"02-e.md": rigs.IssueMD("02", "open", "", "E"),
		})
	})
	code, body := servertest.WebDo(t, h, http.MethodGet, base+"/v1/epics")
	if code != http.StatusOK {
		t.Fatalf("status %d: %s", code, body)
	}
	rows := map[string]wire.EpicListRow{}
	for _, r := range rigs.GetEpicList(t, code, body).Epics {
		rows[r.Name] = r
	}
	return rows
}

func TestEpicList_TwoSliceCardSumsAndFollowsTheCurrentSlice(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name        string
		firstMerged bool
		addresses   []string
	}{
		{"first slice unmerged", false, []string{"proj:two-impl", "proj:two", "proj:two-part-2"}},
		{"first slice merged", true, []string{"proj:two-part-2", "proj:two", "proj:two-impl"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			rows := twoSliceRows(t, c.firstMerged)
			for _, hidden := range []string{"two-impl", "two-part-2"} {
				if _, ok := rows[hidden]; ok {
					t.Errorf("%s has its own row, want it joined", hidden)
				}
			}
			r, ok := rows["two"]
			if !ok {
				t.Fatal("no row for two")
			}
			if r.Done != 2 || r.Total != 5 || r.RingProgress != 40 {
				t.Errorf("done %d total %d ring %d, want 2, 5, 40", r.Done, r.Total, r.RingProgress)
			}
			if !slices.Equal(r.Addresses, c.addresses) {
				t.Errorf("addresses = %v, want %v", r.Addresses, c.addresses)
			}
			if r.CardKind != wire.CardKindImplementation {
				t.Errorf("card kind = %q, want implementation", r.CardKind)
			}
		})
	}
}
