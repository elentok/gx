// Package ticketdetail serves one ticket's detail and the actions a person may
// take on it.
package ticketdetail

import (
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/server/epics"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/diffwire"
	"github.com/elentok/gx/tickets"
)

// EpicViews is what the ticket detail takes from the epic read models.
type EpicViews interface {
	PermissionCard(addr tickets.Address) (*wire.PermissionCard, error)
	FillViewDiff(d *diffwire.ViewDiff, project string, all []tickets.Epic, e tickets.Epic)
}

// Screens finds a ticket's pty directory.
type Screens interface {
	TicketPtyDir(addr tickets.Address) (string, bool)
}

// Writer finds a ticket by address.
type Writer interface {
	FindTicket(address string) (queue.TicketRef, bool, error)
}

// History reads a ticket's event history.
type History interface {
	ReadHistory(addr tickets.Address) ([]runlog.Event, error)
}

// BackgroundTask is a fresh read of the live-task signal of a ticket's agent.
// Stoppable is set for an agent whose task gx can stop (Claude only).
type BackgroundTask struct {
	Live, Stoppable bool
}

// Deps is what the ticket detail needs from the root server. The function fields
// are root helpers that stay up.
type Deps struct {
	Epics    EpicViews
	Projects epics.Projects
	Screens  Screens
	Settings epics.Settings
	Writer   Writer
	Runs     epics.Runs
	History  History

	// WorktreeDir is where the project's iteration worktrees live; "" when the
	// project has none. Nil leaves HasWorktree unset.
	WorktreeDir func(project string) string

	CheckWaitingLabel func(address string) string
	AgentGone         func(address string) (bool, error)
	// PromptsOnRetry reports whether a paused ticket still has a live agent a Retry prompts.
	PromptsOnRetry    func(address string) bool
	LiveTask          func(address string) (BackgroundTask, error)
	TaskCard          func(address string) (*wire.BackgroundTaskCard, error)
	AmbiguousBlockers func(addr tickets.Address) []string
	// JudgeRetryable reports whether the Judge at address can be retried.
	JudgeRetryable func(address string) (bool, error)
	// JudgeFollowUp is the address of the follow-up the Judge at address judges.
	JudgeFollowUp func(address string) string
}

// Details serves the ticket detail.
type Details struct{ Deps }

// New builds the ticket detail over d.
func New(d Deps) *Details { return &Details{Deps: d} }
