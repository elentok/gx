// Package draftworktree makes and removes the new worktree of a chat draft Start.
package draftworktree

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets/ticketgit"
)

// Handler is `gx worktrees add`: one worktree and a same-name branch from
// trunk, with no link and no chat. A refusal is a result, not an HTTP error.
// add is a getter because the route is listed before the Server is built.
func Handler(add func() AddFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body ops.WorktreeAddRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Project == "" || body.Name == "" {
			http.Error(w, "project and name required", http.StatusBadRequest)
			return
		}
		path, reason, message := add()(body.Project, body.Name)
		if reason != "" {
			wire.WriteJSON(w, ops.WorktreeAddResult{}.Refuse(reason, message))
			return
		}
		wire.WriteJSON(w, ops.WorktreeAddResult{Path: path})
	}
}

// MakeFunc makes worktree name, and returns its path or why it could not.
type MakeFunc func(project, name string) (path, message string)

// AddFunc is a MakeFunc that also says why it refused: reason is empty on
// success, wire.ReasonSessionWorktreeExists for a taken name and
// wire.ReasonSessionBadRequest for any other failure.
type AddFunc func(project, name string) (path, reason, message string)

// AddUnused is make, refused first when the folder or the local branch of that
// name exists. git's own refusal would not say what to remove, and a failed
// Start can leave either one behind. It is the one way to make a worktree for
// the draft Start and for `gx worktrees add`.
func AddUnused(reg *projects.Registry, make MakeFunc) AddFunc {
	return func(project, name string) (string, string, string) {
		if message := leftoverRefusal(reg, project, name); message != "" {
			return "", wire.ReasonSessionWorktreeExists, message
		}
		path, message := make(project, name)
		if message != "" {
			return "", wire.ReasonSessionBadRequest, message
		}
		return path, "", ""
	}
}

// leftoverRefusal is empty also when it cannot look: add then fails the same
// way and says why.
func leftoverRefusal(reg *projects.Registry, project, name string) string {
	if !filepath.IsLocal(name) {
		return ""
	}
	_, repoDir, err := reg.Of(project)
	if err != nil {
		return ""
	}
	repo, err := git.FindRepo(repoDir)
	if err != nil {
		return ""
	}
	folder := filepath.Join(repo.LinkedWorktreeDir(), name)
	_, err = os.Lstat(folder)
	hasFolder := err == nil
	hasBranch := git.RefExists(repo.Root, "refs/heads/"+name)
	switch {
	case hasFolder && hasBranch:
		return fmt.Sprintf("the folder %s and the branch %s already exist; remove them or pick another worktree name", folder, name)
	case hasFolder:
		return fmt.Sprintf("the folder %s already exists; remove it or pick another worktree name", folder)
	case hasBranch:
		return fmt.Sprintf("the branch %s already exists; remove it or pick another worktree name", name)
	}
	return ""
}

// BranchKeptError is Remove removing the folder and then failing to delete
// Branch.
type BranchKeptError struct {
	Branch string
	Err    error
}

func (e *BranchKeptError) Error() string { return "delete branch " + e.Branch + ": " + e.Err.Error() }

func (e *BranchKeptError) Unwrap() error { return e.Err }

// Remove undoes an add for a worktree that holds no uncommitted file and no
// commit trunk lacks. Otherwise kept is true and nothing is removed. A
// *BranchKeptError means only the branch is left.
func Remove(reg *projects.Registry, project, name, path string) (kept bool, err error) {
	projectDir, repoDir, err := reg.Of(project)
	if err != nil {
		return false, err
	}
	repo, err := git.FindRepo(repoDir)
	if err != nil {
		return false, err
	}
	trunk, err := ticketgit.Trunk(projectDir, repo.Root)
	if err != nil {
		return false, err
	}
	dirty, err := git.UncommittedPaths(path)
	if err != nil {
		return false, err
	}
	ahead, err := git.CommitsAhead(repo.Root, trunk, name)
	if err != nil {
		return false, err
	}
	if len(dirty) > 0 || ahead > 0 {
		return true, nil
	}
	if err := git.RemoveWorktree(*repo, path, false); err != nil {
		return false, err
	}
	if err := git.DeleteLocalBranch(*repo, name, true); err != nil {
		return false, &BranchKeptError{Branch: name, Err: err}
	}
	return false, nil
}
