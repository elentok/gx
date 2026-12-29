// Package linkwt links a plain chat to a worktree of its project, which the
// chat's Worktree diff then shows.
package linkwt

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/sessions/sessionroute"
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
		Handler: sessionroute.Decode(func(r wire.SessionLinkWorktreeRequest) (wire.SessionResult, error) { return get().Link(r) }),
	}}
}

// Link sets or clears a plain chat's linked worktree. A new link replaces the
// old one. The path must be a worktree of the chat's project: the root of a
// checkout that shares the project repo's object store (the start folder
// qualifies when it is one).
func (l *Linker) Link(req wire.SessionLinkWorktreeRequest) (wire.SessionResult, error) {
	if req.Clear && req.Path != "" {
		return sessions.Refusal(wire.ReasonSessionBadRequest, "give a path or clear, not both"), nil
	}
	if res, refused := sessionroute.RefuseQueue(req.ID); refused {
		return res, nil
	}
	l.Sessions.Watches.MetaMu.Lock()
	defer l.Sessions.Watches.MetaMu.Unlock()
	dir, meta, res, err := l.Sessions.SessionDir(req.ID)
	if res.Refused || err != nil {
		return res, err
	}
	if res, refused := sessionroute.RefuseNotPlain(req.ID, meta); refused {
		return res, nil
	}
	path := ""
	if !req.Clear {
		path = filepath.Clean(req.Path)
		repo := ticketgit.ProjectRepoRoot(l.Store, meta.Project)
		if !filepath.IsAbs(path) || repo == "" || !git.SameRepo(repo, path) || !isCheckoutRoot(path) {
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

// isCheckoutRoot compares files rather than strings, so a symlinked parent or a
// different path case still counts.
func isCheckoutRoot(path string) bool {
	top, err := git.Toplevel(path)
	if err != nil {
		return false
	}
	topInfo, topErr := os.Stat(top)
	info, err := os.Stat(path)
	return topErr == nil && err == nil && os.SameFile(topInfo, info)
}
