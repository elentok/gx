package ticketsslices

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/elentok/gx/server/servertest"
)

// writeDesign rewrites the Design with extra after the line anchor.
func writeDesign(f *orderFixture, anchor, extra string) {
	body := strings.Replace(designMD, anchor, anchor+extra, 1)
	if err := os.WriteFile(filepath.Join(f.dir, "ord", "ticket.md"), []byte(body), 0o644); err != nil {
		panic(err)
	}
}

// refusedOrder runs the order, wants a refusal whose message holds every name,
// and wants no file changed.
func refusedOrder(t *testing.T, f *orderFixture, order []string, names ...string) {
	t.Helper()
	before := f.snapshot(t)
	_, err := f.order(t, order...)
	if err == nil {
		t.Fatal("the order was accepted")
	}
	for _, n := range names {
		if !strings.Contains(err.Error(), n) {
			t.Errorf("err = %v, want it to name %q", err, n)
		}
	}
	if !reflect.DeepEqual(before, f.snapshot(t)) {
		t.Error("a refused order changed a file")
	}
}

func TestSlicesOrder_RefusesANeedsOrderThatBreaksADependency(t *testing.T) {
	f := newOrderFixture(t, func(f *orderFixture) {
		writeDesign(f, "  - epic: ord-c\n", "    needs: [ord-b]\n")
	})
	refusedOrder(t, f, []string{"ord-a", "ord-c", "ord-b", "ord-d"}, "ord-c", "ord-b")
}

func TestSlicesOrder_RefusesAQueuedSliceThatWouldFollowAnUnqueuedOne(t *testing.T) {
	f := newOrderFixture(t, func(f *orderFixture) {
		writeTicket(f, "ord-a", "done")
		writeTicket(f, "ord-b", "open")
		writeTicket(f, "ord-c", "open")
	})
	c, _ := f.client()
	ctx := context.Background()
	if _, err := c.Queue.Pause(ctx); err != nil {
		t.Fatal(err)
	}
	for _, a := range []string{"demo:ord-b/01", "demo:ord-c/01"} {
		if res, err := c.Queue.Add(ctx, a, ""); err != nil || res.Refused {
			t.Fatalf("add %s: %+v, %v", a, res, err)
		}
	}
	refusedOrder(t, f, []string{"ord-a", "ord-b", "ord-d", "ord-c"}, "ord-c")

	if res, err := c.Queue.Remove(ctx, "demo:ord-c/01"); err != nil || res.Refused {
		t.Fatalf("remove: %+v, %v", res, err)
	}
	if _, err := f.order(t, "ord-a", "ord-b", "ord-d", "ord-c"); err != nil {
		t.Errorf("an order with the Slice off the queue: %v", err)
	}
}

func TestSlicesOrder_RefusesABaseOnALaterSlice(t *testing.T) {
	f := newOrderFixture(t, func(f *orderFixture) {
		servertest.WriteTicketWith(t, f.store, "demo", "ord-b", "01", "x", servertest.TicketOpts{})
		servertest.WriteTicketWith(t, f.store, "demo", "ord-c", "01", "y", servertest.TicketOpts{Base: "ord-b/01"})
	})
	refusedOrder(t, f, []string{"ord-a", "ord-c", "ord-b", "ord-d"}, "ord-c/01", "ord-b/01")
}

func TestSlicesOrder_RefusesANewBlockerCycle(t *testing.T) {
	f := newOrderFixture(t, func(f *orderFixture) {
		writeEpic(f.dir, "ord-b", "status: open\nblocked_by: [ord-a]\n")
		writeEpic(f.dir, "outside", "status: open\nblocked_by: [ord-b]\n")
		writeEpic(f.dir, "ord-c", "status: open\nblocked_by: [ord-b, outside]\n")
	})
	refusedOrder(t, f, []string{"ord-a", "ord-c", "ord-b", "ord-d"}, "ord-b", "ord-c")
}

func TestSlicesOrder_AcceptsASwapThatKeepsNeedsAndBasesSatisfied(t *testing.T) {
	f := newOrderFixture(t, func(f *orderFixture) {
		writeDesign(f, "  - epic: ord-d\n", "    needs: [ord-a]\n")
		servertest.WriteTicketWith(t, f.store, "demo", "ord-a", "01", "x", servertest.TicketOpts{})
		servertest.WriteTicketWith(t, f.store, "demo", "ord-d", "01", "y", servertest.TicketOpts{Base: "ord-a/01"})
	})
	if _, err := f.order(t, "ord-a", "ord-c", "ord-b", "ord-d"); err != nil {
		t.Fatal(err)
	}
	if got := f.slicesOf(t); !reflect.DeepEqual(got, []string{"ord-a", "ord-c", "ord-b", "ord-d"}) {
		t.Errorf("slices = %v", got)
	}
	if _, err := os.Stat(filepath.Join(f.dir, "ord", "ticket.md")); err != nil {
		t.Fatal(err)
	}
}
