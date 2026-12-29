package cleanupscan

import (
	"sort"
	"time"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketgit"
)

// worktreeActiveWindow is how recent a branch's tip commit (or a linked
// worktree's uncommitted changes) must be to count as active-work. Chosen
// generously (a full working day plus overnight) since the cost of a false
// "active" is a missed recommendation, while the cost of a false negative is
// proposing to delete/merge work someone is mid-way through.
const worktreeActiveWindow = 48 * time.Hour

// WorktreeScan is one non-main branch's classification, as reported by
// `gx cleanup scan --json`.
type WorktreeScan struct {
	Branch string `json:"branch"`
	// Path is the linked worktree's directory, empty when the branch has no
	// worktree checked out.
	Path string `json:"path,omitempty"`
	Kind string `json:"kind"` // "iteration", "feature", "other", "detached"
	// Active is true when there's a recent commit or uncommitted changes,
	// suppressing Recommendation regardless of what it would otherwise be.
	Active bool `json:"active"`
	// Dirty is true when the linked worktree has uncommitted changes. Unlike
	// Active it ignores commit age, so a caller can gate removing the worktree.
	Dirty bool `json:"dirty,omitempty"`
	// Head is the checked-out commit of a detached worktree (Branch is empty).
	Head string `json:"head,omitempty"`
	// Tip is a branch row's commit, read before the merge check so that a
	// guarded delete refuses any move since. Not in the report: Head there means
	// detached.
	Tip string `json:"-"`
	// FilesToken is a StateToken over the worktree's uncommitted files, or over
	// every file of a folder with a Problem.
	FilesToken string `json:"-"`
	// Problem is ProblemBroken or ProblemUnreadable when the worktree's state
	// is not known. Such a row gets no recommendation and no write.
	Problem string `json:"problem,omitempty"`
	// Folder says what a ProblemBroken record left behind: FolderGone,
	// FolderEmpty or FolderHasFiles.
	Folder string `json:"folder,omitempty"`
	// Locked is true for a `git worktree lock` record.
	Locked bool `json:"locked,omitempty"`

	// QuietSince is the newest of the last commit, the branch's last move and
	// the newest change to an uncommitted file.
	QuietSince time.Time `json:"quiet_since,omitzero"`
	// OnOrigin is true when a fetched origin ref holds the branch tip.
	OnOrigin bool `json:"on_origin,omitempty"`
	// HeadKept is true when a local or origin branch holds a detached HEAD.
	HeadKept bool `json:"head_kept,omitempty"`
	// InProgress is "rebase", "merge" or "bisect".
	InProgress string `json:"in_progress,omitempty"`
	// InProgressBranch is, on a detached worktree, the branch its rebase or
	// bisect came from.
	InProgressBranch string `json:"in_progress_branch,omitempty"`
	// HeldBy is, on a branch with no worktree of its own, the path of the
	// detached worktree that is rebasing or bisecting it.
	HeldBy string `json:"held_by,omitempty"`
	// Main is true for the repo's main checkout.
	Main bool `json:"main,omitempty"`
	// DirtyFiles counts the uncommitted files of a Dirty worktree.
	DirtyFiles int `json:"dirty_files,omitempty"`
	// OnlyHere counts the commits of an unmerged branch that neither origin nor
	// the trunk holds. For an attic branch only the trunk counts.
	OnlyHere int `json:"only_here,omitempty"`
	// ProblemDetail is git's message for a ProblemUnreadable worktree.
	ProblemDetail string `json:"problem_detail,omitempty"`

	// Epic is set for "iteration" (the epic the iteration belongs to) and
	// "feature" (the epic itself) kinds.
	Epic string `json:"epic,omitempty"`
	// PRNumber is the pull request of a "feature" branch's unmerged epic.
	PRNumber int `json:"pr_number,omitempty"`

	// TicketID/TicketDone/Merged are set only for Kind == "iteration".
	TicketID   string `json:"ticket_id,omitempty"`
	TicketDone bool   `json:"ticket_done,omitempty"`
	// Merged is true when the branch's commits are already cherry-picked
	// into the epic's feature branch, or already reachable from main.
	Merged bool `json:"merged,omitempty"`

	// MergedToTrunk is set for Kind == "feature" and "other".
	MergedToTrunk bool `json:"merged_to_main,omitempty"`

	// DeleteMode is the `git branch` flag that deletes the branch ("-d" or
	// "-D"), empty when it is not proven merged.
	DeleteMode string `json:"delete_mode,omitempty"`

	// Recommendation is "delete", "merge", or "" (no action proposed).
	// Always "" when Active is true.
	Recommendation string `json:"recommendation,omitempty"`
}

// scanWorktrees classifies every local branch other than repo.Trunk
// into an iteration/feature/other WorktreeScan, using epics (as loaded from
// .scratch) to resolve iteration branches to their ticket and feature
// branches to their epic.
func scanWorktrees(repo git.Repo, epics []tickets.Epic) ([]WorktreeScan, error) {
	branches, err := git.ListBranches(repo)
	if err != nil {
		return nil, err
	}
	worktrees, err := git.ListWorktrees(repo)
	if err != nil {
		return nil, err
	}
	detached := []git.Worktree{}
	for _, wt := range worktrees {
		if wt.Branch == "" && wt.IsDetached && !wt.IsBare {
			detached = append(detached, wt)
		}
	}

	names := []string{}
	for _, b := range branches {
		if isScannableBranch(repo, b.Name, b.IsRemote) {
			names = append(names, b.Name)
		}
	}
	states := readWorktreeStates(worktrees)
	result, err := classifyBranches(repo, names, pathByBranch(worktrees), states, epicIndex(epics))
	if err != nil {
		return nil, err
	}
	for _, wt := range detached {
		scan, err := classifyDetached(repo, wt, states[wt.Path])
		if err != nil {
			return nil, err
		}
		result = append(result, scan)
	}
	return result, nil
}

// isScannableBranch is the filter both scans share: a local branch that is
// not the trunk.
func isScannableBranch(repo git.Repo, name string, isRemote bool) bool {
	return !isRemote && name != repo.Trunk
}

// pathByBranch maps each checked-out branch to its worktree path.
func pathByBranch(worktrees []git.Worktree) map[string]string {
	m := map[string]string{}
	for _, wt := range worktrees {
		if wt.Branch != "" {
			m[wt.Branch] = wt.Path
		}
	}
	return m
}

// epicIndex maps branch names to their epics. Every epic is found by its own
// name and also by branch_name, but an active epic owns its name: no other
// epic's branch_name takes that key from it, so an active epic's branches are
// never judged by an archived one.
func epicIndex(epics []tickets.Epic) map[string]tickets.Epic {
	m := map[string]tickets.Epic{}
	for _, e := range epics {
		m[e.Name] = e
	}
	for _, e := range epics {
		branch := e.SliceBranch()
		if branch == e.Name {
			continue
		}
		if owner, ok := m[branch]; ok && owner.Name != e.Name && owner.ArchivedAt.IsZero() {
			continue
		}
		m[branch] = e
	}
	return m
}

// classifyDetached reports a detached-HEAD worktree. It has no branch to
// delete or merge, so it never gets a recommendation.
func classifyDetached(repo git.Repo, wt git.Worktree, state worktreeState) (WorktreeScan, error) {
	scan := WorktreeScan{Path: wt.Path, Kind: "detached", Head: wt.Head}
	state.fill(&scan)
	head, err := git.HeadCommit(repo.Root, wt.Head)
	if err != nil {
		// A record whose HEAD is unreadable must not fail the other rows.
		if scan.Problem == "" {
			return WorktreeScan{}, err
		}
		return scan, nil
	}
	scan.Active = state.dirty || isRecent(head)
	scan.QuietSince = latest(head.Date, state.changedAt)
	scan.HeadKept = headKept(repo, wt.Head)
	return scan, nil
}

// classifyBranches classifies each named branch, sorted by name. A branch that
// no longer exists (deleted by a concurrent cleanup or loop since it was
// listed) is left out; any other failure fails the scan.
func classifyBranches(repo git.Repo, names []string, pathByBranch map[string]string, states map[string]worktreeState, epicByName map[string]tickets.Epic) ([]WorktreeScan, error) {
	queries := make([]MergeQuery, len(names))
	for i, name := range names {
		epic, _, _ := ticketgit.ParseIterationBranch(name)
		queries[i] = MergeQuery{Branch: name, Epic: epic}
	}
	tips, err := history.BranchTips(repo.Root)
	if err != nil {
		return nil, err
	}
	checks, err := CheckMerged(repo, queries)
	if err != nil {
		return nil, err
	}

	facts, err := readBranchFacts(repo, names, tips)
	if err != nil {
		return nil, err
	}

	result := []WorktreeScan{}
	for _, name := range names {
		check, exists := checks[name]
		if !exists {
			continue
		}
		path := pathByBranch[name]
		state := states[path]
		scan, err := classifyBranch(repo, name, path, state, check, epicByName)
		if err == nil {
			// A rebase or bisect detaches HEAD, so git lists no worktree for the
			// branch it holds.
			for heldPath, held := range states {
				if path == "" && held.inProgressBranch == name {
					scan.HeldBy, scan.InProgress, state = heldPath, held.inProgress, held
				}
			}
			scan.Tip = tips[name]
			scan.OnOrigin = facts.onOrigin(name)
			var moved time.Time
			moved, err = history.LastMove(facts.commonDir, name)
			scan.QuietSince = latest(scan.QuietSince, moved, state.changedAt)
		}
		if err == nil {
			scan.OnlyHere, err = onlyHere(repo, facts, scan)
		}
		if err != nil {
			if !git.IsLocalBranch(repo.Root, name) {
				continue
			}
			return nil, err
		}
		result = append(result, scan)
	}

	sort.Slice(result, func(i, j int) bool { return result[i].Branch < result[j].Branch })
	return result, nil
}

func classifyBranch(repo git.Repo, branch, path string, state worktreeState, check MergeCheck, epicByName map[string]tickets.Epic) (WorktreeScan, error) {
	scan := WorktreeScan{Branch: branch, Path: path}
	state.fill(&scan)
	// The branch a rebase came from is a fact of the detached row only.
	scan.InProgressBranch = ""

	// Active work is a recent commit or uncommitted changes.
	head, err := git.HeadCommit(repo.Root, branch)
	if err != nil {
		return WorktreeScan{}, err
	}
	scan.QuietSince = head.Date
	scan.Active = isRecent(head) || state.dirty
	// A problem row may hold anything, so it is never recommended.
	mayRecommend := !scan.Active && scan.Problem == ""

	if epicName, ticketID, ok := ticketgit.ParseIterationBranch(branch); ok {
		scan.Kind = "iteration"
		scan.Epic = epicName
		scan.TicketID = ticketID
		if epic, ok := epicByName[epicName]; ok {
			for _, t := range epic.Tickets {
				if t.Identifier == ticketID {
					scan.TicketDone = t.IsDone()
					break
				}
			}
		}

		scan.Merged = check.Merged
		scan.DeleteMode = check.DeleteMode

		if mayRecommend && scan.TicketDone && scan.Merged {
			scan.Recommendation = "delete"
		}
		return scan, nil
	}

	if epic, ok := epicByName[branch]; ok {
		scan.Kind = "feature"
		scan.Epic = branch
		if epic.MergedAt.IsZero() {
			scan.PRNumber = epic.PRNumber
		}
	} else {
		scan.Kind = "other"
	}

	scan.MergedToTrunk = check.Merged
	scan.DeleteMode = check.DeleteMode
	if mayRecommend && check.Merged {
		scan.Recommendation = "delete"
	}

	return scan, nil
}

// isRecent reports whether a tip is within worktreeActiveWindow.
func isRecent(head git.Commit) bool {
	return !head.Date.IsZero() && time.Since(head.Date) < worktreeActiveWindow
}
