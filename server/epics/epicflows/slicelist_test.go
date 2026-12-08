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
