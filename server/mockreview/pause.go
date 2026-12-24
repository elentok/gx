package mockreview

import (
	"slices"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/ticketwrite"
	"github.com/elentok/gx/tickets"
	reviewdata "github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/ticketlog"
)

// PauseReason is why a mock review pauses for the Person.
const PauseReason = "the built screens need your review"

// NothingLeft says whether the epic's review has no group to answer and no
// repair to show, so a pause would ask the Person for nothing.
func NothingLeft(epicPath string) (bool, error) {
	data, err := reviewdata.Load(epicPath)
	if err != nil || len(data.Rounds) == 0 {
		return err == nil, err
	}
	round := data.Rounds[len(data.Rounds)-1]
	return round.Finished || len(round.Groups) == 0 && len(round.ShownRepairs) == 0, nil
}

// Pause pauses the mock review ticket until the Person answers, and tells them
// once per set of groups and repairs. It starts no recovery: nothing failed.
func Pause(w *ticketwrite.Writer, dir string, addr tickets.Address, ticket tickets.Ticket, epicPath string) error {
	data, err := reviewdata.Load(epicPath)
	if err != nil {
		return err
	}
	var round reviewdata.Round
	if len(data.Rounds) > 0 {
		round = data.Rounds[len(data.Rounds)-1]
	}
	// The log is asked too: with no round, nothing remembers what was told.
	told := sameGroups(round.Told, round.Groups) && slices.Equal(round.ToldRepairs, round.ShownRepairs) && slices.ContainsFunc(queue.ReadLogLenient(ticket), func(e ticketlog.LogEvent) bool {
		return e.Type == ticketlog.EventPauseRepair && e.PauseKind == string(events.MockReview)
	})
	pause := w.PauseWithoutRecovery
	if told {
		pause = w.PauseSilently
	}
	if err := pause(dir, addr, ticket.Path, events.MockReview, PauseReason, runs.Run{}); err != nil {
		return err
	}
	// Stored after the pause, so a server stop between the two tells again.
	if len(data.Rounds) == 0 {
		return nil
	}
	return reviewdata.Update(epicPath, func(d *reviewdata.Data) error {
		last := &d.Rounds[len(d.Rounds)-1]
		last.Told = slices.Clone(last.Groups)
		last.ToldRepairs = slices.Clone(last.ShownRepairs)
		return nil
	})
}

// sameGroups compares by content: a check regroups before the Agent does, so
// the Agent's groups get new IDs every time.
func sameGroups(a, b []reviewdata.Group) bool {
	if len(a) != len(b) {
		return false
	}
	rest := slices.Clone(b)
	for _, g := range a {
		i := slices.IndexFunc(rest, func(o reviewdata.Group) bool { return sameGroup(g, o) })
		if i < 0 {
			return false
		}
		rest = slices.Delete(rest, i, i+1)
	}
	return true
}
