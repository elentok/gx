package queue_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/sliceorder"
	"github.com/elentok/gx/tickets/epicstamp"
)

// slicedRig starts a paused server whose Design lists slices a, b, c; each has
// one open ticket "01" and, in done, a finished one. Slices in merged are stamped merged.
func slicedRig(t *testing.T, done ...string) (*servertest.Harness, string) {
	return slicedRigMerged(t, nil, done...)
}

func slicedRigMerged(t *testing.T, merged []string, done ...string) (*servertest.Harness, string) {
	t.Helper()
	store := t.TempDir()
	rigs.WriteSlicedDesign(t, store, "proj", "a", "b", "c")
	for _, e := range []string{"a", "b", "c"} {
		status := "open"
		for _, d := range done {
			if d == e {
				status = "done"
			}
		}
		rigs.WriteEpicFiles(t, store, e, "---\nstatus: open\n---\n", map[string]string{"01-t.md": rigs.IssueMD("01", status, "", "t")})
	}
	for _, e := range merged {
		if err := epicstamp.StampEpicFields(filepath.Join(store, "proj", e), map[string]any{"merged_at": time.Now().UTC()}); err != nil {
			t.Fatal(err)
		}
	}
	h := servertest.StartWithStore(t, store)
	if _, err := h.Client.Queue.Pause(context.Background()); err != nil {
		t.Fatal(err)
	}
	return h, store
}

func addOK(t *testing.T, h *servertest.Harness, addr string) {
	t.Helper()
	if res, err := h.Client.Queue.Add(context.Background(), addr, ""); err != nil || res.Refused {
		t.Fatalf("add %s: %+v, %v", addr, res, err)
	}
}

func wantRefused(t *testing.T, res wire.QueueResult, err error, reason, names string) {
	t.Helper()
	if err != nil || !res.Refused || res.Reason != reason || !strings.Contains(res.Message, names) {
		t.Fatalf("result = %+v, %v; want %s naming %s", res, err, reason, names)
	}
}

func TestQueueSliceOrder_AddNeedsThePreviousSlice(t *testing.T) {
	t.Parallel()
	h, _ := slicedRig(t)
	ctx := context.Background()
	for _, addr := range []string{"proj:b", "proj:b/01"} {
		res, err := h.Client.Queue.Add(ctx, addr, "")
		wantRefused(t, res, err, sliceorder.ReasonSliceOrder, "proj:a")
	}
	addOK(t, h, "proj:a")
	addOK(t, h, "proj:b/01")
	if res, err := h.Client.Queue.Add(ctx, "proj:b", ""); err != nil || res.Refused && res.Reason == sliceorder.ReasonSliceOrder {
		t.Fatalf("a second entry of a queued Slice: %+v, %v", res, err)
	}
	res, err := h.Client.Queue.Add(ctx, "proj:c", "")
	if err != nil || res.Reason == sliceorder.ReasonSliceOrder {
		t.Fatalf("c after b queued: %+v, %v", res, err)
	}
}

func TestQueueSliceOrder_AddAcceptsAfterAFinishedSlice(t *testing.T) {
	t.Parallel()
	h, _ := slicedRig(t, "a")
	addOK(t, h, "proj:b")
}

func TestQueueSliceOrder_AddAcceptsAfterAMergedSlice(t *testing.T) {
	t.Parallel()
	h, _ := slicedRigMerged(t, []string{"a"})
	addOK(t, h, "proj:b")
}

func TestQueueSliceOrder_RemoveNeedsNoLaterSlice(t *testing.T) {
	t.Parallel()
	h, _ := slicedRig(t)
	ctx := context.Background()
	addOK(t, h, "proj:a")
	addOK(t, h, "proj:b")
	addOK(t, h, "proj:c")
	res, err := h.Client.Queue.Remove(ctx, "proj:a")
	wantRefused(t, res, err, sliceorder.ReasonSliceQueuedLater, "proj:c")
	if res, err := h.Client.Queue.Remove(ctx, "proj:c"); err != nil || res.Refused {
		t.Fatalf("remove last: %+v, %v", res, err)
	}
	if res, err := h.Client.Queue.Remove(ctx, "proj:b"); err != nil || res.Refused {
		t.Fatalf("remove b: %+v, %v", res, err)
	}
}

func TestQueueSliceOrder_DetailNamesTheLastQueuedLaterSliceUntilItLeaves(t *testing.T) {
	t.Parallel()
	h, _ := slicedRig(t)
	ctx := context.Background()
	removeAfter := func(addr string) string {
		t.Helper()
		d, err := h.Client.Reads.EpicDetail(ctx, addr)
		if err != nil || d.SlicePlace == nil {
			t.Fatalf("detail of %s: %v, place %+v", addr, err, d.SlicePlace)
		}
		return d.SlicePlace.RemoveAfter
	}
	addOK(t, h, "proj:a")
	addOK(t, h, "proj:b")
	addOK(t, h, "proj:c")
	if got := removeAfter("proj:a"); got != "proj:c" {
		t.Fatalf("a remove_after = %q, want proj:c", got)
	}
	if got := removeAfter("proj:c"); got != "" {
		t.Fatalf("last queued Slice remove_after = %q, want none", got)
	}
	for _, addr := range []string{"proj:c", "proj:b"} {
		if res, err := h.Client.Queue.Remove(ctx, addr); err != nil || res.Refused {
			t.Fatalf("remove %s: %+v, %v", addr, res, err)
		}
	}
	if got := removeAfter("proj:a"); got != "" {
		t.Fatalf("a remove_after after later Slices left = %q, want none", got)
	}
}

func TestQueueSliceOrder_RemovingOneEntryOfAKeptSliceIsAllowed(t *testing.T) {
	t.Parallel()
	h, _ := slicedRig(t)
	addOK(t, h, "proj:a/01")
	addOK(t, h, "proj:a")
	addOK(t, h, "proj:b")
	if res, err := h.Client.Queue.Remove(context.Background(), "proj:a/01"); err != nil || res.Refused {
		t.Fatalf("remove one entry: %+v, %v", res, err)
	}
}

func TestQueueSliceOrder_ReplaceFollowsBothRulesAndChangesNothingWhenRefused(t *testing.T) {
	t.Parallel()
	h, _ := slicedRig(t)
	ctx := context.Background()
	items := func(addrs ...string) []wire.QueueItem {
		var out []wire.QueueItem
		for _, a := range addrs {
			out = append(out, wire.QueueItem{Address: a})
		}
		return out
	}
	res, err := h.Client.Queue.Replace(ctx, "proj", items("proj:b/01"))
	wantRefused(t, res, err, sliceorder.ReasonSliceOrder, "proj:a")
	if got := rigs.QueueAddresses(t, h); len(got) != 0 {
		t.Fatalf("queue after refusal = %v", got)
	}
	if res, err := h.Client.Queue.Replace(ctx, "proj", items("proj:a/01", "proj:b/01")); err != nil || res.Refused {
		t.Fatalf("add two neighbours together: %+v, %v", res, err)
	}
	res, err = h.Client.Queue.Replace(ctx, "proj", items("proj:b/01"))
	wantRefused(t, res, err, sliceorder.ReasonSliceQueuedLater, "proj:b")
	if got := rigs.QueueAddresses(t, h); len(got) != 2 {
		t.Fatalf("queue after refusal = %v", got)
	}
	if res, err := h.Client.Queue.Replace(ctx, "proj", nil); err != nil || res.Refused {
		t.Fatalf("drop two together: %+v, %v", res, err)
	}
}

func TestQueueSliceOrder_GxRemovalIsNotLimited(t *testing.T) {
	t.Parallel()
	h, _ := slicedRig(t)
	addOK(t, h, "proj:a")
	addOK(t, h, "proj:b")
	q := h.Server.Scheduler().Explain.Queue
	if gone, err := q.RemoveRoot(queue.RootRef{Project: "proj", Epic: "a"}); err != nil || !gone {
		t.Fatalf("RemoveRoot = %v, %v", gone, err)
	}
	if got := rigs.QueueAddresses(t, h); len(got) != 1 {
		t.Fatalf("queue = %v", got)
	}
	// A queue that already has a gap still takes a move or an unrelated add.
	addOK(t, h, "proj:b/01")
}

func TestSliceOrder_Previous(t *testing.T) {
	t.Parallel()
	h, _ := slicedRig(t)
	o := h.Server.Scheduler().Explain.Queue.SliceOrderOf("proj")
	// Each row is the epic, then the Slice before it and that Slice's listed branch.
	for _, c := range [][3]string{{"a", "", ""}, {"b", "a", "a"}, {"nope", "", ""}} {
		if prev, branch := o.Previous(c[0]); prev != c[1] || branch != c[2] {
			t.Errorf("Previous(%s) = %q, %q; want %q, %q", c[0], prev, branch, c[1], c[2])
		}
	}
}
