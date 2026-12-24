package epics

import (
	"log/slog"
	"sync"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/server/epics/prstate"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/settings"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/rebaseprogress"
	"github.com/elentok/gx/tickets"
)

// Harness answers which agent session a ticket has and what to call its harness.
type Harness interface {
	LiveSession(addr tickets.Address) (agentrunner.Runner, agentrunner.Session, bool, error)
	AgentOf(addr tickets.Address) agent.AgentKind
	LabelFor(addr tickets.Address, agent string, status string) wire.HarnessLabel
}

// Projects lists a project's epics and names the harness it launches.
type Projects interface {
	Epics(project string) ([]tickets.Epic, error)
	LaunchHarness(project string) string
}

// Settings is the live settings snapshot.
type Settings interface {
	Load() *settings.Settings
}

// Runs knows when a run started and which launch step it is in.
type Runs interface {
	StartedAtOf(address string) (time.Time, bool)
	HolderUnreachableOf(address string) bool
	LaunchStepOf(address string) (label string, position, total int)
	Has(address string) bool
}

// Queue is the ralph-loop queue as the read models see it.
type Queue interface {
	List() []wire.QueueItem
	RootQueued(root queue.RootRef) bool
	Removed(root queue.RootRef) bool
	RemovedRoots() []queue.RootRef
	// Owed lists the tickets owed a relaunch after a restart.
	Owed() []string
	SliceOrderOf(project string) *queue.SliceOrder
}

// Pauses is the recovery-hold state per ticket.
type Pauses interface {
	State(key string) string
}

// Sessions lists the live sessions.
type Sessions interface {
	ListSessions() ([]wire.SessionInfo, error)
}

// Workspaces answers the workspace and hold of a Design or epic key.
type Workspaces interface {
	Workspace(key string) string
	IsHeld(key string) bool
	IsStarred(key string) bool
	// HoldRefusal is why a hold would be refused for the queue, or "".
	HoldRefusal(key string) string
	Listed() []wire.Workspace
}

// Deps is what the epic read models need from the root server. The function
// fields are root helpers that stay up.
type Deps struct {
	Log         *slog.Logger
	TicketStore string
	// Seq is the server's event sequence. Every change a client sees publishes
	// an event, so an unchanged Seq means an unchanged card list. Nil turns the
	// card-list cache off.
	Seq func() uint64
	// ProjectCache serves project dirs and names between store scans.
	ProjectCache *tickets.ProjectCache

	Harness  Harness
	Projects Projects
	Settings Settings
	Runs     Runs
	Queue    Queue
	Pauses   Pauses
	Sessions Sessions
	// FollowUps counts the questions and failures of the Follow-ups card; nil
	// leaves the card without needs.
	FollowUps FollowUps

	// Diff may be nil, which leaves an unmerged epic without View diff.
	Diff DiffRefs

	Workspaces Workspaces

	// Seen keeps the last Needs-you or Merged state a person saw per card. Nil
	// means no card is ever unread.
	Seen *SeenStore

	// CapHeld gives the cap verdict of the epic's next ready ticket, when a cap
	// holds it back.
	CapHeld     func(root queue.RootRef, e tickets.Epic) (wire.Explanation, bool)
	AutoFFMerge func(project string, e tickets.Epic) bool
	// Delivery is the project's delivery ("merge" or "pr"), read live.
	Delivery func(project string) string
	// RebaseProgress is the live progress of root's rebase onto main; false when none runs.
	RebaseProgress func(root queue.RootRef) (rebaseprogress.RebaseProgress, bool)
	// RebasePanel is the steps panel of e's running or last rebase. Nil shows none.
	RebasePanel func(root queue.RootRef, e tickets.Epic) *rebaseprogress.RebasePanel
	// RebaseOffer is the "Rebase on main" action of root's epic e. Nil offers none.
	RebaseOffer func(root queue.RootRef, e tickets.Epic) *rebaseprogress.RebaseOffer
	// OldBaseTickets lists the ids of e's tickets left on the old base by a rebase.
	OldBaseTickets func(root queue.RootRef, e tickets.Epic) []string
	// RepoOf is the project's repo path, "" for none. Nil means no project has
	// a repo, so no Slice has a branch.
	RepoOf func(project string) string
	// PRView is the watcher's live view of the epic's PR; false before the first
	// poll answers. PRReason is why the last open or push could not go on, and
	// PRActivity the epic's PR activity list. All three may be nil.
	PRView     func(root queue.RootRef) (prstate.Live, bool)
	PRReason   func(root queue.RootRef) string
	PRActivity func(root queue.RootRef, e tickets.Epic) []wire.PRActivityEntry
	// PRCIFix is the newest Try again time (ci-fix attempts count from it) and
	// the configured attempts per check. Nil means no reset and the default cap.
	PRCIFix         func(e tickets.Epic) (since time.Time, perCheck int)
	DesignUncharted func(epicAddr string, e tickets.Epic) (bool, error)
	// PromoteState is Promoter.State.
	PromoteState func(epicAddr string) (running bool, session, failure string)
	// InitiativeStarts holds what the Initiative page says about its session.
	InitiativeStarts interface {
		Running(project, slug, step string) (*wire.SessionInfo, error)
		StartError(project, slug, step string) string
	}
	// SubagentRuns is a session's subagent runs and its current call.
	SubagentRuns func(id string) ([]chat.SubagentRun, *wire.SessionInFlightTool, error)
	// Rescan re-reads the ticket store so open pages follow a write. May be nil.
	Rescan func()
}

// Epics serves the epic and ticket read models.
type Epics struct {
	Deps

	// BlockerMu is held by every writer of an epic's blocked_by list. Take it
	// before the queue's claims lock.
	BlockerMu sync.Mutex

	// cards holds the last card list under the event sequence it was built for.
	cards cardCache
}

// New builds the read models over d.
func New(d Deps) *Epics { return &Epics{Deps: d} }
