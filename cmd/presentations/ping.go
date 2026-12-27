package presentations

import (
	"context"

	"github.com/elentok/gx/cmd/ticketref"
)

// ping tells a running server to commit what a command just wrote. Best effort:
// the server commits these writes on its next start anyway, so a failure is
// silent.
func (d Deps) ping() {
	cl, err := d.Dial()()
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), ticketref.PingTimeout)
	defer cancel()
	_ = cl.Presentations.Changed(ctx)
}
