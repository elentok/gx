package spec

import (
	"fmt"
	"time"

	"github.com/elentok/gx/server/servertest"
)

// OneOffs collects the tickets of one one-offs epic, numbering them in order.
type OneOffs struct{ Tickets []Ticket }

// Add seeds the next one-off and returns its id.
func (o *OneOffs) Add(slug string, opts servertest.TicketOpts) string {
	id := fmt.Sprintf("%02d", len(o.Tickets)+1)
	o.Tickets = append(o.Tickets, Ticket{ID: id, Slug: slug, Opts: opts})
	return id
}

// Child seeds a one-off forked from parent.
func (o *OneOffs) Child(parent, slug string, opts servertest.TicketOpts) {
	opts.Parent = parent
	o.Tickets = append(o.Tickets, Ticket{ID: parent + "a", Slug: slug, Opts: opts})
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// Finished is a one-off with the given terminal status that ran for ran after it
// was created.
func Finished(status, kind string, created time.Time, ran time.Duration, result string) servertest.TicketOpts {
	opts := servertest.TicketOpts{Type: kind, Status: status, CreatedAt: stamp(created), ElapsedTime: int(ran.Seconds()), Result: result}
	if status == "cancelled" {
		opts.CancelledAt = stamp(created.Add(ran))
		return opts
	}
	opts.ClaimedAt, opts.DoneAt = stamp(created), stamp(created.Add(ran))
	return opts
}

// Done is a one-off that finished well.
func Done(kind string, created time.Time, ran time.Duration, result string) servertest.TicketOpts {
	return Finished("done", kind, created, ran, result)
}

// Pending is a one-off that has not finished.
func Pending(status, kind string, created time.Time, blockedBy ...string) servertest.TicketOpts {
	return servertest.TicketOpts{Type: kind, Status: status, CreatedAt: stamp(created), BlockedBy: blockedBy}
}

// Paused is a prompt one-off that stopped for reason.
func Paused(reason string, created time.Time, blockedBy ...string) servertest.TicketOpts {
	return servertest.TicketOpts{Type: "prompt", PauseReason: reason, CreatedAt: stamp(created), BlockedBy: blockedBy}
}
