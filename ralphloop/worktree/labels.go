// Package worktree names a ticket's iteration (label, branch, worktree path)
// and owns the process-wide worktree lock.
package worktree

import (
	"crypto/sha1"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/tickets/schema"
)

// IterationLabel/IterationBranch/ConflictLabel key off a ticket's Identifier (the
// filename's full "NN[letter]" prefix), not its Number, so that lettered
// split siblings sharing the same Number (e.g. "04a"/"04b") get distinct
// labels/branches/worktree paths instead of colliding on "iter-04".
//
// IterationLabel is scoped by epicName, using the same flat "{epic}-..." form as
// iterItemName, because this label is what's actually shown to the user
// (agent and tab names): two epics that each happen to reach iteration "06"
// would otherwise be indistinguishable wherever the label surfaces.
//
// An agent name is capped at 32 chars; a long epicName plus "-iter-" plus the
// identifier can exceed that (every ticket in the epic then fails to launch). When the full label doesn't fit, epicName is
// truncated and given a short content hash suffix — deterministic (every
// call site recomputes the same label independently, e.g. reconcile.go
// matching live agents) and collision-resistant (two epic names that
// happen to share a long prefix truncate to different labels). An identifier
// that leaves no room for any of epicName gets the bare hash and passes the
// cap: shortening it would make identifiers collide and break IterationID.
const maxIterLabelLen = 32

const iterSep = "-iter-"

// IterationLabel is the agent name of an iteration.
func IterationLabel(epicName, identifier string) string {
	suffix := iterSep + identifier
	budget := maxIterLabelLen - len(suffix)
	name := epicName
	if len(name) > budget {
		hashSuffix := fmt.Sprintf("-%x", sha1.Sum([]byte(epicName)))[:7]
		if keep := budget - len(hashSuffix); keep >= 0 {
			name = epicName[:keep] + hashSuffix
		} else {
			name = hashSuffix[1:]
		}
	}
	return name + suffix
}

// IterationID is the ticket identifier of a label IterationLabel built, false
// for any other label. The epic cannot be read back: a long name is truncated.
func IterationID(label string) (string, bool) {
	i := strings.LastIndex(label, iterSep)
	if i < 0 {
		return "", false
	}
	return label[i+len(iterSep):], true
}

// iterItemName scopes an iteration by epicName as a single flat path/branch
// segment ("{epic}-item-{id}") rather than "{epic}/iter-{id}", so an
// iteration's worktree never merges as a subdirectory of the epic's own
// feature worktree (which lives at "{epic}") and its branch never nests
// under the epic's own branch (named plain "{epic}").
func iterItemName(epicName, identifier string) string {
	return epicName + "-item-" + identifier
}

// IterationWorktreePath returns an iteration's on-disk worktree path, scoped
// by epicName. worktreeDir is shared across every epic running against the
// same repo (unlike the agent workspace, which is already one-per-epic), so
// without this two epics that both happen to use the same iteration number
// (e.g. two "iter-04"s) would collide on the same directory. It's a sibling
// of worktreeDir/epicName (the feature worktree), not nested inside it: git
// operations (status/clean/add) run in the feature worktree must never see
// live iteration worktrees as foreign content within its own tree.
func IterationWorktreePath(worktreeDir, epicName, identifier string) string {
	return filepath.Join(worktreeDir, iterItemName(epicName, identifier))
}

// LiveIterationPath is the iteration worktree path of a claimed or paused
// ticket, whether or not it exists. ok is false for any other status, or for a
// project with no worktree dir. worktreeDir is only called for a live ticket.
func LiveIterationPath(worktreeDir func(project string) string, project, epicName, identifier string, status schema.Status) (path string, ok bool) {
	if status != schema.StatusClaimed && status != schema.StatusPaused {
		return "", false
	}
	dir := worktreeDir(project)
	if dir == "" {
		return "", false
	}
	return IterationWorktreePath(dir, epicName, identifier), true
}

// IterationKey scopes an iteration label by epic name for use as a
// live-tab-tracking map key, so reconcile can't mistake one epic's live tab
// for another epic's same-numbered iteration.
func IterationKey(epicName, label string) string {
	return epicName + "/" + label
}

// IterationBranch is scoped by epicName (unlike IterationLabel, which is only
// ever compared within one epic's own agent workspace) because git branches
// live in the one shared bare repo across every worktree: two epics that
// happen to reuse the same ticket identifier (e.g. an auto-split "06b") would
// otherwise collide on the same branch name and fail AddWorktree.
func IterationBranch(epicName, identifier string) string {
	return "ralph-loop/" + iterItemName(epicName, identifier)
}

// ConflictLabel is the agent name of a conflict-resolution ticket's pane. It
// keys off the child ticket, so two resolutions of one parent never share it.
func ConflictLabel(childID string) string {
	return "conflict-" + childID
}

// IterationIdentity is where a ticket's iteration lives: the agent
// label, the git branch and the worktree path under worktreeDir.
func IterationIdentity(epicName, identifier, worktreeDir string) (label, branch, worktree string) {
	return IterationLabel(epicName, identifier), IterationBranch(epicName, identifier), IterationWorktreePath(worktreeDir, epicName, identifier)
}
