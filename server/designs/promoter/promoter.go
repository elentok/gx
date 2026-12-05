// Package promoter turns an uncharted Design into an Initiative, and finishes or
// reports the promotes that did not get that far.
package promoter

import (
	"log/slog"
	"sync"

	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/index"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/wire"
	"golang.org/x/sync/singleflight"
)

// Host is what a promote needs from the code that owns the Design sessions.
type Host interface {
	// LockOpen takes the lock that serializes designs open for the map addr.
	LockOpen(addr string) (unlock func())
	// LockStats takes the lock that serializes the stats writes of the map addr.
	LockStats(addr string) (unlock func())
	// RemoveDesign drops the map's design worktree and branch whatever they hold.
	RemoveDesign(project, epic string) error
	// StopSessions stops every live design session of addr, with no resume.
	StopSessions(addr string) (wire.SessionResult, error)
	// StartSession starts the session of a new Initiative; a refused result is a
	// failed start.
	StartSession(project, slug string) wire.SessionResult
	// SessionDesign is the map address of the design session id, "" for any
	// other session.
	SessionDesign(id string) string
}

// Workspaces places a promoted Design in its chat's workspace.
type Workspaces interface {
	Workspace(key string) string
	SetMember(key, workspace string) error
}

// Deps is everything the Promoter copies when it is built.
type Deps struct {
	Log              *slog.Logger
	TicketStore      string
	ConversationsDir string
	Idx              *index.Index
	Projects         *projects.Registry
	Events           *broker.Broker
	// Workspaces may be nil, which skips the placement.
	Workspaces Workspaces
	// HookDir is the test-hook dir (see chatdrafts.HookArmed); empty turns the hooks off.
	HookDir string
	Host    Host
}

// Promoter runs the promotes and remembers how each one ended.
type Promoter struct {
	log              *slog.Logger
	ticketStore      string
	conversationsDir string
	idx              *index.Index
	projects         *projects.Registry
	events           *broker.Broker
	workspaces       Workspaces
	hookDir          string
	host             Host

	// promotes maps an epic address to its promoteMark.
	promotes sync.Map
	// promoteRetries joins the retries of one epic address.
	promoteRetries singleflight.Group
}

// New builds a Promoter from d.
func New(d Deps) *Promoter {
	return &Promoter{
		log: d.Log, ticketStore: d.TicketStore, conversationsDir: d.ConversationsDir,
		idx: d.Idx, projects: d.Projects, events: d.Events,
		workspaces: d.Workspaces, hookDir: d.HookDir, host: d.Host,
	}
}
