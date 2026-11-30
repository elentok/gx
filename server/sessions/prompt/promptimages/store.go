// Package promptimages holds a session's Prompt images and the composer's Draft
// history pick, which restores them.
package promptimages

import (
	"strings"
	"sync"

	"github.com/elentok/gx/server/drafthistory"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/settings"
)

// Store is the Prompt images of the sessions.
type Store struct {
	settings *settings.Holder
	history  *drafthistory.Store
	sessions *sessions.Manager

	// imageMu orders the numbering of a session's Prompt images.
	imageMu sync.Mutex
}

// New builds a Store. It reads no session until GiveSessions.
func New(settings *settings.Holder, history *drafthistory.Store) *Store {
	return &Store{settings: settings, history: history}
}

// GiveSessions sets the Manager the Store reads sessions through.
func (p *Store) GiveSessions(m *sessions.Manager) { p.sessions = m }

// SentEntry is the Sent messages entry of a web send, or false for a session
// that saves none. Only a Design and a plain chat (no flow, ticket or fix-of)
// save (Meta.OffersHistory, which the session info carries to the web UI).
func SentEntry(meta sessions.Meta, text string) (drafthistory.Entry, bool) {
	e := drafthistory.Entry{Text: text, Project: meta.Project}
	switch {
	case meta.IsDesign():
		_, e.Slug, _ = strings.Cut(meta.Ticket, ":")
		e.Composer = drafthistory.ComposerDesign
	case meta.IsPlainChat():
		e.Name, e.Harness, e.Model, e.Effort = meta.Name, meta.Harness, meta.Model, meta.Effort
		e.Composer = drafthistory.ComposerChat
	default:
		return e, false
	}
	return e, true
}
