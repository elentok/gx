package designs

import (
	"log/slog"
	"sync"
	"sync/atomic"

	"github.com/elentok/gx/ralphloop/notify"
	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/drafthistory"
	"github.com/elentok/gx/server/index"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
	"golang.org/x/sync/singleflight"
)

// Deps is everything the design code copies when it is built. A field the root
// swaps later is not seen.
type Deps struct {
	Log              *slog.Logger
	TicketStore      string
	ConversationsDir string
	// StateDir holds the New Design drafts.
	StateDir string
	// History is the Draft history store, shared with the other draft kinds.
	History  *drafthistory.Store
	Idx      *index.Index
	Projects *projects.Registry
	Events   *broker.Broker
	Guards   *runs.Guards
	// Chat sends the Ready message; WebURL is the web listener's base URL, "" when off.
	Chat   *notify.ServerChat
	WebURL func() string
	// Workspaces places a promoted Design in its chat's workspace; nil skips it.
	Workspaces Workspaces
	// OnBranch is called when a map's design step moves to Branch inside a
	// running server; nil skips it.
	OnBranch func(project, epic string)
	// StartInitiative starts the session of a promoted Design's Initiative; a
	// refused result is a failed start. nil skips it.
	StartInitiative func(project, slug string) wire.SessionResult
	// ForkHookDir is the test-hook dir (see chatdrafts.HookArmed); empty turns the hooks off.
	ForkHookDir string
	// ResumeEnded turns on the resume in DesignEnded.
	ResumeEnded bool
	// StampStats turns the saving of design numbers on.
	StampStats bool
	// Home holds the Claude transcripts those numbers are measured from.
	Home string
}

// Workspaces is the slice of the workspace store a promoted Design uses.
type Workspaces interface {
	Workspace(key string) string
	// WorkspaceOfSession resolves a chat or a Design/Queue/Fix session id.
	WorkspaceOfSession(id string) string
	SetMember(key, workspace string) error
	Remove(key string) error
}

// Designs opens, cleans up and deletes the Design sessions of map epics.
type Designs struct {
	log              *slog.Logger
	ticketStore      string
	conversationsDir string
	// Drafts owns the New Design drafts; opening a new Design drops its draft.
	Drafts     *Drafts
	idx        *index.Index
	projects   *projects.Registry
	events     *broker.Broker
	guards     *runs.Guards
	chat       *notify.ServerChat
	webURL     func() string
	workspaces Workspaces
	onBranch   func(project, epic string)
	// startInitiative is Deps.StartInitiative.
	startInitiative func(project, slug string) wire.SessionResult
	resumeEnded     bool
	// stats saves the Designs' numbers.
	stats *StatsStamper
	// seeded: the Ready seed mark has been settled this run.
	seeded atomic.Bool
	// sessions comes later than Designs: the Manager calls CleanupDesign back,
	// so it is built after Designs and handed over by GiveSessions.
	sessions *sessions.Manager

	// designOpens maps an epic address to the *sync.Mutex serializing designs open.
	designOpens sync.Map
	// promotes maps an epic address to its promoteMark.
	promotes sync.Map
	// promoteRetries joins the retries of one epic address.
	promoteRetries singleflight.Group
	// designCleanups serializes, per epic address, the removals of a design
	// worktree and branch. Session exit and rescan both clean up: run together,
	// both pass the checks, both git removals can fail, and no later trigger
	// fires. Not designOpens, which an open holds when it calls CleanupDesign.
	designCleanups keyLocks
	// designSteps maps an epic address to its design step at the last rescan.
	designSteps sync.Map
}

// New builds Designs from d.
func New(d Deps) *Designs {
	return &Designs{
		log: d.Log, ticketStore: d.TicketStore, conversationsDir: d.ConversationsDir,
		idx: d.Idx, projects: d.Projects, events: d.Events, guards: d.Guards,
		chat: d.Chat, webURL: d.WebURL, workspaces: d.Workspaces,
		onBranch: d.OnBranch, startInitiative: d.StartInitiative, resumeEnded: d.ResumeEnded,
		stats:  newStatsStamper(d),
		Drafts: newDrafts(d),
	}
}

// GiveSessions sets the Manager the design sessions are made and stopped through.
func (s *Designs) GiveSessions(m *sessions.Manager) { s.sessions = m }
