package rigs

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/agentfake"
)

// StartIdleSwitchable is a fake session brought to Idle. The chat harness stays
// the default Claude: the switch gate follows the session's own harness.
func StartIdleSwitchable(t *testing.T, opts ...func(*server.Config)) (*servertest.Harness, context.Context, <-chan wire.Event, string, string) {
	t.Helper()
	h, ctx, evs, id, conv := servertest.StartFakeSessionWith(t, wire.CreateSessionRequest{}, opts...)
	servertest.WaitForHolder(t, filepath.Join(h.SessionsDir, id))
	servertest.Report(t, conv, agentfake.Control{State: "idle"})
	servertest.WaitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionIdle })
	return h, ctx, evs, id, conv
}
