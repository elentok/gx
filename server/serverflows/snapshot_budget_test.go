package serverflows_test

import (
	"context"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
)

func TestBudgetStatus_SnapshotAndBudgetRouteAgree(t *testing.T) {
	t.Parallel()
	h := servertest.Start(t, func(c *server.Config) {
		c.BudgetSoftLimit = 300
		c.BudgetHardLimit = 350
	})
	h.Server.Budget().RecordSpend("a", 4.25)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	snap, err := h.Client.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	status, err := h.Client.Reads.Budget(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(snap.Budget, status) {
		t.Fatalf("snapshot budget %+v != budget route %+v", snap.Budget, status)
	}
	for _, c := range []struct {
		name      string
		got, want float64
	}{
		{"total", status.Total, 4.25}, {"soft", status.SoftLimit, 300}, {"hard", status.HardLimit, 350},
	} {
		if math.Abs(c.got-c.want) > 1e-9 {
			t.Fatalf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
}
