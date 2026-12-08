package epicflows_test

import (
	"net/http"
	"reflect"
	"testing"

	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire/epicslice"
)

func TestEpicDetail_SlicePlace(t *testing.T) {
	t.Parallel()
	const loop = "---\nstatus: open\n---\n"
	h, base := rigs.StartEpicDetail(t, func(store string) {
		write := func(name, md string) { rigs.WriteEpicFiles(t, store, name, md, nil) }
		write("trio", joinedMapMD("done", "a", "b", "c"))
		for _, name := range []string{"a", "b", "c", ".archive/a"} {
			write(name, loop)
		}
		write("gaps", joinedMapMD("done", "shipped", "kept", "gone"))
		write(".archive/shipped", loop)
		write("kept", loop)
		write(".archive/old", joinedMapMD("done", "old-one", "old-two"))
		write(".archive/old-one", loop)
		write("old-two", loop)
		write(".archive/redo", joinedMapMD("done", "redo-one", "redo-two"))
		write(".archive/redo-one", loop)
		write(".archive/redo-two", loop)
		write("redo-two", loop)
		write("single", joinedMapMD("done", "only"))
		write("only", loop)
	})

	ref := func(name string) *epicslice.SliceRef { return &epicslice.SliceRef{Address: "proj:" + name} }
	archived := func(name string) *epicslice.SliceRef {
		r := ref(name)
		r.Archived = true
		return r
	}
	for epic, want := range map[string]*epicslice.SlicePlace{
		"a":       {Number: 1, Of: 3, Next: ref("b")},
		"b":       {Number: 2, Of: 3, Prev: ref("a"), Next: ref("c")},
		"c":       {Number: 3, Of: 3, Prev: ref("b")},
		"kept":    {Number: 2, Of: 3, Prev: archived("shipped")},
		"old-two": {Number: 2, Of: 2, Prev: archived("old-one")},
		"only":    nil,
		"trio":    nil,
	} {
		code, d, body := getEpicDetail(t, h, base, "proj:"+epic)
		if code != http.StatusOK || !reflect.DeepEqual(d.SlicePlace, want) {
			t.Errorf("%s: status %d, want place %+v (%s)", epic, code, want, body)
		}
	}

	// An archive page keeps to the archive: a reused name does not take its link.
	for epic, want := range map[string]*epicslice.SlicePlace{
		"a":        {Number: 1, Of: 3, Next: ref("b")},
		"redo-one": {Number: 1, Of: 2, Next: archived("redo-two")},
	} {
		if d := archivedDetail(t, h, base, "proj:"+epic); !reflect.DeepEqual(d.SlicePlace, want) {
			t.Errorf("archived %s: place %+v, want %+v", epic, d.SlicePlace, want)
		}
	}
}
