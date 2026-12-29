package cleanup

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/elentok/gx/cleanupscan"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
)

func (c *Cleanup) removeWrite(w http.ResponseWriter, r *http.Request) {
	decodeAndRun(w, r, byBranch(c.RemoveWorktree))
}

func (c *Cleanup) deleteWrite(w http.ResponseWriter, r *http.Request) {
	decodeAndRun(w, r, byBranch(c.DeleteBranch))
}

func (c *Cleanup) removeUnmergedWrite(w http.ResponseWriter, r *http.Request) {
	decodeAndRun(w, r, byBranch(c.RemoveUnmergedWorktree))
}

func (c *Cleanup) archiveWrite(w http.ResponseWriter, r *http.Request) {
	decodeAndRun(w, r, func(req ops.CleanupWriteRequest) (ops.CleanupWriteResult, error) {
		res, err := c.d.ArchiveEpic(req.Project, req.Epic, req.Yes)
		// A refusal, such as the preview of live Sessions, removed nothing.
		if err == nil && !res.Refused {
			c.Invalidate()
			c.drop(req.Project)
		}
		return res, err
	})
}

func byBranch(do func(project, branch string) (ops.CleanupWriteResult, error)) func(ops.CleanupWriteRequest) (ops.CleanupWriteResult, error) {
	return func(req ops.CleanupWriteRequest) (ops.CleanupWriteResult, error) {
		return do(req.Project, req.Branch)
	}
}

// decodeAndRun reads the write request body, runs do and answers with its result.
func decodeAndRun[Req, T any](w http.ResponseWriter, r *http.Request, do func(Req) (T, error)) {
	var req Req
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	res, err := do(req)
	if err != nil {
		writeErr(w, err)
		return
	}
	wire.WriteJSON(w, res)
}

// RemoveWorktree removes a merged branch's worktree, then deletes the branch.
func (c *Cleanup) RemoveWorktree(project, branch string) (ops.CleanupWriteResult, error) {
	return c.act(project, branch, func(root, branch string) (ops.CleanupWriteResult, error) {
		return c.actLocked(root, branch, true)
	})
}

// DeleteBranch deletes a merged branch that has no worktree.
func (c *Cleanup) DeleteBranch(project, branch string) (ops.CleanupWriteResult, error) {
	return c.act(project, branch, func(root, branch string) (ops.CleanupWriteResult, error) {
		return c.actLocked(root, branch, false)
	})
}

// RemoveUnmergedWorktree removes the worktree of an unmerged branch that is
// clean and idle, and keeps the branch.
func (c *Cleanup) RemoveUnmergedWorktree(project, branch string) (ops.CleanupWriteResult, error) {
	return c.act(project, branch, c.removeUnmergedLocked)
}

// act runs do under the worktree lock. do re-scans and writes only if the row
// still passes its check. Nothing here forces: git's refusal stays the reason.
func (c *Cleanup) act(project, branch string, do func(root, branch string) (ops.CleanupWriteResult, error)) (ops.CleanupWriteResult, error) {
	root, err := c.repoRoot(project)
	if err != nil {
		return ops.CleanupWriteResult{}, err
	}
	if root == "" {
		return refuse(ops.ReasonCleanupUnknown, fmt.Sprintf("project %q has no repo", project)), nil
	}
	var res ops.CleanupWriteResult
	err = worktree.WithWorktreeLock(func() error {
		defer func() {
			c.Invalidate()
			c.drop(project)
		}()
		var err error
		res, err = do(root, branch)
		return err
	})
	return res, err
}

func (c *Cleanup) scanRow(root, branch string) (*cleanupscan.WorktreeScan, error) {
	return cleanupscan.ScanWorktree(c.d.TicketStore, root, branch)
}

// removeUnmergedLocked refuses a dirty worktree and one a live session works
// in. A recent commit does not block it.
func (c *Cleanup) removeUnmergedLocked(root, branch string) (ops.CleanupWriteResult, error) {
	row, err := c.scanRow(root, branch)
	if err != nil {
		return ops.CleanupWriteResult{}, err
	}
	switch {
	case row == nil:
		return refuse(ops.ReasonCleanupUnknown, "no such branch any more"), nil
	case row.Problem != "":
		return refuseProblem(row), nil
	case row.Path == "":
		return refuse(ops.ReasonCleanupNoWorktree, "the branch has no worktree"), nil
	case row.Dirty:
		return refuse(ops.ReasonCleanupDirty, "the worktree has uncommitted changes"), nil
	}
	live, err := c.liveSessionIn(row.Path)
	if err != nil {
		return ops.CleanupWriteResult{}, err
	}
	if live != "" {
		return refuse(ops.ReasonCleanupLive, "session "+live+" is live in the worktree"), nil
	}
	repo, err := git.FindRepo(root)
	if err != nil {
		return ops.CleanupWriteResult{}, err
	}
	if err := git.RemoveWorktree(*repo, row.Path, false); err != nil {
		return refuse(ops.ReasonCleanupGitRefused, err.Error()), nil
	}
	return ops.CleanupWriteResult{WorktreeRemoved: true}, nil
}

// liveSessionIn names a session that has not exited and that started in path, or
// is linked to a worktree there.
func (c *Cleanup) liveSessionIn(path string) (string, error) {
	if c.d.Sessions == nil {
		return "", nil
	}
	sessions, err := c.d.Sessions()
	if err != nil {
		return "", err
	}
	for _, s := range sessions {
		if s.Status.State != wire.SessionExited && (worktree.DirInside(s.Dir, path) || worktree.DirInside(s.LinkedWorktree, path)) {
			return s.ID, nil
		}
	}
	return "", nil
}

func (c *Cleanup) actLocked(root, branch string, withWorktree bool) (ops.CleanupWriteResult, error) {
	row, err := c.scanRow(root, branch)
	if err != nil {
		return ops.CleanupWriteResult{}, err
	}
	switch {
	case row == nil:
		return refuse(ops.ReasonCleanupUnknown, "no such branch any more"), nil
	case row.Problem != "":
		return refuseProblem(row), nil
	case withWorktree && row.Path == "":
		return refuse(ops.ReasonCleanupNoWorktree, "the branch has no worktree"), nil
	case !withWorktree && row.Path != "":
		return refuse(ops.ReasonCleanupHasWorktree, "the branch still has a worktree"), nil
	case row.DeleteMode == cleanupscan.DeleteNone:
		return refuse(ops.ReasonCleanupNotMerged, "the branch is no longer proven merged"), nil
	}
	if withWorktree {
		live, err := c.liveSessionIn(row.Path)
		if err != nil {
			return ops.CleanupWriteResult{}, err
		}
		if live != "" {
			return refuse(ops.ReasonCleanupLive, "session "+live+" is live in the worktree"), nil
		}
	}
	repo, err := git.FindRepo(root)
	if err != nil {
		return ops.CleanupWriteResult{}, err
	}
	var res ops.CleanupWriteResult
	if withWorktree {
		if err := git.RemoveWorktree(*repo, row.Path, false); err != nil {
			return refuse(ops.ReasonCleanupGitRefused, err.Error()), nil
		}
		res.WorktreeRemoved = true
	}
	// row.Tip is the commit the re-scan judged, so a later move is refused.
	if err := git.DeleteBranchAt(*repo, branch, row.Tip); err != nil {
		res.Refused, res.Reason, res.Message = true, ops.ReasonCleanupGitRefused, err.Error()
		return res, nil
	}
	slog.Info("cleanup deleted branch", "branch", branch, "commit", row.Tip, "repo", root)
	return res, nil
}

func refuseProblem(row *cleanupscan.WorktreeScan) ops.CleanupWriteResult {
	return refuse(ops.ReasonCleanupGitRefused, "the worktree at "+row.Path+": "+row.Problem)
}

func refuse(reason, msg string) ops.CleanupWriteResult {
	return ops.CleanupWriteResult{Refused: true, Reason: reason, Message: msg}
}
