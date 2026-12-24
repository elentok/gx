// Package mockreviewrun runs a claimed mock review ticket: gx checks the mocks
// itself, and asks for an agent only when something is left open. It is apart
// from mockreview because it needs server/merge, which imports mockreview.
package mockreviewrun

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sync"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/ralphloop"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/ticketops"
	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/index"
	"github.com/elentok/gx/server/merge"
	"github.com/elentok/gx/server/mockreview"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/ticketwrite"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/mockrun"
)

// CheckFunc is the signature of mockreview.Check.
type CheckFunc func(context.Context, tickets.Epic, mockcapture.Browser, io.Writer, mockrun.Deps) mockreview.Result

// Runner holds what a run needs of the server.
type Runner struct {
	Log      *slog.Logger
	Projects *projects.Registry
	Writer   *ticketwrite.Writer
	Events   *broker.Broker
	Index    *index.Index
	Landing  *merge.Landing
	Merger   *merge.Merger
	Sessions *sessions.Manager
	// Check is nil for mockreview.Check.
	Check CheckFunc
	// CommitlessRef is the commit the check's worktree is made at.
	CommitlessRef func(tickets.Address, tickets.Ticket, string, []tickets.Epic) (string, error)
	// Done tells that a ticket is done.
	Done func(tickets.Address, string)
	// Hold asks the claim holds: why no agent of that kind may start now.
	Hold func(string, tickets.Ticket, agent.AgentKind) (string, bool)
	// waiting holds the address of each review whose last check left something
	// open while its agent was held. A restart forgets it, which costs one check.
	waiting sync.Map
}

// Waits reports whether the review at address waits for a hold to end, so the
// claim loop must respect the holds: any other review's check needs no agent.
func (r *Runner) Waits(address string) bool {
	_, waits := r.waiting.Load(address)
	return waits
}

// claimed is a claimed mock review ticket.
type claimed struct {
	root    queue.RootRef
	address tickets.Address
	ticket  tickets.Ticket
	// dir is the project's ticket dir.
	dir, repo string
	epics     []tickets.Epic
}

// Run checks the mocks of the epic of a claimed mock review ticket and settles
// the ticket on the outcome, unless launch asks the caller to start the agent on
// it. stopped hands the claim back after the server's stop, and when the agent
// of kind is held; a manual claim is a person's, which no hold stops.
func (r *Runner) Run(
	root queue.RootRef, address tickets.Address, ticket tickets.Ticket, dir, repo string,
	epics []tickets.Epic, kind agent.AgentKind, manual bool, stopped func(tickets.Address, string, string),
) (launch bool) {
	t := claimed{root, address, ticket, dir, repo, epics}
	r.waiting.Delete(address.String())
	// Cancelled at the server's stop.
	ctx, release := r.Sessions.Watches.Context()
	defer release()
	one := ralphloop.OneIteration{Context: ctx, RepoDir: repo, Epic: address.Epic, ScratchDir: dir, Ticket: ticket}
	result := r.check(ctx, t, one)
	// A stop is not a failure: nothing pauses and nothing is published.
	if ctx.Err() != nil {
		stopped(address, ticket.Path, "server stopped during launch")
		return false
	}
	var err error
	switch {
	case result.Outcome == mockreview.Clean:
		err = r.done(t, one)
	case result.Outcome == mockreview.NeedsReview && result.Open:
		verdict, held := r.Hold(address.Project, ticket, kind)
		if manual || !held {
			return true
		}
		// Stored first: the claim loop may see the ticket open at once.
		r.waiting.Store(address.String(), true)
		stopped(address, ticket.Path, "held: "+verdict)
		return false
	case result.Outcome == mockreview.NeedsReview:
		err = mockreview.Pause(r.Writer, dir, address, ticket, r.epicPath(address))
	default:
		err = r.pause(t, events.IterationError, "mock check cannot run: "+result.Cause.Error())
	}
	if err != nil {
		r.Log.Warn("settle mock review", "ticket", t.address.String(), "err", err)
	}
	return false
}

// epicPath is empty when the epic cannot be read, which fails the pause.
func (r *Runner) epicPath(address tickets.Address) string {
	epic, _ := r.Writer.FreshEpic(address.Project, address.Epic)
	return epic.Path
}

func (r *Runner) check(ctx context.Context, t claimed, one ralphloop.OneIteration) (result mockreview.Result) {
	cannotRun := func(err error) mockreview.Result {
		return mockreview.Result{Outcome: mockreview.CannotRun, Cause: err}
	}
	epic, ok := r.Writer.FreshEpic(t.address.Project, t.address.Epic)
	if !ok {
		return cannotRun(errors.New("the epic cannot be read"))
	}
	mode := r.Landing.IterationModeFor(t.address, t.ticket)
	if mode.ScratchDir == "" {
		ref, err := r.CommitlessRef(t.address, t.ticket, t.repo, t.epics)
		if err != nil {
			return cannotRun(fmt.Errorf("base: %w", err))
		}
		mode.Ref = ref
	}
	deps := r.Projects.DepsWith(nil, t.address)
	wt, err := mode.Prepare(deps, one)
	if err != nil {
		return cannotRun(err)
	}
	defer func() {
		if err := mode.Discard(deps, one, wt); err != nil {
			r.Log.Warn("discard mock review worktree", "ticket", t.address.String(), "err", err)
		}
	}()
	check := r.Check
	if check == nil {
		check = mockreview.Check
	}
	env := harness.LaunchEnv(os.Environ(), r.Projects.LaunchVariablesLogged(t.address.Project))
	return check(ctx, epic, mockcapture.Browser{Dir: wt.Path, Env: env}, io.Discard, mockrun.Real(env, io.Discard))
}

// pause starts no recovery: a failed check has no agent to recover.
func (r *Runner) pause(t claimed, kind events.Kind, reason string) error {
	return r.Writer.PauseWithoutRecovery(t.dir, t.address, t.ticket.Path, kind, reason, runs.Run{})
}

func (r *Runner) done(t claimed, one ralphloop.OneIteration) error {
	if err := ticketops.MarkDone(t.ticket.Path); err != nil {
		return err
	}
	if err := r.Index.Refresh(); err != nil {
		r.Log.Warn("refresh after mock review", "ticket", t.address.String(), "err", err)
	}
	address := t.address.String()
	r.Events.Publish(wire.EventTicketDone, address)
	r.Writer.StampFinished(t.address, t.ticket.Path, false)
	r.Done(t.address, t.ticket.Path)
	r.Merger.CompleteRootIfDone(t.root, one)
	return nil
}
