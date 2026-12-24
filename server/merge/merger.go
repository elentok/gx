package merge

import (
	"log/slog"
	"slices"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/ralphloop/notify"
	"github.com/elentok/gx/server/broker"
	harnesschoice "github.com/elentok/gx/server/harness"
	"github.com/elentok/gx/server/index"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/settings"
	"github.com/elentok/gx/server/ticketwrite"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
)

// Merger is the server's epic merge code: the merge verb, the root's merge
// decision and its outcome, the merge ticket fork and the crash recovery. Its
// dependencies are fields copied from Deps when it is built, so a root
// field swapped later is not seen; the rest of the root comes in through host.
type Merger struct {
	host     Host
	log      *slog.Logger
	cfg      Dirs
	idx      *index.Index
	projects *projects.Registry
	queue    *queue.Queue
	oneOffs  *queue.OneOffs
	events   *broker.Broker
	writer   *ticketwrite.Writer
	chat     *notify.ServerChat
	registry *runs.Registry
	guards   *runs.Guards
	settings *settings.Holder
	rec      *Reconciler
	landing  *Landing
	harness  *harnesschoice.Harness

	savedLoginHold func(tickets.Address) bool

	rebase rebaseState

	mergeTargets mergeTargetCache
	projectRepos projectRepoCache
	mergeInto    func(git.Repo, []git.Worktree, string, string) (history.MergeOutcome, error) // swapped in tests
}

// NewMerger builds a Merger from d; New wires it to the other two.
func NewMerger(d Deps, rec *Reconciler, landing *Landing) *Merger {
	return &Merger{
		host: d.Host, log: d.Log, cfg: d.Dirs, idx: d.Idx, projects: d.Projects, queue: d.Queue,
		oneOffs: d.OneOffs, events: d.Events, writer: d.Writer, chat: d.Chat, registry: d.Registry,
		guards: d.Guards, settings: d.Settings, rec: rec, landing: landing, harness: d.Harness,
		mergeInto: history.MergeBranchInto, savedLoginHold: d.SavedLoginHold,
		rebase: rebaseState{
			hooks:   RebaseHooks{StopRun: d.StopForRebase},
			changed: func(root queue.RootRef) { d.Events.Publish(wire.EventQueueChanged, root.String()) },
		},
	}
}

// AutoFFMerge reports whether e merges by itself: its own auto_merge, else the
// project's auto-ff-merge, read live. An unreadable project file means off:
// never merge on a guess. A `pr` project never auto-merges, whatever either says.
func (s *Merger) AutoFFMerge(project string, e tickets.Epic) bool {
	dir, err := s.projects.Dir(project)
	if err != nil {
		return false
	}
	pf, err := config.ReadProjectFile(dir)
	if err != nil || pf.DeliveryIsPR() {
		return false
	}
	if e.AutoMerge != nil {
		return *e.AutoMerge
	}
	return pf.AutoFFMergeEnabled()
}

// Delivery is the project's delivery, from project.json as of the last store
// scan: "pr" or, for
// anything else including an unreadable file, "merge".
func (s *Merger) Delivery(project string) string {
	dir, err := s.projects.Dir(project)
	if err != nil {
		return "merge"
	}
	if pf, _ := s.projects.ProjectFile(dir); pf.DeliveryIsPR() {
		return config.DeliveryPR
	}
	return "merge"
}

// EpicRefs is rootRefs for epic's Root ticket, the one ticket every caller
// that means "the epic's refs" agrees on, so they all lock the same key. A
// non-root ticket's base: never moves where the epic starts or merges.
func (s *Merger) EpicRefs(project string, epics []tickets.Epic, epic, repo string) (root tickets.Ticket, base, target string, err error) {
	if i := slices.IndexFunc(epics, func(e tickets.Epic) bool { return e.Name == epic }); i >= 0 && len(epics[i].Tickets) > 0 {
		root = lowestTicket(epics[i])
	}
	base, target, err = s.host.RootRefs(project, epics, epic, root, repo)
	return root, base, target, err
}
