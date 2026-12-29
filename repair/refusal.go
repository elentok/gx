package repair

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/ralphloop/verify"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// Stable machine-readable refusal codes shared by the repair verbs
// (merge, verify, start-over, resume). Callers branch on these, never on message text.
const (
	ReasonMergeLocked            = "land_locked"
	ReasonIterationBranchMissing = "iteration_branch_missing"
	ReasonLiveAgentOnTab         = "live_agent_on_tab"
	ReasonForkChildren           = "fork_children"
	ReasonNotPaused              = "not_paused"
	ReasonStatusRefused          = "status_refused"
	ReasonCommitless             = "commitless"
	ReasonRalphLoopCwd           = "ralph_loop_cwd"
	ReasonMergeConflictPending   = "merge_conflict_pending"
	// ReasonMergeConflicted is a UI merge whose pick conflicted and was aborted.
	ReasonMergeConflicted  = "merge_conflicted"
	ReasonMergeBlocked     = "merge_blocked"
	ReasonNoPendingMerge   = "no_pending_merge"
	ReasonMergeNotResolved = "merge_not_resolved"
	ReasonMergeSuperseded  = "merge_superseded"
	ReasonReasonRequired   = "reason_required"
	ReasonWrongRepo        = "wrong_repo"
	ReasonNotRecoverable   = "not_recoverable"
	ReasonEmptyRange       = "empty_range"
	// ReasonError is the fallback for a failure that carries no specific code.
	ReasonError = "error"
)

// RefusalError is returned by a repair verb to refuse with a reason code.
type RefusalError struct {
	Reason  string
	Message string
}

func (e *RefusalError) Error() string { return e.Message }

// statusRefusal words a refusal that names the ticket's status and, for a
// pause, the table verb to use instead. rendered and tail are the fallback when
// the ticket is not paused or its file does not parse.
func statusRefusal(id, path, rendered, tail string) string {
	if t, err := schema.ParseTicket(path); err == nil {
		if verb := t.RecoveryVerb(); verb != "" {
			return fmt.Sprintf("ticket %s is %s; use %s", id, t.Describe(), verb)
		}
		return fmt.Sprintf("ticket %s is %s%s", id, t.Describe(), tail)
	}
	return fmt.Sprintf("ticket %s is %s%s", id, rendered, tail)
}

// FindEpicTicket loads the epic at epicPath and returns it with ticket id.
func FindEpicTicket(epicPath, id string) (tickets.Epic, tickets.Ticket, error) {
	epicPath = filepath.Clean(epicPath)
	epics, err := tickets.Load(filepath.Dir(epicPath))
	if err != nil {
		return tickets.Epic{}, tickets.Ticket{}, fmt.Errorf("loading epics under %s: %w", filepath.Dir(epicPath), err)
	}
	for _, epic := range epics {
		if epic.Name != filepath.Base(epicPath) {
			continue
		}
		for _, t := range epic.Tickets {
			if t.DisplayNumber() == id {
				return epic, t, nil
			}
		}
		return tickets.Epic{}, tickets.Ticket{}, missingTicket(epicPath, id, fmt.Errorf("ticket %s not found in epic %s", id, epic.Name))
	}
	return tickets.Epic{}, tickets.Ticket{}, missingTicket(epicPath, id, fmt.Errorf("epic not found: %s", epicPath))
}

// missingTicket is the error for a ticket FindEpicTicket did not load: the
// aged-out refusal when it is an aged-out one-off, else notFound.
func missingTicket(epicPath, id string, notFound error) error {
	projectDir := filepath.Dir(absEpicPath(epicPath))
	if r := tickets.RefuseAgedOut(projectDir, epicAddress(epicPath, id)); r != nil {
		return &RefusalError{Reason: wire.ReasonOneOffFinished, Message: r.Msg}
	}
	return notFound
}

// EpicTicketLabel is the canonical address of ticket id in the epic at
// epicPath, for callers that know the epic and id but not a ticket path.
func EpicTicketLabel(epicPath, id string) string {
	return epicAddress(epicPath, id).String()
}

func epicAddress(epicPath, id string) tickets.Address {
	abs := absEpicPath(epicPath)
	return tickets.Address{Project: tickets.ProjectName(filepath.Dir(abs)), Epic: filepath.Base(abs), ID: id}
}

func absEpicPath(epicPath string) string {
	epicPath = filepath.Clean(epicPath)
	abs, err := filepath.Abs(epicPath)
	if err != nil {
		return epicPath
	}
	return abs
}

// IsRalphLoopBranch reports whether getwd's directory is on a "ralph-loop/*"
// branch: getwd being nil or failing, or the branch not matching, all mean
// "not on a guarded branch" rather than a false positive.
func IsRalphLoopBranch(getwd func() (string, error)) (branch string, ok bool) {
	if getwd == nil {
		return "", false
	}
	cwd, err := getwd()
	if err != nil {
		return "", false
	}
	branch, err = git.CurrentBranch(cwd)
	if err != nil {
		return "", false
	}
	return branch, IsGuardedBranch(branch)
}

// IsGuardedBranch reports whether branch is an iteration branch the repair
// verbs refuse to run from. The server evaluates it on the branch its client
// reports, so the client's checkout is never inspected twice.
func IsGuardedBranch(branch string) bool {
	return strings.HasPrefix(branch, "ralph-loop/")
}

// DefaultVerifyRun wires the real git dependencies and lists leftover sessions
// on runner, the one hosting the ticket. A nil runner or one that can't list
// sessions leaves the session leftovers unknown.
func DefaultVerifyRun(epicPath, cwd string, runner agentrunner.Runner) (VerifyRun, error) {
	repo, err := git.FindRepo(cwd)
	if err != nil {
		return VerifyRun{}, fmt.Errorf("not inside a git repo: %w", err)
	}
	epicPath = filepath.Clean(epicPath)
	return VerifyRun{
		EpicPath:        epicPath,
		FeatureWorktree: filepath.Join(repo.WorktreeDir, filepath.Base(epicPath)),
		WorktreeDir:     repo.WorktreeDir,
		Deps:            verify.DefaultVerifyDeps(runner),
	}, nil
}
