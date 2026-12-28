package server

import (
	"cmp"
	"fmt"
	"path/filepath"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/server/epics/prstate"
	"github.com/elentok/gx/server/prflow"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/recovery"
	"github.com/elentok/gx/server/ticketwrite"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/oneoff"
	"github.com/elentok/gx/tickets/schema"
)

// PRFlow is the Server's PR flow surface: the watcher, the open step and their test hooks.
type PRFlow struct{ s *Server }

// Watcher is the watcher of open PRs, for tests that force a pass with Tick.
func (p PRFlow) Watcher() *prflow.Watcher { return p.s.prWatch }

// live is the watcher's view of root's PR, reduced for the epic read models.
func (p PRFlow) live(root queue.RootRef) (prstate.Live, bool) {
	s := p.s
	if s.prWatch == nil {
		return prstate.Live{}, false
	}
	v, ok := s.prWatch.View(root.Project, root.Epic)
	if !ok {
		return prstate.Live{}, false
	}
	l := prstate.Live{
		Draft: v.Draft, Merged: v.State == "MERGED", Unreachable: v.Unreachable,
		Pending: v.Checks.Pending, Failed: v.Checks.Failed, Green: v.Checks.Green,
	}
	if len(v.FailedChecks) > 0 {
		l.FailedName = v.FailedChecks[0].Name
	}
	return l, true
}

// RescanIndex re-reads the ticket store now, for tests that write a ticket and
// then force a pass that reads the index.
func (p PRFlow) RescanIndex() error { return p.s.idx.Refresh() }

// prWatchHost is the root as the PR watcher sees it.
type prWatchHost struct{ s *Server }

// Watched is every epic with a stamped PR and no merged_at, read from the index.
func (h prWatchHost) Watched() []prflow.Target {
	cache := h.s.idx.ProjectCache()
	dirs, err := cache.Dirs()
	if err != nil {
		return nil
	}
	var out []prflow.Target
	for _, dir := range dirs {
		epics, ok := h.s.idx.EpicsOf(dir)
		if !ok {
			continue
		}
		for _, e := range epics {
			if e.PRNumber == 0 || e.PRURL == "" || !e.MergedAt.IsZero() {
				continue
			}
			out = append(out, prflow.Target{Project: cache.Name(dir), Epic: e.Name, Dir: e.Path, Number: e.PRNumber, URL: e.PRURL})
		}
	}
	return out
}

// AutoPR is each Awaiting PR epic of a project whose delivery is `pr` and whose
// auto-pr is on, so it needs a first PR text. A removed epic never qualifies.
// Nor does an abandoned one until a PR opens: only a Person asks for its new
// text.
func (h prWatchHost) AutoPR() []prflow.Target {
	return h.prLess(config.ProjectFile.AutoPREnabled, func(root queue.RootRef, e tickets.Epic) bool {
		return prstate.Of(e, config.DeliveryPR, prflow.HasText) == wire.EpicStateAwaitingPR && !h.Removed(root) &&
			!prflow.AbandonedSinceOpened(e.Path)
	})
}

// FollowThrough is each epic of a `pr` project holding a finished PR text and no
// PR. The text itself is the request, so neither auto-pr nor Removed is asked.
func (h prWatchHost) FollowThrough() []prflow.Target {
	return h.prLess(func(config.ProjectFile) bool { return true }, func(_ queue.RootRef, e tickets.Epic) bool {
		return e.PRNumber == 0 && e.MergedAt.IsZero() && prflow.HasLiveText(e)
	})
}

// prLess is the epics, one-offs aside, that epic accepts in the `pr` projects
// that project accepts. project.json is read on every call, so a flip applies on
// the next tick.
func (h prWatchHost) prLess(project func(config.ProjectFile) bool, epic func(queue.RootRef, tickets.Epic) bool) []prflow.Target {
	cache := h.s.idx.ProjectCache()
	dirs, err := cache.Dirs()
	if err != nil {
		return nil
	}
	var out []prflow.Target
	for _, dir := range dirs {
		pf, err := config.ReadProjectFile(dir)
		if err != nil || !pf.DeliveryIsPR() || !project(pf) {
			continue
		}
		epics, ok := h.s.idx.EpicsOf(dir)
		if !ok {
			continue
		}
		for _, e := range epics {
			if oneoff.IsOneOffsEpicName(e.Name) || !epic(queue.RootRef{Project: cache.Name(dir), Epic: e.Name}, e) {
				continue
			}
			out = append(out, prflow.Target{Project: cache.Name(dir), Epic: e.Name, Dir: e.Path})
		}
	}
	return out
}

// Removed reports whether a Person took root off the queue and it is not queued again.
func (h prWatchHost) Removed(root queue.RootRef) bool { return h.s.queue.Removed(root) }

// CancelStalePRText cancels, with its agent, the pr-text ticket of an epic with
// no PR whose project switched from `pr` to `merge`, so no PR opens. An epic
// with a PR is left alone: its PR stays tracked.
func (h prWatchHost) CancelStalePRText() {
	cache := h.s.idx.ProjectCache()
	dirs, err := cache.Dirs()
	if err != nil {
		return
	}
	for _, dir := range dirs {
		if pf, err := config.ReadProjectFile(dir); err != nil || pf.DeliveryIsPR() {
			continue
		}
		epics, ok := h.s.idx.EpicsOf(dir)
		if !ok {
			continue
		}
		for _, e := range epics {
			if e.PRNumber != 0 || !e.MergedAt.IsZero() {
				continue
			}
			h.cancelPRText(cache.Name(dir), e)
		}
	}
}

// cancelPRText cancels the epic's unfinished pr-text tickets and their agents.
func (h prWatchHost) cancelPRText(project string, e tickets.Epic) {
	for _, t := range e.Tickets {
		if !prflow.OpenOrClaimed(t, schema.TypePRText) {
			continue
		}
		addr := tickets.Address{Project: project, Epic: e.Name, ID: t.Identifier}
		_, _ = h.s.ops.Cancel(wire.QueueRequest{Address: addr.String(), Stop: true, Source: "pr-flow"})
	}
}

// ViewChanged publishes the epic's change, which drops the shared card list.
func (h prWatchHost) ViewChanged(t prflow.Target) {
	h.s.events.Publish(wire.EventTicketChanged, t.Project+":"+t.Epic)
}

func (h prWatchHost) OpenPR(root queue.RootRef) (prflow.Outcome, error) { return h.s.PR.OpenPR(root) }

// PauseCIFailing stores "CI failing" on the epic and sends its one notice.
func (h prWatchHost) PauseCIFailing(t prflow.Target, reason string) error {
	e, ok := prOpenHost(h).Epic(t.Project, t.Epic)
	if !ok {
		return fmt.Errorf("epic %s:%s not found", t.Project, t.Epic)
	}
	h.s.merger.PauseEpic(queue.RootRef{Project: t.Project, Epic: t.Epic}, e, events.CIFailing, reason)
	return nil
}

// PauseForeignConflict stores the foreign-commits block on the epic and sends its one notice.
func (h prWatchHost) PauseForeignConflict(t prflow.Target, reason string) error {
	e, ok := prOpenHost(h).Epic(t.Project, t.Epic)
	if !ok {
		return fmt.Errorf("epic %s:%s not found", t.Project, t.Epic)
	}
	h.s.merger.PauseEpic(queue.RootRef{Project: t.Project, Epic: t.Epic}, e, events.PRForeignConflict, reason)
	return nil
}

func (h prWatchHost) ForkPRMerge(root queue.RootRef) error { return h.s.merger.ForkPRMerge(root) }

func (h prWatchHost) CIFixSkills(project string) []string { return h.s.projects.CIFixSkills(project) }

// CIFixCaps are the configured attempts per check and per PR; zero means the default.
func (h prWatchHost) CIFixCaps() (perCheck, perPR int) {
	set := h.s.settings.Load()
	def := config.DefaultPRConfig()
	return cmp.Or(set.CIFixAttemptsPerCheck, def.CIFixAttemptsPerCheck), cmp.Or(set.CIFixAttemptsPerPR, def.CIFixAttemptsPerPR)
}

func (h prWatchHost) FileFlakyFollowUp(project string, from tickets.Address, f ticketwrite.FollowUp) error {
	dir, err := h.s.projects.Dir(project)
	if err != nil {
		return err
	}
	_, err = recovery.WriteFollowUpIn(filepath.Join(dir, "follow-ups"), from.String(), f, recovery.SourceEpics(h.s.projects.Dir, from)...)
	return err
}

// CancelFlowTickets cancels every unfinished ci-fix and Merge ticket of the
// epic, stopping their agents: a PR that merges while a fix runs wins.
func (h prWatchHost) CancelFlowTickets(t prflow.Target) {
	e, ok := prOpenHost(h).Epic(t.Project, t.Epic)
	if !ok {
		return
	}
	for _, tk := range e.Tickets {
		if (tk.Type != string(schema.TypeCIFix) && tk.Type != string(schema.TypeMerge)) || e.RenderedStatus(tk).Terminal() {
			continue
		}
		addr := tickets.Address{Project: t.Project, Epic: t.Epic, ID: tk.Identifier}
		_, _ = h.s.ops.Cancel(wire.QueueRequest{Address: addr.String(), Stop: true, Source: "pr-flow"})
	}
}

func (h prWatchHost) SyncTrunkAfterMerge(t prflow.Target) bool {
	return h.s.merger.SyncTrunkAfterMerge(queue.RootRef{Project: t.Project, Epic: t.Epic})
}

func (h prWatchHost) QueueRoot(root queue.RootRef, ticketID string) error {
	return h.s.merger.EnsureQueued(root, ticketID)
}

func (h prWatchHost) Env() []string { return h.s.cfg.Env }

func (h prWatchHost) NoChecksGrace() time.Duration { return h.s.settings.Load().NoChecksGrace }

func (h prWatchHost) RepoDir(project string) (string, bool) {
	pf, err := config.ReadProjectFile(filepath.Join(h.s.cfg.TicketStore, project))
	if err != nil || pf.Repo == nil {
		return "", false
	}
	return *pf.Repo, true
}
