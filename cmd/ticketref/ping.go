package ticketref

import (
	"context"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
)

// PingTimeout bounds each best-effort call to a running server.
const PingTimeout = time.Second

// PingServer tells a running server that a direct write changed path's ticket,
// so the stream updates at once. Best effort: the file is already written and
// is the truth, so a down server (or any failure) is silent — the server's own
// watch and poll pick the change up when it runs.
func PingServer(env cmdbase.Env, path string) {
	PingLabels(env.Dial(), TicketLabel(path))
}

// PingLabels is PingServer for callers that already hold the labels, such as a
// path that no longer exists, through the given dialer.
func PingLabels(dial func() (*apiclient.Client, error), labels ...string) {
	cl, err := dial()
	if err != nil {
		return
	}
	for _, l := range labels {
		ctx, cancel := context.WithTimeout(context.Background(), PingTimeout)
		_ = cl.Tickets.Changed(ctx, l)
		cancel()
	}
}
