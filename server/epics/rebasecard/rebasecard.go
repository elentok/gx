// Package rebasecard words the card of an epic whose rebase onto main runs or
// failed. A failed one needs the Person, who picks one of its two exits.
package rebasecard

import (
	"cmp"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/rebaseprogress"
	"github.com/elentok/gx/tickets"
)

// Card is what the card is decorated with.
type Card struct {
	// State is the epic's rebase state, and Words its pause reason.
	State, Words string
	// Panel is the epic page's steps panel, whose status the card shares; may be nil.
	Panel *rebaseprogress.RebasePanel
	// Since is when a failed rebase started to wait, if the row has no time yet.
	Since  time.Time
	Target string
}

// Decorate sets row's rebase state, status words and, on a failure, its exits.
func Decorate(row *wire.EpicListRow, c Card) {
	row.RebaseState, row.StatusWords = c.State, c.Words
	if c.Panel != nil && c.Panel.Status != "" {
		row.StatusWords = c.Panel.Status
	}
	if c.State != tickets.RebaseStateFailed {
		return
	}
	row.Section, row.StatePill, row.Verdict, row.LaunchStep = wire.SectionNeedsYou, "", "", wire.LaunchStep{}
	row.WaitingSince = cmp.Or(row.WaitingSince, c.Since)
	row.Actions = []wire.CardAction{
		{Kind: wire.CardActionRebaseTryAgain, Label: "Try again", Target: c.Target},
		{Kind: wire.CardActionRebaseResume, Label: "Resume without rebasing", Target: c.Target},
	}
}
