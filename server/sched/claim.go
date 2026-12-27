package sched

import (
	"cmp"
	"context"
	"errors"
	"path/filepath"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/ralphloop/agent"
	harnesschoice "github.com/elentok/gx/server/harness"
	"github.com/elentok/gx/server/index"
	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/server/merge"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/sched/judgeorder"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// KeepClaiming launches queued roots. The tick is the guarantee; the kick from a queue write only makes it sooner.
func (s *Scheduler) KeepClaiming(ctx context.Context) {
	// Reclaim sets holds a claim must see, and the index is empty until then.
	select {
	case <-s.Migrator.StartupDone():
	case <-ctx.Done():
		return
	}
	// A stop also ends the start-up steps, even while a migration still runs.
	if ctx.Err() != nil {
		return
	}
	poll := s.PollInterval
	if poll <= 0 {
		poll = index.DefaultPollInterval
	}
	ticker := time.NewTicker(poll)
	defer ticker.Stop()
	for {
		s.Projects.Check()
		s.Rec.CheckTrunks()
		s.Rec.StampHandMerged()
		s.releaseWaitingSlots(time.Now())
		s.ClaimNext()
		s.Explain.PublishChanges()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-s.Guards.Kicked():
		}
	}
}

// ClaimNext backfills free slots: first the open judges of the queued roots,
// up to the judge cap, then in queue order the frontier tickets of each root,
// up to its per-root cap, until the concurrency limit is reached.
// Tests call it to force a pass. It does not wait for the start-up migrations:
// KeepClaiming does.
func (s *Scheduler) ClaimNext() {
	if s.Queue.Blocked() || s.Budget.SoftReached(time.Now()) {
		return
	}
	limit := s.ConcurrencyLimit()
	running := s.Registry.Count()
	items := s.pruneTerminal(s.Queue.List())
	running = s.claimJudges(items, running, limit)
	seen := map[string]bool{}
	for _, item := range items {
		addr, err := tickets.ParseQueuedAddress(item.Address)
		if err != nil {
			continue
		}
		root := queue.RootOf(addr).String()
		if seen[root] {
			continue
		}
		seen[root] = true
		// One root fills its own slots before the next root in the queue gets a turn.
		for running < limit {
			launched, err := s.claimAfterAdoption(func() (*pendingClaim, error) { return s.claimRoot(item) })
			if err != nil {
				s.Log.Warn("claim queued root", "root", item.Address, "err", err)
				break
			}
			if !launched {
				break
			}
			running++
		}
	}
	s.claimOwed(running, limit)
}

// claimOwed relaunches the tickets a restart reopened on epics with no queue
// entry: each claim takes that ticket and no other ticket of its epic.
func (s *Scheduler) claimOwed(running, limit int) {
	for _, owed := range s.Queue.Owed() {
		if running >= limit {
			return
		}
		launched, err := s.claimAfterAdoption(func() (*pendingClaim, error) { return s.claimOwedTicket(owed) })
		if err != nil {
			s.Log.Warn("claim owed relaunch", "ticket", owed, "err", err)
		}
		if launched {
			running++
		}
	}
}

// claimOwedTicket claims the owed ticket once it is open again; it ends the debt
// of one that is no longer open.
func (s *Scheduler) claimOwedTicket(owed string) (*pendingClaim, error) {
	addr, err := tickets.ParseAddress(owed, tickets.AddressContext{})
	if err != nil {
		return nil, errors.Join(err, s.Queue.ClearOwed(owed))
	}
	root := queue.RootOf(addr)
	if s.Registry.Has(owed) || s.Registry.CountRootTickets(root.String()) >= s.PerRootLimit(root) || s.owedEnded(owed, addr) {
		return nil, nil
	}
	gen := s.generation()
	return s.claimInRoot(addr, s.Harness.ResolveTicket, nil, func(_, _ string, e tickets.Epic, _ []tickets.Epic) (tickets.Ticket, bool) {
		for _, t := range s.frontierOf(gen, e) {
			if t.Identifier == addr.ID {
				return t, true
			}
		}
		return tickets.Ticket{}, false
	})
}

// owedEnded ends the debt of an owed ticket that is no longer open and reports
// whether it did. The scan may predate a reopen, so only the disk file decides.
func (s *Scheduler) owedEnded(owed string, addr tickets.Address) bool {
	loaded, _ := s.Projects.Epics(addr.Project)
	for _, e := range loaded {
		for _, t := range e.Tickets {
			if filepath.Base(e.Path) != addr.Epic || t.Identifier != addr.ID || t.Status == string(schema.StatusOpen) {
				continue
			}
			if disk, err := schema.ParseTicket(t.Path); err == nil && disk.Status == schema.StatusOpen {
				return false
			}
			if err := s.Queue.ClearOwed(owed); err != nil {
				s.Log.Warn("clear owed relaunch", "ticket", owed, "err", err)
			}
			return true
		}
	}
	return false
}

// claimJudges starts the open judges of the queued roots in the order of
// queuedJudges, and returns the new running count. A held judge stays open and
// does not hold up the next one.
func (s *Scheduler) claimJudges(items []wire.QueueItem, running, limit int) int {
	// No free slot: collect and order nothing, as this runs on every tick.
	if running >= limit || s.Registry.CountJudges() >= s.JudgeLimit() {
		return running
	}
	judges := s.queuedJudges(items)
	if len(judges) == 0 {
		return running
	}
	resolve := s.Harness.Labeler().ResolveTicket
	memo := harnesschoice.NewPathMemo()
	for _, j := range judges {
		if running >= limit || s.Registry.CountJudges() >= s.JudgeLimit() {
			break
		}
		launched, err := s.claimAfterAdoption(func() (*pendingClaim, error) { return s.claimJudge(j, resolve, memo) })
		if err != nil {
			s.Log.Warn("claim judge", "ticket", j.Address.String(), "err", err)
		}
		if launched {
			running++
		}
	}
	return running
}

// queuedJudges is the claimable judges of every queued root, in the order of
// judgeorder.Sort.
func (s *Scheduler) queuedJudges(items []wire.QueueItem) []judgeorder.Judge {
	var out []judgeorder.Judge
	seen := map[string]bool{}
	for _, item := range items {
		addr, err := tickets.ParseQueuedAddress(item.Address)
		if err != nil {
			continue
		}
		root := queue.RootOf(addr).String()
		if seen[root] {
			continue
		}
		seen[root] = true
		// A load error is reported by the ordinary pass over the same root.
		gen := s.generation()
		loaded, _ := s.Projects.Epics(addr.Project)
		for _, e := range loaded {
			if filepath.Base(e.Path) != addr.Epic {
				continue
			}
			for _, t := range s.frontierOf(gen, e) {
				address := tickets.Address{Project: addr.Project, Epic: addr.Epic, ID: t.Identifier}
				if isJudge(t) && !s.Registry.Has(address.String()) {
					out = append(out, judgeorder.Judge{Item: item, Ticket: t, Address: address})
				}
			}
		}
	}
	var from *judges.Judges
	if s.Launcher != nil {
		from = s.Launcher.Judges
	}
	judgeorder.Sort(out, from)
	return out
}

// pruneTerminal takes queued ticket entries off the queue once their ticket is
// done or cancelled, so hand edits and history already on disk are covered
// too, and returns the surviving items. Epic entries are never dropped, and the
// last entry of a root stays because it is what keeps the root queued.
// Each root is computed once and each project's epics are loaded at most once.
func (s *Scheduler) pruneTerminal(items []wire.QueueItem) []wire.QueueItem {
	type entry struct {
		addr tickets.Address
		root string
		ok   bool
	}
	entries := make([]entry, len(items))
	perRoot := map[string]int{}
	for i, item := range items {
		if addr, err := tickets.ParseQueuedAddress(item.Address); err == nil {
			entries[i] = entry{addr: addr, root: queue.RootOf(addr).String(), ok: true}
			perRoot[entries[i].root]++
		}
	}
	epicsByProject := map[string][]tickets.Epic{}
	kept := make([]wire.QueueItem, 0, len(items))
	for i, item := range items {
		e := entries[i]
		if e.ok && e.addr.ID != "" && perRoot[e.root] > 1 {
			loaded, seen := epicsByProject[e.addr.Project]
			if !seen {
				loaded, _ = s.Projects.Epics(e.addr.Project)
				epicsByProject[e.addr.Project] = loaded
			}
			if s.dropIfTerminal(item.Address, e.addr, loaded) {
				perRoot[e.root]--
				continue
			}
		}
		kept = append(kept, item)
	}
	return kept
}

// dropIfTerminal drops the queued ticket entry when its ticket in loaded is
// terminal, and reports whether it did.
func (s *Scheduler) dropIfTerminal(queued string, addr tickets.Address, loaded []tickets.Epic) bool {
	for _, e := range loaded {
		if filepath.Base(e.Path) != addr.Epic {
			continue
		}
		for _, t := range e.Tickets {
			if t.Identifier != addr.ID || !t.IsTerminal() {
				continue
			}
			dropped, err := s.Queue.DropItem(queued)
			if err != nil {
				s.Log.Warn("drop terminal queue item", "address", queued, "err", err)
			}
			return dropped
		}
	}
	return false
}

// ClaimTicket claims and launches one ticket the way a claim pass would, but
// without asking the frontier, and reports whether an iteration launched. For
// tests.
func (s *Scheduler) ClaimTicket(address, agentKind string) (bool, error) {
	addr, err := tickets.ParseAddress(address, tickets.AddressContext{})
	if err != nil {
		return false, err
	}
	ref, ok, err := s.Writer.FindTicket(address)
	if err != nil || !ok {
		return false, errors.Join(err, errors.New("no ticket "+address))
	}
	if ref.WriteRefusal != "" {
		return false, errors.New(ref.WriteRefusal)
	}
	epics, err := tickets.Load(ref.ProjectDir)
	if err != nil {
		return false, err
	}
	return s.ClaimAndLaunch(queue.RootOf(addr), addr, ref.Ticket, ref.Repo, agent.AgentKind(agentKind), epics)
}

// releaseWaitingSlots frees the slots of agents that waited past the grace
// period, up to the release cap. The agents stay alive.
func (s *Scheduler) releaseWaitingSlots(now time.Time) {
	st, def := s.Settings.Load(), config.DefaultExecutionQueueConfig()
	grace := cmp.Or(st.WaitingSlotGrace, def.WaitingSlotGrace)
	if n := s.Registry.ReleaseWaiting(now, grace, st.MaxReleasedAgents); n > 0 {
		s.Log.Info("released waiting slots", "count", n)
	}
}

// StalledNudgeDelay is how long an idle agent with no report waits for its
// nudge. A negative setting, which no config file can produce, turns the nudge
// off for tests whose fake agents never leave idle again.
func (s *Scheduler) StalledNudgeDelay() time.Duration {
	d := cmp.Or(s.Settings.Load().StalledNudgeDelay, config.DefaultExecutionQueueConfig().StalledNudgeDelay)
	return max(d, 0)
}

// claimAfterAdoption runs claim once a late-finish adoption in flight is
// done, so a root never launches an investigation the adoption is about to cancel.
// The lock covers the decision and the claim write only; the launch runs on its
// own goroutine, so one slow launch holds up neither the adoption nor the loop.
func (s *Scheduler) claimAfterAdoption(pick func() (*pendingClaim, error)) (bool, error) {
	c, err := s.claimAndReserve(func() (*pendingClaim, error) {
		s.Guards.AdoptMu.Lock()
		p, err := pick()
		if p == nil || err != nil {
			s.Guards.AdoptMu.Unlock()
			return nil, err
		}
		p.afterCommit = s.Guards.AdoptMu.Unlock
		return p, nil
	})
	if c == nil || err != nil {
		return false, err
	}
	s.Launcher.goLaunch(c)
	return true, nil
}

// pendingClaim is a picked ticket whose claim is not written yet. afterCommit,
// when set, runs once commit returns, before the slot is reserved.
type pendingClaim struct {
	commit      func() (*claimed, error)
	afterCommit func()
}

// claimAndReserve is the one claim-and-reserve step: under claimMu it picks (before
// the queue lock, as a pick can retry a held merge), commits under that lock and takes
// the slot, so the claim loop and a human Retry never count one slot as free twice.
// The caller launches the claim; nil means nothing was claimed or it was running.
func (s *Scheduler) claimAndReserve(pick func() (*pendingClaim, error)) (*claimed, error) {
	s.claimMu.Lock()
	defer s.claimMu.Unlock()
	p, err := pick()
	if p == nil || err != nil {
		return nil, err
	}
	unlock := s.Queue.LockClaims()
	defer unlock()
	c, err := p.commit()
	if p.afterCommit != nil {
		p.afterCommit()
	}
	if c == nil || err != nil {
		return nil, err
	}
	if !s.Launcher.reserve(c) {
		return nil, nil
	}
	return c, nil
}

// ClaimAndLaunch is the human Retry's claim: it writes the claim to the ticket
// file first, so markdown stays the truth, then launches inline. A failed launch
// pauses the ticket stuck rather than leaving a claim with no agent behind it.
// launched is false when the ticket paused on an ambiguous base: no agent runs.
// A launch that ends without an agent kicks the claim loop to refill the slot.
// epics is the project's loaded epics, for the base derivation.
func (s *Scheduler) ClaimAndLaunch(root queue.RootRef, queued tickets.Address, t tickets.Ticket, repo string, agentKind agent.AgentKind, epics []tickets.Epic) (bool, error) {
	c, err := s.claimAndReserve(func() (*pendingClaim, error) {
		return &pendingClaim{commit: func() (*claimed, error) {
			return s.Launcher.claim(root, queued, t, repo, agentKind, epics)
		}}, nil
	})
	if c == nil || err != nil {
		return false, err
	}
	c.manual = true
	launched, err := s.Launcher.launchClaimed(c)
	if !launched {
		s.Guards.Kick()
	}
	return launched, err
}

// PerRootLimit is how many agents one root may run at once, as its project
// sees it. The one-offs root uses the one-off cap instead of the per-root one;
// old single-ticket one-off epics are roots of their own and keep the per-root
// cap.
func (s *Scheduler) PerRootLimit(root queue.RootRef) int {
	caps := s.Projects.ExecutionQueueConfig(root.Project)
	if root.Epic == queue.OneOffsEpic {
		return caps.MaxOneOffAgents
	}
	return caps.MaxConcurrentTicketsPerEpic
}

// ProjectAtCap reports whether the project's own max-agents cap is reached. The
// cap is read from project.json on every call, so an edit applies at the next
// decision; an absent, unreadable or non-positive cap means no project cap.
func (s *Scheduler) ProjectAtCap(project string) (running, limit int, atCap bool) {
	dir, err := s.Projects.Dir(project)
	if err != nil {
		return 0, 0, false
	}
	pf, err := config.ReadProjectFile(dir)
	if err != nil || pf.MaxAgents == nil || *pf.MaxAgents <= 0 {
		return 0, 0, false
	}
	running, limit = s.Registry.CountProject(project), *pf.MaxAgents
	return running, limit, running >= limit
}

// ConcurrencyLimit is how many agents may run at once across all projects.
func (s *Scheduler) ConcurrencyLimit() int {
	if n := s.Settings.Load().MaxAgents; n > 0 {
		return n
	}
	return config.DefaultExecutionQueueConfig().MaxAgents
}

// JudgeLimit is how many judge agents may be live across all projects.
func (s *Scheduler) JudgeLimit() int {
	return cmp.Or(s.Settings.Load().MaxJudges, config.DefaultExecutionQueueConfig().MaxJudges)
}

// claimRoot writes the claim of item's root's next ticket and returns it, or nil
// when nothing was claimed.
func (s *Scheduler) claimRoot(item wire.QueueItem) (*pendingClaim, error) {
	addr, err := tickets.ParseQueuedAddress(item.Address)
	if err != nil {
		return nil, err
	}
	root := queue.RootOf(addr)
	if s.Registry.CountRootTickets(root.String()) >= s.PerRootLimit(root) {
		return nil, nil
	}
	return s.claimInRoot(addr, s.Harness.ResolveTicket, nil, func(projectDir, repo string, e tickets.Epic, loaded []tickets.Epic) (tickets.Ticket, bool) {
		s.CheckDeadlock(root, projectDir, e)
		t, ok := s.NextUntracked(addr.Project, e)
		if !ok {
			s.Merger.RetryHeldMerge(root, e, loaded, repo)
			return t, false
		}
		return t, !s.parentAwaitsAdoption(projectDir, addr, e, t)
	})
}

// claimJudge claims j, unless the frontier no longer offers it. No root cap
// applies to a judge.
func (s *Scheduler) claimJudge(j judgeorder.Judge, resolve func(tickets.Address, tickets.Ticket) harnesschoice.TicketHarness, memo *harnesschoice.PathMemo) (*pendingClaim, error) {
	addr, err := tickets.ParseQueuedAddress(j.Item.Address)
	if err != nil {
		return nil, err
	}
	gen := s.generation()
	return s.claimInRoot(addr, resolve, memo, func(_, _ string, e tickets.Epic, _ []tickets.Epic) (tickets.Ticket, bool) {
		for _, t := range s.frontierOf(gen, e) {
			if t.Identifier == j.Ticket.Identifier && isJudge(t) && !s.Registry.Has(j.Address.String()) {
				return t, true
			}
		}
		return tickets.Ticket{}, false
	})
}

// claimInRoot picks the ticket pick chooses in the epic of addr, the root's
// queued address, and returns its pending claim, or nil when a project check or
// a hold stops it. The commit checks that the epic still has an entry (or owes
// the ticket a relaunch) and writes the claim. A claim that paused instead
// (ambiguous base) launches nothing, so it used no slot.
func (s *Scheduler) claimInRoot(
	addr tickets.Address,
	resolve func(tickets.Address, tickets.Ticket) harnesschoice.TicketHarness,
	memo *harnesschoice.PathMemo,
	pick func(projectDir, repo string, e tickets.Epic, loaded []tickets.Epic) (tickets.Ticket, bool),
) (*pendingClaim, error) {
	if _, _, atCap := s.ProjectAtCap(addr.Project); atCap {
		return nil, nil
	}
	if _, missing := s.Projects.UnavailablePath(addr.Project); missing {
		return nil, nil
	}
	if _, held := s.Disks.FreshHeldDisk(addr.Project); held {
		return nil, nil
	}
	if _, missing := s.Rec.TrunkMissing.Get(addr.Project); missing {
		return nil, nil
	}
	if _, blocked := s.Rec.MigrationBlock(addr.Project); blocked {
		return nil, nil
	}
	projectDir, repo, err := s.Projects.Of(addr.Project)
	if err != nil {
		return nil, err
	}
	// The epics of the last scan, not a fresh load: this runs every poll tick for
	// every queued root. The sum check below catches a file the scan has not seen.
	loaded, err := s.Projects.Epics(addr.Project)
	if err != nil {
		return nil, err
	}
	for _, e := range loaded {
		if filepath.Base(e.Path) != addr.Epic {
			continue
		}
		t, ok := pick(projectDir, repo, e, loaded)
		if !ok {
			return nil, nil
		}
		ticketAddr := tickets.Address{Project: addr.Project, Epic: addr.Epic, ID: t.Identifier}.String()
		resolved := resolve(tickets.Address{Project: addr.Project, Epic: addr.Epic, ID: t.Identifier}, t)
		// The hold comes first: a held ticket must not cost a file hash each pass.
		if _, held := s.Explain.ClaimHoldIn(memo, addr.Project, t, resolved.ResolvedHarness); held && (!t.IsMockReview() || s.Launcher.Mocks.Waits(ticketAddr)) {
			return nil, nil
		}
		// A missed watch event can leave the index behind the file; claiming
		// on that view could schedule the wrong thing, so wait for the index.
		onDisk, err := index.FileSum(t.Path)
		if err != nil {
			return nil, err
		}
		if seen, _ := s.Index.SumOf(ticketAddr); seen != onDisk {
			s.Guards.Refused.Set(ticketAddr, true)
			return nil, nil
		}
		s.Guards.Refused.Set(ticketAddr, false)
		return &pendingClaim{commit: func() (*claimed, error) {
			if !s.Queue.Admits(ticketAddr) {
				return nil, nil
			}
			c, err := s.Launcher.claim(queue.RootOf(addr), addr, t, repo, resolved.Harness, loaded)
			if c != nil && err == nil {
				if err := s.Queue.ClearOwed(ticketAddr); err != nil {
					s.Log.Warn("clear owed relaunch", "ticket", ticketAddr, "err", err)
				}
			}
			return c, err
		}}, nil
	}
	return nil, nil
}

// parentAwaitsAdoption reports whether t's parent reported finished after its
// pause and is not adopted yet. The report alone makes t claimable, so without
// this a claim landing between the report and the adoption's lock (adoptMu)
// launches an investigation the adoption is about to cancel.
func (s *Scheduler) parentAwaitsAdoption(dir string, addr tickets.Address, e tickets.Epic, t tickets.Ticket) bool {
	if t.Parent == nil {
		return false
	}
	for _, p := range e.Tickets {
		if p.Identifier != *t.Parent || !merge.AdoptablePause(schema.Status(p.Status), p.PauseReason) {
			continue
		}
		return merge.HasLateFinish(dir, tickets.Address{Project: addr.Project, Epic: addr.Epic, ID: p.Identifier}, p.Path)
	}
	return false
}

// NextUntracked is the first frontier ticket of e with no registry entry that
// is not a judge: the ticket a claim of e's root starts next, and the one its
// pending row names. The last scan can still list a ticket whose launch already
// began.
func (s *Scheduler) NextUntracked(project string, e tickets.Epic) (tickets.Ticket, bool) {
	for _, t := range s.frontierOf(s.generation(), e) {
		addr := tickets.Address{Project: project, Epic: filepath.Base(e.Path), ID: t.Identifier}
		if !isJudge(t) && !s.Registry.Has(addr.String()) {
			return t, true
		}
	}
	return tickets.Ticket{}, false
}
