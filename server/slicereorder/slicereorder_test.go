package slicereorder_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
)

func TestMain(m *testing.M) {
	servertest.RunSessionProcesses()
	code := m.Run()
	servertest.RemoveFakeCodex()
	os.Exit(code)
}

// rig is a published Design of four Slices, s1 merged, with a server whose
// reorder can be held under its locks.
type rig struct {
	h       *servertest.Harness
	store   string
	hold    chan struct{} // closed to release a held reorder
	holding atomic.Bool
	reached chan struct{}
	ctx     context.Context
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{hold: make(chan struct{}), reached: make(chan struct{}, 1), ctx: context.Background()}
	r.store = t.TempDir()
	repo := testutil.TempRepo(t)
	write := func(epic, fm string) {
		dir := filepath.Join(r.store, "proj", epic)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "ticket.md"), []byte("---\n"+fm+"---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(r.store, "proj"), 0o755); err != nil {
		t.Fatal(err)
	}
	write("des", "kind: map\nslices:\n  - epic: s1\n  - epic: s2\n  - epic: s3\n    needs: [s1]\n  - epic: s4\n")
	write("s1", "status: open\nmerged_at: 2026-01-02T03:04:05Z\n")
	write("s2", "status: open\nblocked_by: [s1]\n")
	write("s3", "status: open\nblocked_by: [s2]\n")
	write("s4", "status: open\nblocked_by: [s3]\n")
	servertest.WriteTicketWith(t, r.store, "proj", "s1", "01", "first", servertest.TicketOpts{Status: "done"})
	for _, s := range []string{"s2", "s3", "s4"} {
		servertest.WriteTicket(t, r.store, "proj", s, "01", "first", "")
	}
	servertest.SetProjectRepo(t, r.store, "proj", repo)
	r.h = servertest.StartWithStore(t, r.store, func(c *server.Config) {
		c.PollInterval = 50 * time.Millisecond
		c.ReorderHeld = func() {
			if r.holding.Load() {
				r.reached <- struct{}{}
				<-r.hold
			}
		}
	})
	servertest.RegisterTurn(r.h)
	return r
}

func (r *rig) order(epics ...string) (wire.QueueResult, error) {
	return r.h.Client.Tickets.SlicesOrder(r.ctx, "proj:des", epics)
}

func (r *rig) status(t *testing.T, epic string) string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(r.store, "proj", epic, "issues", "01-*.md"))
	if err != nil || len(files) != 1 {
		t.Fatalf("ticket files = %v, %v", files, err)
	}
	b, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	for l := range strings.SplitSeq(string(b), "\n") {
		if v, ok := strings.CutPrefix(l, "status: "); ok {
			return v
		}
	}
	return ""
}

// waitClaimed waits until the Slice's first ticket has left open.
func (r *rig) waitClaimed(t *testing.T, epic string) {
	t.Helper()
	servertest.WaitFor(t, 10*time.Second, epic+"/01 claimed", func() bool { return r.status(t, epic) != "open" })
}

func returns(done <-chan struct{}, wait time.Duration) bool {
	select {
	case <-done:
		return true
	case <-time.After(wait):
		return false
	}
}

// A refusal travels as an error inside the package; a caller must still get it as
// a result, not as a failed request.
func TestOrder_ARefusalIsAResultAndNotAnError(t *testing.T) {
	r := newRig(t)
	c := r.h.Client
	if _, err := c.Queue.Pause(r.ctx); err != nil {
		t.Fatal(err)
	}
	if res, err := c.Queue.Add(r.ctx, "proj:s2/01", ""); err != nil || res.Refused {
		t.Fatalf("add: %+v, %v", res, err)
	}
	for reason, order := range map[string][]string{
		ops.ReasonSliceReorderSet:   {"s1", "s2"},
		ops.ReasonSliceReorderQueue: {"s1", "s3", "s2", "s4"},
	} {
		res, err := r.order(order...)
		if err != nil || !res.Refused || res.Reason != reason {
			t.Errorf("order %v = %+v, %v; want refusal %s", order, res, err, reason)
		}
	}
}

func TestOrder_AQueuedUnstartedSliceKeepsItsSlotAndCanBeClaimed(t *testing.T) {
	r := newRig(t)
	c := r.h.Client
	if _, err := c.Queue.Pause(r.ctx); err != nil {
		t.Fatal(err)
	}
	for _, a := range []string{"proj:s2/01", "proj:s3/01"} {
		if res, err := c.Queue.Add(r.ctx, a, ""); err != nil || res.Refused {
			t.Fatalf("add %s: %+v, %v", a, res, err)
		}
	}
	before, err := c.Queue.Items(r.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res, err := r.order("s1", "s3", "s2", "s4"); err != nil || res.Refused {
		t.Fatalf("order: %+v, %v", res, err)
	}
	after, err := c.Queue.Items(r.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Errorf("queue items changed: %v -> %v", before, after)
	}
	if _, err := c.Queue.Resume(r.ctx); err != nil {
		t.Fatal(err)
	}
	r.h.Server.Scheduler().ClaimNext()
	r.waitClaimed(t, "s3")
}

// holdReorder starts the swap of s2 and s3 and returns once it is held under
// its locks. The returned channel closes when the reorder is done; release
// lets it write.
func (r *rig) holdReorder(t *testing.T) (done <-chan struct{}, release func()) {
	t.Helper()
	r.holding.Store(true)
	ordered := make(chan struct{})
	go func() {
		defer close(ordered)
		_, _ = r.order("s1", "s3", "s2", "s4")
	}()
	if !returns(r.reached, 10*time.Second) {
		t.Fatal("the reorder never reached its hold")
	}
	return ordered, func() { r.holding.Store(false); close(r.hold) }
}

func TestOrder_AClaimWaitsForAReorderAndFollowsTheNewOrder(t *testing.T) {
	r := newRig(t)
	c := r.h.Client
	if _, err := c.Queue.Pause(r.ctx); err != nil {
		t.Fatal(err)
	}
	for _, a := range []string{"proj:s2/01", "proj:s3/01"} {
		if res, err := c.Queue.Add(r.ctx, a, ""); err != nil || res.Refused {
			t.Fatalf("add %s: %+v, %v", a, res, err)
		}
	}
	ordered, release := r.holdReorder(t)
	if _, err := c.Queue.Resume(r.ctx); err != nil {
		t.Fatal(err)
	}
	claimed := make(chan struct{})
	go func() {
		defer close(claimed)
		r.h.Server.Scheduler().ClaimNext()
	}()
	if returns(claimed, 300*time.Millisecond) {
		t.Fatal("the claim pass returned during the reorder")
	}
	release()
	if !returns(ordered, 10*time.Second) || !returns(claimed, 10*time.Second) {
		t.Fatal("the reorder or the claim pass never returned")
	}
	r.waitClaimed(t, "s3")
}

func TestOrder_AQueueAddWaitsForAReorderAndIsJudgedByTheNewOrder(t *testing.T) {
	r := newRig(t)
	c := r.h.Client
	ordered, release := r.holdReorder(t)
	// Under the old order s3 follows the unqueued s2; under the new one it
	// follows the merged s1.
	added := make(chan wire.QueueResult, 1)
	go func() {
		res, _ := c.Queue.Add(r.ctx, "proj:s3/01", "")
		added <- res
	}()
	select {
	case res := <-added:
		t.Fatalf("the queue add returned during the reorder: %+v", res)
	case <-time.After(300 * time.Millisecond):
	}
	release()
	if !returns(ordered, 10*time.Second) {
		t.Fatal("the reorder never finished")
	}
	select {
	case res := <-added:
		if res.Refused {
			t.Errorf("the add was judged against the old order: %+v", res)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the queue add never returned after the reorder")
	}
}
