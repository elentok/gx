package rigs

import (
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
)

// RegisterProj registers the project the fake sessions start in, which a
// Restore of a plain chat requires. It returns once the server sees it.
func RegisterProj(t *testing.T, h *servertest.Harness) {
	t.Helper()
	testutil.WriteFile(t, h.TicketStore, "proj/project.json", `{"name":"proj"}`)
	if !servertest.Poll(10*time.Second, func() bool {
		list, err := h.Client.Reads.Projects(t.Context())
		return err == nil && slices.ContainsFunc(list, func(p wire.ProjectInfo) bool { return p.Name == "proj" })
	}) {
		t.Fatal("project proj was not registered")
	}
}
