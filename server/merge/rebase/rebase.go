package rebase

import (
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/ralphloop"
	"github.com/elentok/gx/ralphloop/deps"
	rlmerge "github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/ralphloop/notify"
	"github.com/elentok/gx/ralphloop/supervise"
	harnesschoice "github.com/elentok/gx/server/harness"
	"github.com/elentok/gx/server/merge"
	"github.com/elentok/gx/server/merge/rebaselist"
	"github.com/elentok/gx/server/merge/rebaseoffer"
	"github.com/elentok/gx/server/merge/rebasepanel"
	"github.com/elentok/gx/server/merge/rebaserestore"
	"github.com/elentok/gx/server/merge/rebasestamp"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/sched/rebasenote"
	"github.com/elentok/gx/server/ticketwrite"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/rebaseprogress"
	"github.com/elentok/gx/tickets"
)

// The four steps of a rebase onto main, as the steps panel names them.
const (
	StepStop    = rebasepanel.StepStop
	StepFeature = rebasepanel.StepFeature
	StepTickets = rebasepanel.StepTickets
	StepResume  = rebasepanel.StepResume
)

// Hooks are the parts of a rebase that reach outside the repo: stopping a
// run and the conflict agent.
type Hooks struct {
	StopRun        func(runs.TrackedRun) error
	ResolveFeature func(dir string) error
	ResolveTicket  func(dir, id string) error
	LockWait       rlmerge.RebaseLockWait
}

// Progress is what the steps panel reads while a rebase runs.
type Progress = rebaseprogress.RebaseProgress

// Rebaser rebases an epic onto main. It owns its hooks and the live progress;
// its other dependencies are copied from merge.Deps when it is built.
type Rebaser struct {
	merger   *merge.Merger
	log      *slog.Logger
	projects *projects.Registry
	registry *runs.Registry
	guards   *runs.Guards
	chat     *notify.ServerChat
	writer   *ticketwrite.Writer
	harness  *harnesschoice.Harness

	hooks    Hooks
	mu       sync.Mutex
	progress map[string]Progress
	// changed tells open pages to refetch: progress lives in memory and the run
	// log, and the store watcher sees neither.
	changed func(root queue.RootRef)
}

// New builds the Rebaser over merger, which loads the epic a verb acts on.
func New(d merge.Deps, merger *merge.Merger) *Rebaser {
	return &Rebaser{
		merger: merger, log: d.Log, projects: d.Projects, registry: d.Registry, guards: d.Guards,
		chat: d.Chat, writer: d.Writer, harness: d.Harness,
		hooks:   Hooks{StopRun: d.StopForRebase},
		changed: func(root queue.RootRef) { d.Events.Publish(wire.EventQueueChanged, root.String()) },
	}
}

// SetHooks swaps the rebase's stop and conflict agent. For tests.
func (s *Rebaser) SetHooks(h Hooks) { s.hooks = h }

func (s *Rebaser) set(root queue.RootRef, f func(p *Progress)) {
	if s.changed != nil {
		// Deferred first, so it runs after the unlock: a reader must not block on it.
		defer s.changed(root)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.progress == nil {
		s.progress = map[string]Progress{}
	}
	p := s.progress[root.String()]
	f(&p)
	s.progress[root.String()] = p
}

func (s *Rebaser) clear(root queue.RootRef) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.progress, root.String())
}

// ProgressOf is the live progress of root's rebase; false when none runs.
func (s *Rebaser) ProgressOf(root queue.RootRef) (Progress, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.progress[root.String()]
	return p, ok
}

// OnMain refuses or starts the rebase of an epic onto main. After the
// pre-checks it writes rebase_state: rebasing, checks the trunk guard once and
// runs the four steps on the settle group, so the call returns at once.
func (s *Rebaser) OnMain(req wire.QueueRequest) (wire.QueueResult, error) {
	return s.start(req, false)
}

// TryAgain runs the whole rebase again on an epic whose last rebase
// failed. It takes no second confirm and adds no pause reason.
func (s *Rebaser) TryAgain(req wire.QueueRequest) (wire.QueueResult, error) {
	return s.start(req, true)
}

// ResumeWithout leaves a failed rebase: it clears the rebase fields,
// logs rebase-abandoned and keeps the abandon in the progress record. Every
// branch was restored by the failure, so nothing else changes.
func (s *Rebaser) ResumeWithout(req wire.QueueRequest) (wire.QueueResult, error) {
	m, err := s.merger.LoadEpic(req)
	if err != nil {
		return merge.VerbError(err)
	}
	if res, refused := needFailedRebase(m); refused {
		return res, nil
	}
	if err := rebasestamp.State(m.Epic.Path, "", ""); err != nil {
		return wire.QueueResult{}, err
	}
	s.set(m.Root, func(p *Progress) { *p = Progress{Abandoned: true} })
	_ = Abandoned(m.Dir, m.Root.Epic)
	return wire.QueueResult{}, nil
}

func needFailedRebase(m merge.LoadedEpic) (wire.QueueResult, bool) {
	if !m.Epic.RebaseFailed() {
		return queue.Refusal(wire.ReasonEpicNotOpen, fmt.Sprintf("the rebase of %s has not failed", m.Root)), true
	}
	return wire.QueueResult{}, false
}

// refusal words r for the action.
func refusal(root queue.RootRef, r rebaseoffer.Refusal) wire.QueueResult {
	switch r.Code {
	case rebaseoffer.Merged:
		return queue.Refusal(wire.ReasonAlreadyMerged, root.String()+" is merged already")
	case rebaseoffer.Failed:
		return queue.Refusal(wire.ReasonEpicNotOpen, fmt.Sprintf("the last rebase of %s failed", root))
	case rebaseoffer.NoBranch:
		return queue.Refusal(wire.ReasonBranchMissing, root.String()+" has no feature branch")
	case rebaseoffer.Rebasing:
		return queue.Refusal(wire.ReasonEpicNotOpen, fmt.Sprintf("a rebase of %s is already running", root))
	case rebaseoffer.MergingTrunk:
		return queue.Refusal(wire.ReasonEpicNotOpen, root.String()+" is merging into trunk")
	}
	return queue.Refusal(wire.ReasonEpicNotOpen, fmt.Sprintf("the base epic %s is not merged yet", r.Base))
}

func (s *Rebaser) start(req wire.QueueRequest, again bool) (wire.QueueResult, error) {
	m, err := s.merger.LoadEpic(req)
	if err != nil {
		return merge.VerbError(err)
	}
	if again {
		if res, refused := needFailedRebase(m); refused {
			return res, nil
		}
	}
	// A failed read leaves base "", and a refusal that does not need it wins.
	_, base, target, refsErr := s.merger.EpicRefs(m.Root.Project, m.Epics, m.Root.Epic, m.Repo)
	// Merging stays false: the trunk TryLock below is the action's check.
	if r := rebaseoffer.Check(rebaseoffer.Input{
		Epic: m.Epic, Epics: m.Epics, Base: base,
		BranchExists: git.RefExists(m.Repo, "refs/heads/"+m.Epic.Branch()),
	}, again); r.Code != rebaseoffer.Allowed {
		return refusal(m.Root, r), nil
	}
	if refsErr != nil {
		return wire.QueueResult{}, refsErr
	}
	if err := rebasestamp.State(m.Epic.Path, tickets.RebaseStateRebasing, tickets.RebaseReasonRebasing); err != nil {
		return wire.QueueResult{}, err
	}
	// Taken and dropped at once: an epic merge that started holds it, and the
	// rebase must not wait on it nor hold it.
	unlock, ok := s.guards.Trunks.TryLock(m.Repo, target)
	if !ok {
		_ = rebasestamp.State(m.Epic.Path, "", "")
		return wire.QueueResult{}, fmt.Errorf("%s is merging into %s; try the rebase again after the merge", m.Root, target)
	}
	unlock()
	s.set(m.Root, func(p *Progress) { *p = Progress{Step: StepStop} })
	s.guards.GoSettle(func() {
		defer s.clear(m.Root)
		step, marker, err := s.run(m, target)
		if err != nil {
			s.fail(m, step, err)
			return
		}
		s.finish(m, marker)
	})
	return wire.QueueResult{}, nil
}

// rebaseRun is one rebase's working state.
type rebaseRun struct {
	s       *Rebaser
	m       merge.LoadedEpic
	target  string
	wtDir   string
	feature string
	lockDir string
	marker  rlmerge.RebaseMarker
	tickets []deps.TicketBranch
}

func (r *rebaseRun) step(name string) {
	r.s.set(r.m.Root, func(p *Progress) { p.Step = name })
	_ = Step(r.m.Dir, r.m.Root.Epic, name)
}

// run runs the steps in order and names the one that failed. The merge
// lock is held from the stop step to the end. The marker it returns is the
// one the lock held, for the push that follows.
func (s *Rebaser) run(m merge.LoadedEpic, target string) (step string, marker rlmerge.RebaseMarker, err error) {
	epic := m.Root.Epic
	wtDir := s.projects.WorktreeDir(m.Root.Project)
	r := &rebaseRun{s: s, m: m, target: target, wtDir: wtDir, feature: filepath.Join(wtDir, epic)}
	if r.lockDir, err = s.projects.MergeLockDir(m.Epic.Path); err != nil {
		return StepStop, marker, err
	}
	_ = Started(m.Dir, epic)
	r.step(StepStop)
	// Before any run is stopped, so a failure here changes no ticket branch.
	if err := s.merger.EnsureFeatureWorktree(m.Root.Project, epic, m.Repo); err != nil {
		return StepStop, marker, err
	}
	if err := r.stopAndSave(); err != nil {
		return StepStop, marker, err
	}
	defer func() {
		_ = rlmerge.ReleaseMergeLock(r.lockDir)
		_ = rlmerge.ClearRebaseMarker(r.lockDir)
	}()
	if err := r.rebaseFeature(); err != nil {
		rebaserestore.Branches(s.log, m.Dir, wtDir, epic, m.Repo, r.marker)
		return StepFeature, marker, err
	}
	r.step(StepTickets)
	if err := r.rebaseTickets(); err != nil {
		rebaserestore.Branches(s.log, m.Dir, wtDir, epic, m.Repo, r.marker)
		return StepTickets, marker, err
	}
	r.step(StepResume)
	return "", r.marker, nil
}

// stopAndSave stops the epic's runs, saves the ticket edits, waits for the
// merge lock, saves the feature edits and writes the marker.
func (r *rebaseRun) stopAndSave() error {
	root := r.m.Root.String()
	stopped := 0
	for _, t := range r.s.registry.List() {
		// A settling run is mid-merge; the lock wait below waits for that merge.
		if t.Root != root || t.Settling || r.s.hooks.StopRun == nil {
			continue
		}
		if err := r.s.hooks.StopRun(t); err != nil {
			return fmt.Errorf("stopping %s: %w", t.Address, err)
		}
		stopped++
	}
	_ = Step(r.m.Dir, r.m.Root.Epic, rebasepanel.AgentsStopped+strconv.Itoa(stopped))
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
	r.s.set(r.m.Root, func(p *Progress) { p.Branches, p.TicketsTotal = moving, len(moving) })
	wait := r.s.hooks.LockWait
	wait.OnWait = func(waiting bool) {
		r.s.set(r.m.Root, func(p *Progress) { p.WaitingForMerge = waiting })
	}
	if err := rlmerge.AcquireForRebase(r.lockDir, r.m.Root.Epic, wait); err != nil {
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
	epic := r.m.Root.Epic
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
	if tip, err := git.RemoteBranchTip(r.m.Repo, "origin", epic); err == nil {
		r.marker.RemoteTip = tip
	}
	return nil
}

// collectTickets lists the epic's ticket branches that exist, with the ticket
// each is cut from.
func (r *rebaseRun) collectTickets() error {
	r.marker.TicketTips = map[string]string{}
	var err error
	r.tickets, err = rebaselist.Branches(listSource(r.m, r.wtDir))
	return err
}

func listSource(m merge.LoadedEpic, wtDir string) rebaselist.Source {
	return rebaselist.Source{Root: m.Root, Repo: m.Repo, WorktreeDir: wtDir, Epics: m.Epics, Epic: m.Epic}
}

func (r *rebaseRun) rebaseFeature() error {
	r.step(StepFeature)
	oldBase, err := git.MergeBase(r.feature, r.marker.FeatureTipBefore, r.target)
	if err != nil {
		return fmt.Errorf("finding the old base: %w", err)
	}
	return deps.RebaseFeatureBranch(deps.FeatureRebase{
		Dir: r.feature, OldBase: oldBase, Trunk: r.target,
		Resolve: r.agent(func() error { return r.resolve(r.feature, "") }, StepFeature, r.feature),
	})
}

// resolve runs the conflict agent in dir: the feature agent when id is empty,
// else the agent of ticket id.
func (r *rebaseRun) resolve(dir, id string) error {
	hooks := r.s.hooks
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
	if len(r.m.Epic.Tickets) == 0 {
		return errors.New("the epic has no ticket to run a conflict agent for")
	}
	root := r.m.Root
	t := merge.LowestTicket(r.m.Epic)
	addr := tickets.Address{Project: root.Project, Epic: root.Epic, ID: t.Identifier}
	kind := r.s.harness.ResolveTicket(addr, t).Harness
	model, effort := r.s.projects.RunAgentConfig(root.Project, kind, runs.Run{})
	cfg := r.s.projects.AgentsConfig(root.Project)
	one := ralphloop.OneIteration{
		WritableDirectories: cfg.WritableDirectories, CodexPassEnv: cfg.CodexPassEnvOn(),
		RepoDir: r.m.Repo, Epic: root.Epic, ScratchDir: r.m.Dir, Agent: kind, Ticket: t,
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
		r.s.set(r.m.Root, func(p *Progress) { p.ConflictAgent = files })
		_ = ConflictStarted(r.m.Dir, r.m.Root.Epic, step, files)
		err := do()
		outcome := "fixed"
		// An agent can end cleanly and still leave the conflict.
		if err != nil || len(git.ConflictedFiles(dir)) > 0 {
			outcome = "failed"
		}
		_ = ConflictEnded(r.m.Dir, r.m.Root.Epic, step, files, outcome)
		r.s.set(r.m.Root, func(p *Progress) { p.ConflictAgent = "" })
		return err
	}
}

func (r *rebaseRun) rebaseTickets() error {
	newTip, err := git.RevParse(r.feature, "HEAD")
	if err != nil {
		return err
	}
	addr := func(id string) tickets.Address {
		return tickets.Address{Project: r.m.Root.Project, Epic: r.m.Root.Epic, ID: id}
	}
	moved := func(id string) {
		r.s.set(r.m.Root, func(p *Progress) {
			p.TicketsDone++
			p.Rebased = append(p.Rebased, id)
		})
		_ = appendRebase(r.m.Dir, r.m.Root.Epic, events.RebaseStep, id, StepTickets, "")
	}
	// A failure here never fails the rebase: the straggler keeps its old base.
	err = deps.RebaseTicketBranches(deps.TicketRebase{
		FeatureOld: r.marker.FeatureTipBefore, FeatureNew: newTip, Tickets: r.tickets,
		Resolve: func(t deps.TicketBranch) error {
			return r.agent(func() error { return r.resolve(t.Dir, t.ID) }, StepTickets, t.Dir)()
		},
		Starting: func(t deps.TicketBranch) {
			r.s.set(r.m.Root, func(p *Progress) { p.CurrentTicket = t.ID })
		},
		AlreadyRebased: func(t deps.TicketBranch) { moved(t.ID) },
		Rebased: func(t deps.TicketBranch, newBase string) error {
			tip, err := git.RevParse(t.Dir, "HEAD")
			if err != nil {
				return err
			}
			moved(t.ID)
			return rebasenote.Write(r.m.Dir, addr(t.ID), t.Dir, newBase, t.Tip, tip)
		},
		Straggler: func(t deps.TicketBranch, cause error) error {
			r.s.set(r.m.Root, func(p *Progress) { p.TicketsDone++ })
			reason := ""
			if cause != nil {
				reason = cause.Error()
			}
			_ = TicketOldBase(r.m.Dir, r.m.Root.Epic, t.ID, reason)
			return rebasenote.WriteOldBase(r.m.Dir, addr(t.ID))
		},
	})
	if err != nil {
		r.s.log.Warn("rebasing ticket branches", "epic", r.m.Root, "err", err)
	}
	return nil
}

// finish flags the push when the remote branch existed at the lock,
// clears the epic's rebase fields, logs the end, then pushes.
func (s *Rebaser) finish(m merge.LoadedEpic, marker rlmerge.RebaseMarker) {
	pushing := marker.RemoteTip != ""
	if pushing {
		if err := rebasestamp.Push(m.Epic.Path, tickets.RebasePushPending); err != nil {
			s.log.Warn("flagging the push", "epic", m.Root, "err", err)
		}
	}
	if err := rebasestamp.State(m.Epic.Path, "", ""); err != nil {
		s.log.Warn("clearing the rebase state", "epic", m.Root, "err", err)
	}
	_ = Finished(m.Dir, m.Root.Epic)
	if pushing {
		s.pushRebased(m, marker)
	}
}

// pushRebased force-pushes the rebased epic branch with a lease on the remote
// tip read when the lock was taken. A remote that moved past the old feature
// tip, or a refused push, marks rebase_push refused and notifies; the epic
// keeps running.
func (s *Rebaser) pushRebased(m merge.LoadedEpic, marker rlmerge.RebaseMarker) {
	epic := m.Root.Epic
	refuse := func(reason string) { s.refusePush(m, reason) }
	// The remote object may be missing here: that is someone else's commit.
	if ok, err := git.IsAncestor(m.Repo, marker.RemoteTip, marker.FeatureTipAfter); err != nil || !ok {
		refuse("the remote branch moved past the rebased tip")
		return
	}
	if err := git.PushBranchForceWithLeaseAt(m.Repo, "origin", epic, marker.RemoteTip); err != nil {
		refuse(err.Error())
		return
	}
	if err := rebasestamp.Push(m.Epic.Path, ""); err != nil {
		s.log.Warn("clearing the push flag", "epic", m.Root, "err", err)
	}
}

// fail leaves the epic paused as a failed rebase, with the step and the
// files in the reason.
func (s *Rebaser) fail(m merge.LoadedEpic, step string, cause error) {
	reason := fmt.Sprintf("%s (step %s: %v)", tickets.RebaseReasonFailed, step, cause)
	if err := rebasestamp.State(m.Epic.Path, tickets.RebaseStateFailed, reason); err != nil {
		s.log.Warn("marking the rebase failed", "epic", m.Root, "err", err)
	}
	_ = Failed(m.Dir, m.Root.Epic, step, cause.Error())
	s.chat.RebaseFailed(m.Root.Project, s.projects.ChatOverride(m.Root.Project), m.Root.Epic, fmt.Sprintf("step %s: %v", step, cause))
}
