package merge

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/ralphloop"
	"github.com/elentok/gx/ralphloop/deps"
	rlmerge "github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/ralphloop/supervise"
	"github.com/elentok/gx/server/epics"
	"github.com/elentok/gx/server/merge/rebaselist"
	"github.com/elentok/gx/server/merge/rebaseoffer"
	"github.com/elentok/gx/server/merge/rebasepanel"
	"github.com/elentok/gx/server/merge/rebaserestore"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/sched/rebasenote"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/rebaseprogress"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
)

// The four steps of a rebase onto main, as the steps panel names them.
const (
	RebaseStepStop    = rebasepanel.StepStop
	RebaseStepFeature = rebasepanel.StepFeature
	RebaseStepTickets = rebasepanel.StepTickets
	RebaseStepResume  = rebasepanel.StepResume
)

// RebaseHooks are the parts of a rebase that reach outside the repo: stopping a
// run and the conflict agent.
type RebaseHooks struct {
	StopRun        func(runs.TrackedRun) error
	ResolveFeature func(dir string) error
	ResolveTicket  func(dir, id string) error
	LockWait       rlmerge.RebaseLockWait
}

// RebaseProgress is what the steps panel reads while a rebase runs.
type RebaseProgress = rebaseprogress.RebaseProgress

// rebaseState is the Merger's rebase hooks and live progress.
type rebaseState struct {
	hooks    RebaseHooks
	mu       sync.Mutex
	progress map[string]RebaseProgress
	// changed tells open pages to refetch: progress lives in memory and the run
	// log, and the store watcher sees neither.
	changed func(root queue.RootRef)
}

func (r *rebaseState) set(root queue.RootRef, f func(p *RebaseProgress)) {
	if r.changed != nil {
		// Deferred first, so it runs after the unlock: a reader must not block on it.
		defer r.changed(root)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.progress == nil {
		r.progress = map[string]RebaseProgress{}
	}
	p := r.progress[root.String()]
	f(&p)
	r.progress[root.String()] = p
}

func (r *rebaseState) clear(root queue.RootRef) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.progress, root.String())
}

// RebaseProgressOf is the live progress of root's rebase; false when none runs.
// A function, as Merger is at its method limit.
func RebaseProgressOf(m *Merger, root queue.RootRef) (RebaseProgress, bool) {
	m.rebase.mu.Lock()
	defer m.rebase.mu.Unlock()
	p, ok := m.rebase.progress[root.String()]
	return p, ok
}

// RebaseOnMain refuses or starts the rebase of an epic onto main. After the
// pre-checks it writes rebase_state: rebasing, checks the trunk guard once and
// runs the four steps on the settle group, so the call returns at once.
func RebaseOnMain(s *Merger, req wire.QueueRequest) (wire.QueueResult, error) {
	return startRebase(s, req, false)
}

// RebaseTryAgain runs the whole rebase again on an epic whose last rebase
// failed. It takes no second confirm and adds no pause reason.
func RebaseTryAgain(s *Merger, req wire.QueueRequest) (wire.QueueResult, error) {
	return startRebase(s, req, true)
}

// RebaseResumeWithout leaves a failed rebase: it clears the rebase fields,
// logs rebase-abandoned and keeps the abandon in the progress record. Every
// branch was restored by the failure, so nothing else changes.
func RebaseResumeWithout(s *Merger, req wire.QueueRequest) (wire.QueueResult, error) {
	m, err := s.loadMergeEpic(req)
	if err != nil {
		return mergeVerbError(err)
	}
	if res, refused := needFailedRebase(m); refused {
		return res, nil
	}
	if err := epicstamp.ClearEpicFields(m.epic.Path, "rebase_state", "rebase_reason"); err != nil {
		return wire.QueueResult{}, err
	}
	s.rebase.set(m.root, func(p *RebaseProgress) { *p = RebaseProgress{Abandoned: true} })
	_ = RebaseAbandoned(m.dir, m.root.Epic)
	return wire.QueueResult{}, nil
}

func needFailedRebase(m mergeEpicRef) (wire.QueueResult, bool) {
	if st := m.epic.RebaseState; st != tickets.RebaseStateFailed {
		return queue.Refusal(wire.ReasonEpicNotOpen, fmt.Sprintf("the rebase of %s has not failed", m.root)), true
	}
	return wire.QueueResult{}, false
}

func startRebase(s *Merger, req wire.QueueRequest, again bool) (wire.QueueResult, error) {
	m, err := s.loadMergeEpic(req)
	if err != nil {
		return mergeVerbError(err)
	}
	if again {
		if res, refused := needFailedRebase(m); refused {
			return res, nil
		}
	} else if st := m.epic.RebaseState; st != "" {
		return queue.Refusal(wire.ReasonEpicNotOpen, fmt.Sprintf("%s is already %s a rebase", m.root, st)), nil
	}
	if !m.epic.MergedAt.IsZero() {
		return queue.Refusal(wire.ReasonAlreadyMerged, m.root.String()+" is merged already"), nil
	}
	if epics.OnlyMergeTicketsRemain(m.epic) {
		return queue.Refusal(wire.ReasonEpicNotOpen, m.root.String()+" is merging into trunk"), nil
	}
	_, base, target, err := s.EpicRefs(m.root.Project, m.epics, m.root.Epic, m.repo)
	if err != nil {
		return wire.QueueResult{}, err
	}
	if name, ok := rebaseoffer.UnmergedBase(m.root.Epic, m.epics, base); ok {
		return queue.Refusal(wire.ReasonEpicNotOpen, fmt.Sprintf("the base epic %s is not merged yet", name)), nil
	}
	if !git.RefExists(m.repo, "refs/heads/"+m.epic.Branch()) {
		return queue.Refusal(wire.ReasonBranchMissing, m.root.String()+" has no feature branch"), nil
	}
	rebasing := map[string]any{"rebase_state": tickets.RebaseStateRebasing, "rebase_reason": tickets.RebaseReasonRebasing}
	if err := epicstamp.OverwriteEpicFields(m.epic.Path, rebasing); err != nil {
		return wire.QueueResult{}, err
	}
	// Taken and dropped at once: an epic merge that started holds it, and the
	// rebase must not wait on it nor hold it.
	unlock, ok := s.guards.Trunks.TryLock(m.repo, target)
	if !ok {
		_ = epicstamp.ClearEpicFields(m.epic.Path, "rebase_state", "rebase_reason")
		return wire.QueueResult{}, fmt.Errorf("%s is merging into %s; try the rebase again after the merge", m.root, target)
	}
	unlock()
	s.rebase.set(m.root, func(p *RebaseProgress) { *p = RebaseProgress{Step: RebaseStepStop} })
	s.guards.GoSettle(func() {
		defer s.rebase.clear(m.root)
		step, marker, err := runRebase(s, m, target)
		if err != nil {
			failRebase(s, m, step, err)
			return
		}
		finishRebase(s, m, marker)
	})
	return wire.QueueResult{}, nil
}

// rebaseRun is one rebase's working state.
type rebaseRun struct {
	s       *Merger
	m       mergeEpicRef
	target  string
	wtDir   string
	feature string
	lockDir string
	marker  rlmerge.RebaseMarker
	tickets []deps.TicketBranch
}

func (r *rebaseRun) step(name string) {
	r.s.rebase.set(r.m.root, func(p *RebaseProgress) { p.Step = name })
	_ = RebaseStep(r.m.dir, r.m.root.Epic, name)
}

// runRebase runs the steps in order and names the one that failed. The merge
// lock is held from the stop step to the end. The marker it returns is the
// one the lock held, for the push that follows.
func runRebase(s *Merger, m mergeEpicRef, target string) (step string, marker rlmerge.RebaseMarker, err error) {
	epic := m.root.Epic
	wtDir := s.projects.WorktreeDir(m.root.Project)
	r := &rebaseRun{s: s, m: m, target: target, wtDir: wtDir, feature: filepath.Join(wtDir, epic)}
	if r.lockDir, err = s.projects.MergeLockDir(m.epic.Path); err != nil {
		return RebaseStepStop, marker, err
	}
	_ = RebaseStarted(m.dir, epic)
	r.step(RebaseStepStop)
	if err := r.stopAndSave(); err != nil {
		return RebaseStepStop, marker, err
	}
	defer func() {
		_ = rlmerge.ReleaseMergeLock(r.lockDir)
		_ = rlmerge.ClearRebaseMarker(r.lockDir)
	}()
	if err := r.rebaseFeature(); err != nil {
		rebaserestore.Branches(s.log, m.dir, wtDir, epic, m.repo, r.marker)
		return RebaseStepFeature, marker, err
	}
	r.step(RebaseStepTickets)
	if err := r.rebaseTickets(); err != nil {
		rebaserestore.Branches(s.log, m.dir, wtDir, epic, m.repo, r.marker)
		return RebaseStepTickets, marker, err
	}
	r.step(RebaseStepResume)
	return "", r.marker, nil
}

// stopAndSave stops the epic's runs, saves the ticket edits, waits for the
// merge lock, saves the feature edits and writes the marker.
func (r *rebaseRun) stopAndSave() error {
	root := r.m.root.String()
	stopped := 0
	for _, t := range r.s.registry.List() {
		// A settling run is mid-merge; the lock wait below waits for that merge.
		if t.Root != root || t.Settling || r.s.rebase.hooks.StopRun == nil {
			continue
		}
		if err := r.s.rebase.hooks.StopRun(t); err != nil {
			return fmt.Errorf("stopping %s: %w", t.Address, err)
		}
		stopped++
	}
	_ = RebaseStep(r.m.dir, r.m.root.Epic, rebasepanel.AgentsStopped+strconv.Itoa(stopped))
	if err := r.collectTickets(); err != nil {
		return err
	}
	var moving []string
	for _, t := range r.tickets {
		if t.Dir == "" {
			continue
		}
		// A finished ticket waits to merge and never moves: no WIP commit.
		if !t.Waiting {
			if err := runs.WipTicketBranch(t.Dir); err != nil {
				return fmt.Errorf("saving the edits of ticket %s: %w", t.ID, err)
			}
			moving = append(moving, t.ID)
		}
		tip, err := git.RevParse(t.Dir, "HEAD")
		if err != nil {
			return err
		}
		r.marker.TicketTips[t.ID] = tip
	}
	// Set before the wait, so the stopped tickets read so while it lasts.
	r.s.rebase.set(r.m.root, func(p *RebaseProgress) { p.Branches, p.TicketsTotal = moving, len(moving) })
	wait := r.s.rebase.hooks.LockWait
	wait.OnWait = func(waiting bool) {
		r.s.rebase.set(r.m.root, func(p *RebaseProgress) { p.WaitingForMerge = waiting })
	}
	if err := rlmerge.AcquireForRebase(r.lockDir, r.m.root.Epic, wait); err != nil {
		return err
	}
	if err := r.saveFeature(); err != nil {
		_ = rlmerge.ReleaseMergeLock(r.lockDir)
		return err
	}
	if err := rlmerge.WriteRebaseMarker(r.lockDir, r.marker); err != nil {
		_ = rlmerge.ReleaseMergeLock(r.lockDir)
		return err
	}
	for i := range r.tickets {
		r.tickets[i].Tip = r.marker.TicketTips[r.tickets[i].ID]
	}
	return nil
}

func (r *rebaseRun) saveFeature() error {
	epic := r.m.root.Epic
	before, err := git.RevParse(r.feature, "HEAD")
	if err != nil {
		return err
	}
	if err := runs.WipFeatureBranch(r.feature, true); err != nil {
		return fmt.Errorf("saving the feature edits: %w", err)
	}
	after, err := git.RevParse(r.feature, "HEAD")
	if err != nil {
		return err
	}
	r.marker.Epic, r.marker.FeatureTipBefore, r.marker.FeatureTipAfter = epic, before, after
	if tip, err := git.RemoteBranchTip(r.m.repo, "origin", epic); err == nil {
		r.marker.RemoteTip = tip
	}
	return nil
}

// collectTickets lists the epic's ticket branches that exist, with the ticket
// each is cut from.
func (r *rebaseRun) collectTickets() error {
	r.marker.TicketTips = map[string]string{}
	var err error
	r.tickets, err = rebaselist.Branches(r.m.listSource(r.wtDir))
	return err
}

func (m mergeEpicRef) listSource(wtDir string) rebaselist.Source {
	return rebaselist.Source{Root: m.root, Repo: m.repo, WorktreeDir: wtDir, Epics: m.epics, Epic: m.epic}
}

func (r *rebaseRun) rebaseFeature() error {
	r.step(RebaseStepFeature)
	oldBase, err := git.MergeBase(r.feature, r.marker.FeatureTipBefore, r.target)
	if err != nil {
		return fmt.Errorf("finding the old base: %w", err)
	}
	return deps.RebaseFeatureBranch(deps.FeatureRebase{
		Dir: r.feature, OldBase: oldBase, Trunk: r.target,
		Resolve: r.agent(func() error { return r.resolve(r.feature, "") }, RebaseStepFeature, r.feature),
	})
}

// resolve runs the conflict agent in dir: the feature agent when id is empty,
// else the agent of ticket id.
func (r *rebaseRun) resolve(dir, id string) error {
	hooks := r.s.rebase.hooks
	switch {
	case id == "" && hooks.ResolveFeature != nil:
		return hooks.ResolveFeature(dir)
	case id != "" && hooks.ResolveTicket != nil:
		return hooks.ResolveTicket(dir, id)
	}
	return r.runConflictAgent(dir)
}

// runConflictAgent is the production conflict agent: the epic's lowest ticket
// names the harness, model and ticket the agent reports against.
func (r *rebaseRun) runConflictAgent(dir string) error {
	if len(r.m.epic.Tickets) == 0 {
		return errors.New("the epic has no ticket to run a conflict agent for")
	}
	root := r.m.root
	t := lowestTicket(r.m.epic)
	addr := tickets.Address{Project: root.Project, Epic: root.Epic, ID: t.Identifier}
	kind := r.s.harness.ResolveTicket(addr, t).Harness
	model, effort := r.s.projects.RunAgentConfig(root.Project, kind, runs.Run{})
	cfg := r.s.projects.AgentsConfig(root.Project)
	one := ralphloop.OneIteration{
		WritableDirectories: cfg.WritableDirectories, CodexPassEnv: cfg.CodexPassEnvOn(),
		RepoDir: r.m.repo, Epic: root.Epic, ScratchDir: r.m.dir, Agent: kind, Ticket: t,
		Model: model, Effort: effort, Sink: r.s.writer.FinishSink(addr, t.Path),
		ContextCap: new(supervise.ContextCapState),
	}
	d := r.s.projects.DepsWith(r.s.harness.LaunchRunner(root.Project, kind), addr)
	return ralphloop.ResolveRebaseConflict(d, one, dir)
}

// agent wraps a conflict resolver with the sub-line and the run-log events.
func (r *rebaseRun) agent(do func() error, step, dir string) func() error {
	return func() error {
		files := strings.Join(git.ConflictedFiles(dir), ", ")
		r.s.rebase.set(r.m.root, func(p *RebaseProgress) { p.ConflictAgent = files })
		_ = RebaseConflictStarted(r.m.dir, r.m.root.Epic, step, files)
		err := do()
		outcome := "fixed"
		// An agent can end cleanly and still leave the conflict.
		if err != nil || len(git.ConflictedFiles(dir)) > 0 {
			outcome = "failed"
		}
		_ = RebaseConflictEnded(r.m.dir, r.m.root.Epic, step, files, outcome)
		r.s.rebase.set(r.m.root, func(p *RebaseProgress) { p.ConflictAgent = "" })
		return err
	}
}

func (r *rebaseRun) rebaseTickets() error {
	newTip, err := git.RevParse(r.feature, "HEAD")
	if err != nil {
		return err
	}
	addr := func(id string) tickets.Address {
		return tickets.Address{Project: r.m.root.Project, Epic: r.m.root.Epic, ID: id}
	}
	moved := func(id string) {
		r.s.rebase.set(r.m.root, func(p *RebaseProgress) {
			p.TicketsDone++
			p.Rebased = append(p.Rebased, id)
		})
		_ = appendRebase(r.m.dir, r.m.root.Epic, events.RebaseStep, id, RebaseStepTickets, "")
	}
	// A failure here never fails the rebase: the straggler keeps its old base.
	err = deps.RebaseTicketBranches(deps.TicketRebase{
		FeatureOld: r.marker.FeatureTipBefore, FeatureNew: newTip, Tickets: r.tickets,
		Resolve: func(t deps.TicketBranch) error {
			return r.agent(func() error { return r.resolve(t.Dir, t.ID) }, RebaseStepTickets, t.Dir)()
		},
		Starting: func(t deps.TicketBranch) {
			r.s.rebase.set(r.m.root, func(p *RebaseProgress) { p.CurrentTicket = t.ID })
		},
		AlreadyRebased: func(t deps.TicketBranch) { moved(t.ID) },
		Rebased: func(t deps.TicketBranch, newBase string) error {
			tip, err := git.RevParse(t.Dir, "HEAD")
			if err != nil {
				return err
			}
			moved(t.ID)
			return rebasenote.Write(r.m.dir, addr(t.ID), t.Dir, newBase, t.Tip, tip)
		},
		Straggler: func(t deps.TicketBranch, cause error) error {
			r.s.rebase.set(r.m.root, func(p *RebaseProgress) { p.TicketsDone++ })
			reason := ""
			if cause != nil {
				reason = cause.Error()
			}
			_ = RebaseTicketOldBase(r.m.dir, r.m.root.Epic, t.ID, reason)
			return rebasenote.WriteOldBase(r.m.dir, addr(t.ID))
		},
	})
	if err != nil {
		r.s.log.Warn("rebasing ticket branches", "epic", r.m.root, "err", err)
	}
	return nil
}

// finishRebase flags the push when the remote branch existed at the lock,
// clears the epic's rebase fields, logs the end, then pushes.
func finishRebase(s *Merger, m mergeEpicRef, marker rlmerge.RebaseMarker) {
	pushing := marker.RemoteTip != ""
	if pushing {
		if err := epicstamp.OverwriteEpicFields(m.epic.Path, map[string]any{"rebase_push": "pending"}); err != nil {
			s.log.Warn("flagging the push", "epic", m.root, "err", err)
		}
	}
	if err := epicstamp.ClearEpicFields(m.epic.Path, "rebase_state", "rebase_reason"); err != nil {
		s.log.Warn("clearing the rebase state", "epic", m.root, "err", err)
	}
	_ = RebaseFinished(m.dir, m.root.Epic)
	if pushing {
		pushRebased(s, m, marker)
	}
}

// pushRebased force-pushes the rebased epic branch with a lease on the remote
// tip read when the lock was taken. A remote that moved past the old feature
// tip, or a refused push, marks rebase_push refused and notifies; the epic
// keeps running.
func pushRebased(s *Merger, m mergeEpicRef, marker rlmerge.RebaseMarker) {
	epic := m.root.Epic
	refuse := func(reason string) { refusePush(s, m, reason) }
	// The remote object may be missing here: that is someone else's commit.
	if ok, err := git.IsAncestor(m.repo, marker.RemoteTip, marker.FeatureTipAfter); err != nil || !ok {
		refuse("the remote branch moved past the rebased tip")
		return
	}
	if err := git.PushBranchForceWithLeaseAt(m.repo, "origin", epic, marker.RemoteTip); err != nil {
		refuse(err.Error())
		return
	}
	if err := epicstamp.ClearEpicFields(m.epic.Path, "rebase_push"); err != nil {
		s.log.Warn("clearing the push flag", "epic", m.root, "err", err)
	}
}

// failRebase leaves the epic paused as a failed rebase, with the step and the
// files in the reason.
func failRebase(s *Merger, m mergeEpicRef, step string, cause error) {
	reason := fmt.Sprintf("%s (step %s: %v)", tickets.RebaseReasonFailed, step, cause)
	fields := map[string]any{"rebase_state": tickets.RebaseStateFailed, "rebase_reason": reason}
	if err := epicstamp.OverwriteEpicFields(m.epic.Path, fields); err != nil {
		s.log.Warn("marking the rebase failed", "epic", m.root, "err", err)
	}
	_ = RebaseFailed(m.dir, m.root.Epic, step, cause.Error())
	s.chat.RebaseFailed(m.root.Project, s.projects.ChatOverride(m.root.Project), m.root.Epic, fmt.Sprintf("step %s: %v", step, cause))
}
