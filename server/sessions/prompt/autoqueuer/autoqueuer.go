// Package autoqueuer queues a Design's Slices for its Design session: the
// switch, the countdown and the readiness rules.
package autoqueuer

import (
	"log/slog"
	"time"

	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/sessions/prompt/countdown"
)

// Deps is what an AutoQueuer is built from.
type Deps struct {
	Log      *slog.Logger
	Events   *broker.Broker
	Projects *projects.Registry
	// Held reports whether a Design (its `project:epic` key) is held. Nil is none.
	Held func(key string) bool
	// Queue is the Queue the Slices are queued through. Nil is none.
	Queue EpicQueue
	// Delay is the countdown before the Slices queue; a negative value turns
	// auto-queue off.
	Delay time.Duration
}

// AutoQueuer holds the auto-queue countdowns of the sessions.
type AutoQueuer struct {
	log      *slog.Logger
	events   *broker.Broker
	projects *projects.Registry
	held     func(key string) bool
	queue    EpicQueue
	delay    time.Duration
	// sessions is handed over by GiveSessions: the Manager is built later.
	sessions *sessions.Manager

	countdowns countdown.Set
}

// New builds an AutoQueuer from d.
func New(d Deps) *AutoQueuer {
	return &AutoQueuer{log: d.Log, events: d.Events, projects: d.Projects, held: d.Held, queue: d.Queue, delay: d.Delay}
}

// GiveSessions sets the Manager the sessions are read and written through.
func (q *AutoQueuer) GiveSessions(m *sessions.Manager) { q.sessions = m }
