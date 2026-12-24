package merge

import (
	"errors"
	"net/http"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/ralphloop"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
)

// Routes lists the epic merge, stash-merge and rebase writes, each with its
// web variant. The getters are called per request, so a route can be listed
// before its Merger and Landing are built.
func Routes(merger func() *Merger, landing func() *Landing) []wire.Route {
	write := func(pattern string, do func() func(wire.QueueRequest) (wire.QueueResult, error)) wire.Route {
		return wire.Route{
			Pattern:    pattern,
			Web:        wire.WebWrite,
			Handler:    func(w http.ResponseWriter, r *http.Request) { queue.Handler(do())(w, r) },
			WebHandler: func(w http.ResponseWriter, r *http.Request) { queue.HandlerWeb(do())(w, r) },
		}
	}
	// The two failed-rebase exits are web-only: no socket handler, no CLI twin
	// (ADR 0042).
	webOnly := func(pattern string, do func(*Merger, wire.QueueRequest) (wire.QueueResult, error)) wire.Route {
		return wire.Route{
			Pattern: pattern, Web: wire.WebWrite,
			WebHandler: func(w http.ResponseWriter, r *http.Request) {
				queue.HandlerWeb(func(req wire.QueueRequest) (wire.QueueResult, error) { return do(merger(), req) })(w, r)
			},
		}
	}
	// The menus that offer a rebase hold no state token. RebaseOnMain refuses
	// by the epic's own state and the preview is read live, so none is needed.
	stateless := func(pattern string, do func(*Merger, wire.QueueRequest) (wire.QueueResult, error)) wire.Route {
		return wire.Route{
			Pattern: pattern, Web: wire.WebWrite,
			WebHandler: func(w http.ResponseWriter, r *http.Request) {
				queue.HandlerWebStateless(func(req wire.QueueRequest) (wire.QueueResult, error) { return do(merger(), req) })(w, r)
			},
		}
	}
	return []wire.Route{
		stateless("POST /v1/epics/rebase-preview", RebasePreview),
		webOnly("POST /v1/epics/rebase-try-again", RebaseTryAgain),
		webOnly("POST /v1/epics/rebase-resume-without", RebaseResumeWithout),
		stateless("POST /v1/epics/rebase-push-preview", RebasePushPreview),
		stateless("POST /v1/epics/rebase-push-again", RebasePushAgain),
		write("POST /v1/epics/merge", func() func(wire.QueueRequest) (wire.QueueResult, error) { return merger().EpicMerge }),
		write("POST /v1/epics/stash-merge", func() func(wire.QueueRequest) (wire.QueueResult, error) { return landing().EpicStashMerge }),
		stateless("POST /v1/epics/rebase", RebaseOnMain),
	}
}

// LandingOf is the Landing m lands through. For tests; a function, as Merger is at its method limit.
func LandingOf(m *Merger) *Landing { return m.landing }

// CompleteRootOf runs the all-done check of address's root as if its
// iteration had just settled. For tests.
func (s *Merger) CompleteRootOf(address string) error {
	addr, err := tickets.ParseAddress(address, tickets.AddressContext{})
	if err != nil {
		return err
	}
	_, t, ok := s.host.FreshTicket(addr)
	if !ok {
		return errors.New("no ticket " + address)
	}
	s.CompleteRootIfDone(queue.RootOf(addr), ralphloop.OneIteration{Epic: addr.Epic, Ticket: t})
	return nil
}

// RemoveMergedWorktreeSettled starts the post-merge worktree removal the way
// stampEpic does, on the settle group. For tests.
func (s *Reconciler) RemoveMergedWorktreeSettled(project, epic string) {
	root := queue.RootRef{Project: project, Epic: epic}
	s.guards.GoSettle(func() { s.RemoveMergedWorktree(root) })
}

// SetMergeInto swaps the merge core a root merge calls. For tests.
func (s *Merger) SetMergeInto(f func(git.Repo, []git.Worktree, string, string) (history.MergeOutcome, error)) {
	s.mergeInto = f
}

// SetMergedProbe swaps the poll-time ancestry check. For tests.
func (s *Reconciler) SetMergedProbe(f func(repo, ancestor, descendant string) (bool, error)) {
	s.mergedProbe = f
}

// HoldTrunkLock takes the project's trunk lock the way a merge does, until
// release runs. For tests.
func (s *Merger) HoldTrunkLock(project, trunk string) (release func(), err error) {
	_, repo, err := s.projects.Of(project)
	if err != nil {
		return nil, err
	}
	return s.guards.Trunks.Lock(repo, trunk), nil
}

// SetRebaseHooks swaps the rebase's stop and conflict agent. For tests; a
// function, as Merger is at its method limit.
func SetRebaseHooks(m *Merger, h RebaseHooks) { m.rebase.hooks = h }

// LockedTrunks lists the trunks any merge has locked so far, in any repo. For
// tests.
func (s *Merger) LockedTrunks() []string {
	return s.guards.Trunks.Locked()
}
