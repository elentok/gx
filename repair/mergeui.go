package repair

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// alreadyMergedNote is the manual-merge event's reason for Already merged.
const alreadyMergedNote = "a person marked it already merged; nothing was picked"

// markAlreadyMerged closes a ticket whose change a person sees on the feature
// branch already, inside another commit that no patch-id matches. Nothing is
// picked and no trailer is stamped. A conflicted merge of this ticket that is
// still pending is refused: its pick would be left behind.
func markAlreadyMerged(in MergeInput, d deps.Deps, epic string, t tickets.Ticket, status schema.Status) (MergeResult, string, error) {
	featurePath, err := featureWorktree(d, in.Cwd, epic)
	if err != nil {
		return MergeResult{}, "", err
	}
	lockDir, err := merge.MergeLockDirIn(d.MergeLockStateDir, in.EpicPath)
	if err != nil {
		return MergeResult{}, "", err
	}
	if err := clearStaleMarker(lockDir, featurePath, d); err != nil {
		return MergeResult{}, "", err
	}
	marker, err := merge.ReadMergeMarker(lockDir)
	if err != nil {
		return MergeResult{}, "", err
	}
	if marker != nil && marker.Ticket == in.ID {
		return MergeResult{}, "", &RefusalError{Reason: ReasonMergeConflictPending, Message: fmt.Sprintf("a conflicted merge of ticket %s is still pending in %s; finish or abort it first", in.ID, featurePath)}
	}
	session, _ := merge.RecoverMergeSession(filepath.Dir(filepath.Clean(in.EpicPath)), epic, t.Identifier)
	res, err := merge.MarkAlreadyMerged(merge.MergeDepsOf(d), merge.MergeParams{
		FeatureWorktree: featurePath,
		FeatureBranch:   epic,
		TicketID:        t.Identifier,
		TicketPath:      t.Path,
		Session:         session,
	})
	if err != nil {
		return MergeResult{}, "", err
	}
	asked, err := recordLanded(in.EpicPath, epic, in.Source, t, status, res, session, alreadyMergedNote)
	if err != nil {
		return MergeResult{}, "", err
	}
	warning := closeLandedAgent(in, d, epic, t.Identifier, asked)
	out := MergeResult{Outcome: "already-merged", TrailerValue: res.TrailerValue, MetricsStamped: res.MetricsStamped}
	return landedResult(out, fmt.Sprintf("%s: marked already merged", EpicTicketLabel(in.EpicPath, in.ID)), warning)
}

// clearStaleMarker drops a merge marker whose pick was aborted by hand: no
// cherry-pick in progress and the feature branch still at the pre-pick head.
// Left in place, it would refuse every merge of the epic until a --abort.
func clearStaleMarker(lockDir, featurePath string, d deps.Deps) error {
	inProgress, err := d.CherryPickInProgress(featurePath)
	if err != nil {
		return fmt.Errorf("checking cherry-pick state: %w", err)
	}
	head, err := d.RevParse(featurePath, "HEAD")
	if err != nil {
		return fmt.Errorf("resolving feature HEAD: %w", err)
	}
	if _, err := merge.ClearStaleMarker(lockDir, head, inProgress); err != nil {
		return fmt.Errorf("clearing stale merge marker: %w", err)
	}
	return nil
}

// continueResolved reports whether a UI merge refused as pending should
// continue instead: the person resolved and committed the pick, so only the
// stamp is left. A pick still in progress stays refused (resolveMerge refuses
// it too).
func continueResolved(in MergeInput, err error) bool {
	var r *RefusalError
	return in.FromUI && errors.As(err, &r) && r.Reason == ReasonMergeConflictPending
}

// abortConflicted aborts a UI merge's conflicted pick, so no conflict is left
// for a person who has no worktree to resolve it in, and returns the refusal
// that names the conflicting files. It returns nil when the abort fails: the
// caller then keeps the pick pending as a terminal merge does.
func abortConflicted(d deps.Deps, featurePath, epic, id string) *RefusalError {
	files := git.ConflictedFiles(featurePath)
	if err := d.AbortCherryPick(featurePath); err != nil {
		return nil
	}
	where := ""
	if len(files) > 0 {
		where = " in " + strings.Join(files, ", ")
	}
	return &RefusalError{Reason: ReasonMergeConflicted, Message: fmt.Sprintf("ticket %s conflicts with %s%s, so nothing was merged. If its change is already on %s, use Already merged; otherwise Start over.", id, epic, where, epic)}
}
