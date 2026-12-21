package epicflows_test

import (
	"net/http"
	"reflect"
	"testing"

	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire/epicslice"
)

func TestEpicDetail_SliceList(t *testing.T) {
	t.Parallel()
	const designMD = "---\nstatus: open\nkind: map\ndesign_step: create-tickets\nslices:\n" +
		"  - {epic: one, branch: one, title: First}\n" +
		"  - {epic: two, branch: two, title: Second, needs: [one]}\n"
	loop := "---\nstatus: open\n---\n"
	issues := map[string]string{
		"01-a.md": rigs.IssueMD("01", "done", "", "A"),
		"02-b.md": rigs.IssueMD("02", "open", "", "B"),
	}
	h, base := rigs.StartEpicDetail(t, func(store string) {
		rigs.WriteEpicFiles(t, store, "pair", designMD+"---\n", nil)
		rigs.WriteEpicFiles(t, store, "trio", designMD+"  - {epic: gone, branch: gone, title: Third, needs: [one, two]}\n---\n", nil)
		rigs.WriteEpicFiles(t, store, "one", loop, issues)
		rigs.WriteEpicFiles(t, store, "two", loop, issues)
		rigs.WriteEpicFiles(t, store, ".archive/old", designMD+"---\n", nil)
		rigs.WriteEpicFiles(t, store, ".archive/one", loop, issues)
		rigs.WriteEpicFiles(t, store, ".archive/two", loop, issues)
	})

	archived := []epicslice.EpicSlice{
		{Address: "proj:one", Exists: true, Archived: true, Title: "First", Done: 1, Total: 2},
		{Address: "proj:two", Exists: true, Archived: true, Title: "Second", Needs: []string{"proj:one"}, Done: 1, Total: 2},
	}
	if d := archivedDetail(t, h, base, "proj:old"); !reflect.DeepEqual(d.Slices, archived) {
		t.Errorf("archived slices %+v, want %+v", d.Slices, archived)
	}

	pair := []epicslice.EpicSlice{
		{Address: "proj:one", Exists: true, Title: "First", State: epicslice.SliceStateWaiting, Done: 1, Total: 2},
		{Address: "proj:two", Exists: true, Title: "Second", Needs: []string{"proj:one"}, State: epicslice.SliceStateWaiting, Done: 1, Total: 2},
	}
	trio := append(pair[:2:2], epicslice.EpicSlice{Address: "proj:gone", Title: "Third", Needs: []string{"proj:one", "proj:two"}, State: epicslice.SliceStateWaiting})
	for design, want := range map[string][]epicslice.EpicSlice{"pair": pair, "trio": trio} {
		code, d, body := getEpicDetail(t, h, base, "proj:"+design)
		if code != http.StatusOK || !reflect.DeepEqual(d.Slices, want) {
			t.Errorf("%s: status %d, slices %+v, want %+v (%s)", design, code, d.Slices, want, body)
		}
	}
}

func TestEpicDetail_SliceArrowsNeedPublishedSlices(t *testing.T) {
	t.Parallel()
	const designMD = "---\nstatus: open\nkind: map\ndesign_step: create-tickets\nslices:\n" +
		"  - {epic: a, branch: a, title: A}\n" +
		"  - {epic: b, branch: b, title: B}\n" +
		"  - {epic: c, branch: c, title: C}\n" +
		"  - {epic: d, branch: d, title: D}\n---\n"
	open := map[string]string{"01-a.md": rigs.IssueMD("01", "open", "", "A")}
	for name, unpublished := range map[string]string{
		"draft":   "---\nstatus: draft\n---\n",
		"missing": "",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h, base := rigs.StartEpicDetail(t, func(store string) {
				rigs.WriteEpicFiles(t, store, "design", designMD, nil)
				for _, n := range []string{"a", "b", "c"} {
					rigs.WriteEpicFiles(t, store, n, "---\nstatus: open\n---\n", open)
				}
				if unpublished != "" {
					rigs.WriteEpicFiles(t, store, "d", unpublished, open)
				}
			})
			_, d, body := getEpicDetail(t, h, base, "proj:design")
			if len(d.Slices) != 4 {
				t.Fatalf("%d slices, want 4 (%s)", len(d.Slices), body)
			}
			for i, s := range d.Slices {
				if s.Arrows || s.UpLive || s.DownLive {
					t.Errorf("row %d (%s): arrows/up/down %v/%v/%v, want none", i+1, s.Address, s.Arrows, s.UpLive, s.DownLive)
				}
			}
		})
	}
}

func TestEpicDetail_SliceArrows(t *testing.T) {
	t.Parallel()
	const designMD = "---\nstatus: open\nkind: map\ndesign_step: create-tickets\nslices:\n" +
		"  - {epic: a, branch: a, title: A}\n" +
		"  - {epic: b, branch: b, title: B}\n" +
		"  - {epic: c, branch: c, title: C}\n" +
		"  - {epic: d, branch: d, title: D}\n" +
		"  - {epic: e, branch: e, title: E}\n---\n"
	open := map[string]string{"01-a.md": rigs.IssueMD("01", "open", "", "A")}
	started := map[string]string{"01-a.md": rigs.IssueMD("01", "done", "", "A")}
	h, base := rigs.StartEpicDetail(t, func(store string) {
		rigs.WriteEpicFiles(t, store, "design", designMD, nil)
		rigs.WriteEpicFiles(t, store, "a", "---\nstatus: open\n---\n", started)
		rigs.WriteEpicFiles(t, store, "b", "---\nstatus: open\n---\n", started)
		for _, name := range []string{"c", "d", "e"} {
			rigs.WriteEpicFiles(t, store, name, "---\nstatus: open\n---\n", open)
		}
	})
	_, d, body := getEpicDetail(t, h, base, "proj:design")
	type facts struct{ arrows, up, down bool }
	// Rows 1 and 2 have no arrows; up on row 3 would pass the started row 2;
	// down on the last row leaves the list.
	want := []facts{{}, {}, {true, false, true}, {true, true, true}, {true, true, false}}
	if len(d.Slices) != len(want) {
		t.Fatalf("%d slices, want %d (%s)", len(d.Slices), len(want), body)
	}
	for i, s := range d.Slices {
		if got := (facts{s.Arrows, s.UpLive, s.DownLive}); got != want[i] {
			t.Errorf("row %d (%s): arrows/up/down %+v, want %+v", i+1, s.Address, got, want[i])
		}
	}

	// Archived Slices count as started, so row 3 may not move up past them.
	const archivedMD = "---\nstatus: open\nkind: map\ndesign_step: create-tickets\nslices:\n" +
		"  - {epic: a, branch: a, title: A}\n" +
		"  - {epic: b, branch: b, title: B}\n" +
		"  - {epic: c, branch: c, title: C}\n" +
		"  - {epic: d, branch: d, title: D}\n---\n"
	h, base = rigs.StartEpicDetail(t, func(store string) {
		rigs.WriteEpicFiles(t, store, "design", archivedMD, nil)
		rigs.WriteEpicFiles(t, store, ".archive/a", "---\nstatus: open\n---\n", started)
		rigs.WriteEpicFiles(t, store, ".archive/b", "---\nstatus: open\n---\n", started)
		for _, name := range []string{"c", "d"} {
			rigs.WriteEpicFiles(t, store, name, "---\nstatus: open\n---\n", open)
		}
	})
	_, d, body = getEpicDetail(t, h, base, "proj:design")
	want = []facts{{}, {}, {true, false, true}, {true, true, false}}
	if len(d.Slices) != len(want) {
		t.Fatalf("archived: %d slices, want %d (%s)", len(d.Slices), len(want), body)
	}
	for i, s := range d.Slices {
		if got := (facts{s.Arrows, s.UpLive, s.DownLive}); got != want[i] {
			t.Errorf("archived row %d (%s): arrows/up/down %+v, want %+v", i+1, s.Address, got, want[i])
		}
	}
}
