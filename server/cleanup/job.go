package cleanup

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/cleanupscan"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets/ticketgit"
)

// Why a row stayed.
const (
	stayLive       = "A chat is live in its worktree"
	stayDirty      = "Has uncommitted changes now"
	stayChanged    = "Changed since the page showed it"
	stayEpicActive = "The epic is queued or running"
	stayEpicChat   = "A chat is live on the epic"
	stayNotYet     = "Cannot be cleaned yet"
	stayWorking    = "The chat is working again"
	stayNewCommits = "The branch has new commits"
	stayUnproven   = "No longer proven merged"
	stayNoOrigin   = "Could not reach origin"
	stayLocked     = "A git lock file is in the way"
	stayFailed     = "Could not remove it"
	// Also for a detached commit.
	stayNotOnOrigin = "Origin no longer has every commit"
)

// cleanJob is the one clean job of the server, running or done. Cleanup.mu
// guards it. A restart drops it, so it never claims what it did not see.
type cleanJob struct {
	ops.CleanupJob
	// reopened marks a done job a new page open has followed: the next scan
	// result drops it.
	reopened bool
}

func (c *Cleanup) cleanWrite(w http.ResponseWriter, r *http.Request) {
	var req ops.CleanupCleanRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if !c.startJob(req.Rows) {
		http.Error(w, "a clean job is running already", http.StatusConflict)
		return
	}
	wire.WriteJSON(w, c.jobSnapshot())
}

// startJob starts the job over rows, unless one runs already. It goes on when
// the request ends.
func (c *Cleanup) startJob(rows []ops.CleanupCleanRow) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.job != nil && c.job.Running {
		return false
	}
	c.job = &cleanJob{CleanupJob: ops.CleanupJob{Running: true, Total: len(rows), Stayed: []ops.CleanupStay{}}}
	go c.runJob(c.job, rows)
	return true
}

// runJob goes over the rows twice: a branch that is not an iteration branch may
// be what proves another row's iteration branch merged, so those go last.
func (c *Cleanup) runJob(job *cleanJob, rows []ops.CleanupCleanRow) {
	// proofs holds the one origin read of each project.
	proofs := map[string]git.OriginProof{}
	type pending struct {
		row   ops.CleanupCleanRow
		parts []ops.CleanupCleanPart
	}
	last := []pending{}
	clean := func(row ops.CleanupCleanRow, parts []ops.CleanupCleanPart) string {
		if len(parts) > 0 {
			waitJobInFixture(row.ID)
		}
		return c.cleanParts(row, parts, proofs)
	}
	for _, row := range rows {
		first, rest := splitParts(row.Parts)
		reason := clean(row, first)
		if reason == "" && len(rest) > 0 {
			last = append(last, pending{row, rest})
			continue
		}
		c.rowDone(job, row.ID, reason)
	}
	for _, p := range last {
		c.rowDone(job, p.row.ID, clean(p.row, p.parts))
	}
	c.mu.Lock()
	job.Running = false
	c.mu.Unlock()
	c.publishJob()
}

func (c *Cleanup) rowDone(job *cleanJob, id, reason string) {
	c.mu.Lock()
	job.Done++
	if reason == "" {
		job.Removed++
	} else {
		job.Stayed = append(job.Stayed, ops.CleanupStay{ID: id, Reason: reason})
	}
	c.mu.Unlock()
	c.publishJob()
}

// splitParts orders a row's parts (chats, epic, worktrees, branches) and splits
// off the branches that wait for every row's iteration branches.
func splitParts(parts []ops.CleanupCleanPart) (first, last []ops.CleanupCleanPart) {
	rank := func(p ops.CleanupCleanPart) int {
		switch p.Kind {
		case ops.CleanupKindEpic:
			return 1
		case ops.CleanupKindWorktree:
			return 2
		case ops.CleanupKindBranch:
			return 3
		}
		return 0
	}
	sorted := slices.Clone(parts)
	slices.SortStableFunc(sorted, func(a, b ops.CleanupCleanPart) int { return cmp.Compare(rank(a), rank(b)) })
	for _, p := range sorted {
		if _, _, iteration := ticketgit.ParseIterationBranch(p.Name); p.Kind == ops.CleanupKindBranch && !iteration {
			last = append(last, p)
		} else {
			first = append(first, p)
		}
	}
	return first, last
}

func (c *Cleanup) publishJob() {
	if c.d.Events != nil {
		c.d.Events.Publish(ops.EventCleanupJobChanged, "")
	}
}

func (c *Cleanup) jobSnapshot() *ops.CleanupJob {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.job == nil {
		return nil
	}
	out := c.job.CleanupJob
	out.Stayed = slices.Clone(out.Stayed)
	return &out
}

// pageOpened lets the next scan result drop a done job's reasons.
func (c *Cleanup) pageOpened() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.job != nil && !c.job.Running {
		c.job.reopened = true
	}
}

// cleanParts removes parts of row in order and stops at the first one refused.
// It answers why, or "" when all are gone.
func (c *Cleanup) cleanParts(row ops.CleanupCleanRow, parts []ops.CleanupCleanPart, proofs map[string]git.OriginProof) string {
	for _, part := range parts {
		var reason string
		var err error
		switch part.Kind {
		case ops.CleanupKindChat:
			reason, err = c.cleanChatPart(row.Project, part)
		case ops.CleanupKindEpic:
			reason, err = c.cleanEpicPart(row, part)
		case ops.CleanupKindWorktree, ops.CleanupKindBranch:
			reason, err = c.cleanGitPart(row.Project, part, proofs)
			if err != nil {
				reason, err = removeFailed(row.Project, part, err), nil
			}
		default:
			reason = stayNotYet
		}
		if err != nil {
			return err.Error()
		}
		if reason != "" {
			return reason
		}
	}
	return ""
}

// errNeedsOrigin sends cleanGitPart to read origin, which it must not do while
// it holds the worktree lock.
var errNeedsOrigin = errors.New("needs the origin proof")

// cleanGitPart checks a safe worktree or branch again and removes it, in one
// hold of the worktree lock. One already gone counts as removed.
func (c *Cleanup) cleanGitPart(project string, part ops.CleanupCleanPart, proofs map[string]git.OriginProof) (string, error) {
	root, err := c.repoRoot(project)
	if err != nil {
		return "", err
	}
	if root == "" {
		return stayChanged, nil
	}
	repo, err := git.FindRepo(root)
	if err != nil {
		return "", err
	}
	for {
		var proof *git.OriginProof
		if p, ok := proofs[project]; ok {
			proof = &p
		}
		var reason string
		err := worktree.WithWorktreeLock(func() (err error) {
			reason, err = c.removeGitPart(*repo, project, part, proof)
			return err
		})
		if !errors.Is(err, errNeedsOrigin) {
			return reason, err
		}
		proofs[project] = git.ReadOriginProof(*repo, git.OriginProofTimeout)
	}
}

// removeGitPart is cleanGitPart under the worktree lock. A nil proof is one not
// read yet.
func (c *Cleanup) removeGitPart(repo git.Repo, project string, part ops.CleanupCleanPart, proof *git.OriginProof) (string, error) {
	res, err := c.d.Scan(repo.Root)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(res.Worktrees, func(s cleanupscan.WorktreeScan) bool {
		if part.Kind == ops.CleanupKindBranch {
			return s.Branch == part.Name
		}
		return s.Path == part.Name
	})
	if i < 0 {
		return "", nil
	}
	s := res.Worktrees[i]
	state, hand := strings.CutPrefix(part.Token, handToken)
	state, named := strings.CutPrefix(state, namedToken)
	part.Token = state
	reason, err := c.keepReason(project, part, hand, res, s)
	if err != nil || reason != "" {
		return reason, err
	}
	// A hand tick covers only what the list said would be lost, so commits it did
	// not name still need origin.
	if !named {
		reason, err = originReason(repo, part, s, proof)
		if err != nil || reason != "" {
			return reason, err
		}
	}
	defer func() {
		c.Invalidate()
		c.drop(project)
	}()
	if part.Kind == ops.CleanupKindWorktree {
		// git refuses a folder that exists but holds no checkout, and one whose
		// status it cannot read.
		switch {
		case s.Folder == cleanupscan.FolderEmpty:
			err = removeEmptyDirs(part.Name)
		case s.Problem != "" && !emptyRecord(s):
			// An unreadable main checkout is not marked Main, so check the path.
			if worktree.DirInside(repo.Root, part.Name) {
				return stayNotYet, nil
			}
			err = os.RemoveAll(part.Name)
		}
		if err == nil {
			// keepReason let a dirty or problem worktree through only for hand.
			err = git.RemoveWorktree(repo, part.Name, s.Dirty || s.Problem == cleanupscan.ProblemUnreadable || s.Folder == cleanupscan.FolderHasFiles)
		}
	} else if err = git.DeleteBranchAt(repo, s.Branch, s.Tip); err == nil {
		slog.Info("cleanup deleted branch", "branch", s.Branch, "commit", s.Tip, "repo", repo.Root)
	}
	return "", err
}

// removeFailed logs why a worktree or branch could not go and answers the short
// reason for the page: git's own text does not fit on a row.
func removeFailed(project string, part ops.CleanupCleanPart, err error) string {
	slog.Warn("cleanup could not remove", "project", project, "kind", part.Kind, "name", part.Name, "error", err)
	if strings.Contains(err.Error(), ".lock': File exists") {
		return stayLocked
	}
	return stayFailed
}

// removeEmptyDirs removes the folder at root and the empty folders in it. It
// never removes a file, so one that appeared since the scan keeps its folders.
func removeEmptyDirs(root string) error {
	var dirs []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			dirs = append(dirs, p)
		}
		return err
	})
	if err != nil {
		return err
	}
	// A walk lists a folder before what is in it.
	for _, dir := range slices.Backward(dirs) {
		if err := os.Remove(dir); err != nil {
			return err
		}
	}
	return nil
}

// originReason asks origin about work that is safe only because origin has it: a
// branch not proven merged, or a detached commit no local branch holds. The scan
// saw only the fetched refs, which may be old.
func originReason(repo git.Repo, part ops.CleanupCleanPart, s cleanupscan.WorktreeScan, proof *git.OriginProof) (string, error) {
	var holds func(git.OriginProof) bool
	switch {
	case part.Kind == ops.CleanupKindBranch && s.DeleteMode == cleanupscan.DeleteNone:
		holds = func(p git.OriginProof) bool { return p.ProvesBranch(s.Branch, s.Tip) }
	case part.Kind == ops.CleanupKindWorktree && s.Branch == "":
		local, err := history.RefsContaining(repo.Root, "refs/heads", []string{s.Head})
		if err != nil || len(local) > 0 {
			return "", err
		}
		holds = func(p git.OriginProof) bool { return p.ProvesCommit(s.Head) }
	default:
		return "", nil
	}
	switch {
	case proof == nil:
		return "", errNeedsOrigin
	case !proof.Reached():
		return stayNoOrigin, nil
	case !holds(*proof):
		return stayNotOnOrigin, nil
	}
	return "", nil
}

// emptyRecord says whether s is a broken record with no file behind it, so
// removing it loses nothing.
func emptyRecord(s cleanupscan.WorktreeScan) bool {
	return s.Problem == cleanupscan.ProblemBroken && (s.Folder == cleanupscan.FolderGone || s.Folder == cleanupscan.FolderEmpty)
}

// keepReason says why s must stay, or "" when the list, built from res now,
// still shows the part as safe, or for a hand-ticked one still shows it at all
// in the same state. The first cases name what the list would only show by
// leaving the row out.
func (c *Cleanup) keepReason(project string, part ops.CleanupCleanPart, hand bool, res cleanupscan.Result, s cleanupscan.WorktreeScan) (string, error) {
	// A branch being rebased or bisected is worked on where HeldBy says.
	if dir := cmp.Or(s.Path, s.HeldBy); dir != "" {
		live, err := c.liveSessionIn(dir)
		if err != nil {
			return "", err
		}
		if live != "" {
			return stayLive, nil
		}
	}
	branch := part.Kind == ops.CleanupKindBranch
	changed := partToken(part.Kind, part.Name, res.Worktrees) != part.Token
	switch {
	// A branch's token covers only its tip, and a new commit is also recent.
	case branch && changed:
		return stayNewCommits, nil
	// A lock came after the read: the list never shows a locked worktree.
	case hand && (changed || s.Locked):
		return stayChanged, nil
	case !hand && !branch && s.Problem != "" && !emptyRecord(s):
		return stayNotYet, nil
	case !hand && !branch && s.Dirty:
		return stayDirty, nil
	case time.Since(s.QuietSince) < quietAfter:
		return usedRecently, nil
	case changed:
		return stayChanged, nil
	}
	sessions, err := c.sessions()
	if err != nil {
		return "", err
	}
	rows, err := c.rows(project, res, sessions)
	if err != nil {
		return "", err
	}
	for _, row := range rows {
		for _, p := range row.Parts {
			if p.Kind == part.Kind && p.Name == part.Name && (p.Ticked || hand && !p.Untickable) {
				return "", nil
			}
		}
	}
	owners, _, err := c.epicOwners(project, res, time.Now())
	if err != nil {
		return "", err
	}
	if owner := owners.of(s); owner != nil && owner.open {
		return stayEpicActive, nil
	}
	if branch || s.Branch == "" {
		return stayUnproven, nil
	}
	return stayChanged, nil
}
