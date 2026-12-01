package ticketops_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/runnerfake"
)

func TestStartOver_ProjectWithNoVCSReopensWithoutGit(t *testing.T) {
	t.Parallel()
	store := filepath.Join(t.TempDir(), "store")
	servertest.WriteTicketWith(t, store, "scratch", "one-offs", "01", "news",
		servertest.TicketOpts{Type: "prompt", Status: "paused"})
	h := servertest.StartWithStore(t, store, servertest.WithRunner(runnerfake.NewRunner()))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	res, err := h.Client.Admin.Repair(ctx, "start-over", wire.RepairRequest{Address: "scratch:one-offs/01", Reason: "logged out"})
	if err != nil || res.Refused {
		t.Fatalf("start-over = %+v, %v; want accepted", res, err)
	}
	got, err := os.ReadFile(filepath.Join(store, "scratch", "one-offs", "issues", "01-news.md"))
	if err != nil || !strings.Contains(string(got), "logged out") || strings.Contains(string(got), "status: paused") {
		t.Errorf("ticket (%v):\n%s", err, got)
	}
}
