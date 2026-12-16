package epicflows_test

import (
	"testing"

	"github.com/elentok/gx/server/servertest/rigs"
)

func TestEpicDetail_QueueAfter(t *testing.T) {
	t.Parallel()
	h, _ := rigs.StartEpicDetail(t, func(store string) {
		rigs.WriteSlicedDesign(t, store, "proj", "a", "b", "c")
		for _, e := range []string{"a", "b", "c", "plain"} {
			rigs.WriteEpicFiles(t, store, e, "---\nstatus: open\n---\n", map[string]string{"01-t.md": rigs.IssueMD("01", "open", "", "t")})
		}
	})
	ctx := t.Context()
	after := func(epic string) string {
		t.Helper()
		d, err := h.Client.Reads.EpicDetail(ctx, "proj:"+epic)
		if err != nil {
			t.Fatal(err)
		}
		if d.SlicePlace == nil {
			return "<no place>"
		}
		return d.SlicePlace.QueueAfter
	}

	if got := after("a"); got != "" {
		t.Errorf("first Slice: queue_after = %q, want none", got)
	}
	if got := after("c"); got != "proj:b" {
		t.Errorf("third Slice: queue_after = %q, want proj:b", got)
	}
	if got := after("b"); got != "proj:a" {
		t.Errorf("second Slice: queue_after = %q, want proj:a", got)
	}
	if res, err := h.Client.Queue.Add(ctx, "proj:a", ""); err != nil || res.Refused {
		t.Fatalf("add a: %+v, %v", res, err)
	}
	if got := after("b"); got != "" {
		t.Errorf("second Slice after a is queued: queue_after = %q, want none", got)
	}
	if got := after("c"); got != "proj:b" {
		t.Errorf("third Slice with only a queued: queue_after = %q, want proj:b", got)
	}
	d, err := h.Client.Reads.EpicDetail(ctx, "proj:plain")
	if err != nil || d.SlicePlace != nil {
		t.Errorf("non-Slice epic: place %+v, err %v, want none", d.SlicePlace, err)
	}
}
