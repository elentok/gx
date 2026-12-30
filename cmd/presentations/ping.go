package presentations

import (
	"context"
	"net/url"
	"strings"

	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/server/wire/presentationlist"
)

// ping tells a running server to commit what a command just wrote, and which
// chat wrote it. Best effort: the server commits these writes on its next start
// anyway, so a failure is silent.
func (d Deps) ping(address string) {
	cl, err := d.Dial()()
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), ticketref.PingTimeout)
	defer cancel()
	_ = cl.Presentations.Changed(ctx, presentationlist.ChangedRequest{
		Address: address, SessionID: d.Getenv(holder.AgentSessionEnv),
	})
}

// pageLink is the web page of the presentation at "project:name", or the address
// itself when no server answers or its web UI is off.
func (d Deps) pageLink(address string) string {
	cl, err := d.Dial()()
	if err != nil {
		return address
	}
	ctx, cancel := context.WithTimeout(context.Background(), ticketref.PingTimeout)
	defer cancel()
	h, err := cl.Handshake(ctx)
	if err != nil || h.WebURL == "" {
		return address
	}
	project, name, _ := strings.Cut(address, ":")
	return strings.TrimRight(h.WebURL, "/") + "/#/presentations/" + project + ":" + url.PathEscape(name)
}
