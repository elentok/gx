// Package linkwt links a plain chat to a worktree of its project, which the
// chat's Worktree diff then shows.
package linkwt

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets/ticketgit"
)

// Linker serves POST /v1/sessions/link-worktree.
type Linker struct {
	Sessions *sessions.Manager
	// Store is the ticket store, where the project's repo is registered.
	Store string
	// Changed announces that a session changed.
	Changed func(id string)
}

// Routes lists the link route. The getter is called per request.
func Routes(get func() *Linker) []wire.Route {
	return []wire.Route{{
		Pattern: "POST /v1/sessions/link-worktree",
		Handler: func(w http.ResponseWriter, r *http.Request) {
			var req wire.SessionLinkWorktreeRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			res, err := get().Link(req)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			wire.WriteJSON(w, res)
		},
	}}
}

// Link sets or clears a plain chat's linked worktree. A new link replaces the
// old one. The path must be a worktree of the chat's project: a checkout that
// shares the project repo's object store (the start folder qualifies).
func (l *Linker) Link(req wire.SessionLinkWorktreeRequest) (wire.SessionResult, error) {
	if strings.HasPrefix(req.ID, queue.AgentIDPrefix) {
		return sessions.Refusal(wire.ReasonSessionQueue, fmt.Sprintf("session %s is a Queue agent", req.ID)), nil
	}
	l.Sessions.Watches.MetaMu.Lock()
	defer l.Sessions.Watches.MetaMu.Unlock()
	dir, meta, res, err := l.Sessions.SessionDir(req.ID)
	if res.Refused || err != nil {
		return res, err
	}
	if !meta.IsPlainChat() {
		return sessions.Refusal(wire.ReasonSessionNotPlain, fmt.Sprintf("session %s is not a plain chat", req.ID)), nil
	}
	path := ""
	if !req.Clear {
		path = filepath.Clean(req.Path)
		repo := ticketgit.ProjectRepoRoot(l.Store, meta.Project)
		if !filepath.IsAbs(path) || repo == "" || !git.SameRepo(repo, path) {
			return sessions.Refusal(wire.ReasonSessionNotWorktree, fmt.Sprintf("%s is not a worktree of project %s", req.Path, meta.Project)), nil
		}
	}
	if meta.LinkedWorktree != path {
		meta.LinkedWorktree = path
		if err := sessions.WriteMeta(dir, meta); err != nil {
			return wire.SessionResult{}, err
		}
		l.Changed(meta.ID)
	}
	info := meta.Info()
	return wire.SessionResult{Session: &info}, nil
}
