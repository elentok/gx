package server

import (
	"errors"
	"path/filepath"
	"time"

	"github.com/elentok/gx/git"
	rlmerge "github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/server/epics"
	"github.com/elentok/gx/server/epics/ticketdetail"
	"github.com/elentok/gx/server/findtext"
	"github.com/elentok/gx/server/followuplist"
	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/server/merge/rebaseoffer"
	"github.com/elentok/gx/server/merge/rebasepanel"
	"github.com/elentok/gx/server/prflow"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/sched/rebasenote"
	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/wire"
	wirelist "github.com/elentok/gx/server/wire/followuplist"
	"github.com/elentok/gx/server/wire/rebaseprogress"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketgit"
)

// epicDiffRefs answers epics.DiffRefs with the merger's ref derivation, the
// one the Epic range stamp uses, and one rev-list count per call.
type epicDiffRefs struct{ s *Server }

func (d epicDiffRefs) EpicBranchAhead(project string, epics []tickets.Epic, e tickets.Epic) (string, int, error) {
	repo := ticketgit.ProjectRepoRoot(d.s.cfg.TicketStore, project)
	if repo == "" {
		return "", 0, errors.New("project has no repo")
	}
	_, base, _, err := d.s.merger.EpicRefs(project, epics, e.Name, repo)
	if err != nil {
		return "", 0, err
	}
	// A stacked branch still holds the squashed epic's old commits, which any
	// derived or explicit base would list as this epic's own.
	point, err := rlmerge.ProjectStartingPoint(filepath.Dir(e.Path), repo, e.Branch(), &e)
	if err != nil {
		return "", 0, err
	}
	if point != "" {
		base = point
	}
	ahead, err := git.CommitsAhead(repo, base, e.Branch())
	return base, ahead, err
}

// followUpLister reads the Follow-ups page; the card list counts from the same one.
func followUpLister(s *Server) *followuplist.Lister {
	return &followuplist.Lister{ProjectCache: s.idx.ProjectCache(), Projects: s.projects, Judges: s.judges.FollowUps, Log: s.log,
		WaitingOn: func(sources []string) []string { return judges.WaitingOn(s.projects, s.idx.Loaded(), sources) },
		EpicLimit: func(project string) int { return s.projects.FixBatchConfig(project).MaxEpicTickets },
		Pace:      s.explain.JudgePacer}
}

// followUpsLate binds the lister late, as epicsDeps does for the other members.
type followUpsLate struct{ s *Server }

func (f followUpsLate) Open() (wirelist.FollowUpList, error) {
	return followUpLister(f.s).Open()
}

// textSearcher reads Find text; its open follow-ups are the Follow-ups page's.
func textSearcher(s *Server) *findtext.Searcher {
	return &findtext.Searcher{Loaded: s.idx.Loaded, ProjectName: s.idx.ProjectCache().Name, FollowUps: followUpsLate{s},
		ChatDrafts: s.chatDrafts.Store(), DesignDrafts: s.designs.Drafts.Store(),
		Sessions: s.sessions, Place: s.workspaces.Place, Conv: s.sessions.Conv, Env: s.cfg.Env,
		Cache: &s.findTextCache, Log: s.log}
}

// epicsDeps wires the epic read models to the root. The helpers that stay up
// are bound late, so a test that swaps a Server member is still seen.
func epicsDeps(s *Server) epics.Deps {
	progress := func(root queue.RootRef) (rebaseprogress.RebaseProgress, bool) {
		return s.rebaser.ProgressOf(root)
	}
	oldBase := func(root queue.RootRef, e tickets.Epic) []string {
		return rebasenote.OldBaseTickets(s.projects.Dir, root.Project, e)
	}
	return epics.Deps{
		Log:         s.log,
		TicketStore: s.cfg.TicketStore,
		Seq:         s.events.CurrentSeq,
		Rescan:      s.idx.Rescan,

		ProjectCache: s.idx.ProjectCache(),
		Harness:      s.harness,
		Projects:     s.projects,
		Settings:     &s.settings,
		Runs:         s.registry,
		Queue:        s.queue,
		Pauses:       &s.pauseHold,
		Sessions:     s.sessions,
		FollowUps:    followUpsLate{s},
		Diff:         epicDiffRefs{s},

		Workspaces: s.workspaces,
		Seen:       epics.OpenSeen(s.cfg.StateDir),

		CapHeld:     func(root queue.RootRef, e tickets.Epic) (wire.Explanation, bool) { return s.explain.CapHeld(root, e) },
		AutoFFMerge: func(project string, e tickets.Epic) bool { return s.merger.AutoFFMerge(project, e) },
		Delivery:    func(project string) string { return s.merger.Delivery(project) },
		RebasePanel: rebasepanel.For(rebasepanel.Sources{Dir: s.projects.Dir, Live: progress, OldBase: oldBase}),
		RebaseOffer: rebaseoffer.For(rebaseoffer.Sources{Projects: s.projects, Refs: s.merger.EpicRefs, Merging: s.guards.TrunkMerges.Has}),
		RepoOf: func(project string) string {
			_, repo, _ := s.projects.Of(project)
			return repo
		},
		PRView:     s.PR.live,
		PRReason:   s.prReasons.Reason,
		PRActivity: func(root queue.RootRef, e tickets.Epic) []wire.PRActivityEntry { return prflow.List(root.Project, e) },
		PRCIFix: func(e tickets.Epic) (time.Time, int) {
			since, _ := prflow.ResetTime(e.Path)
			perCheck, _ := prWatchHost{s}.CIFixCaps()
			return since, perCheck
		},
		DesignUncharted:  s.designs.Uncharted,
		PromoteState:     s.designs.Promoter.State,
		InitiativeStarts: s.initiativeStarter,
		SubagentRuns: func(id string) ([]chat.SubagentRun, *wire.SessionInFlightTool, error) {
			return s.sessionChat.SubagentRuns(id)
		},
	}
}

// ticketDetailDeps wires the ticket detail to the root, late-bound as in
// epicsDeps.
func ticketDetailDeps(s *Server) ticketdetail.Deps {
	return ticketdetail.Deps{
		Epics:       s.epics,
		Projects:    s.projects,
		Screens:     s.liveReads,
		Settings:    &s.settings,
		Writer:      s.writer,
		Runs:        s.registry,
		History:     s.idx,
		WorktreeDir: s.projects.WorktreeDir,

		CheckWaitingLabel: func(address string) string { return s.explain.CheckWaitingLabel(address) },
		AgentGone:         func(address string) (bool, error) { return s.ops.AgentGone(address) },
		PromptsOnRetry:    func(address string) bool { return s.ops.PromptsOnRetry(address) },
		LiveTask: func(address string) (ticketdetail.BackgroundTask, error) {
			live, stoppable, err := s.ops.LiveTask(address)
			return ticketdetail.BackgroundTask{Live: live, Stoppable: stoppable}, err
		},
		TaskCard:          func(address string) (*wire.BackgroundTaskCard, error) { return s.ops.TaskCard(address) },
		AmbiguousBlockers: func(addr tickets.Address) []string { return s.ops.AmbiguousBlockers(addr) },
		JudgeRetryable:    s.judges.FollowUps.Retryable,
		JudgeFollowUp:     s.judges.FollowUps.FollowUpOf,
	}
}
