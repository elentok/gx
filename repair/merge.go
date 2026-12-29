package repair

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/ralphloop/ticketops"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// MergeResult is the --json success payload of `gx server tickets merge`.
type MergeResult struct {
	Outcome        string `json:"outcome"`
	SHA            string `json:"sha"`
	TrailerValue   string `json:"trailer_value"`
	MetricsStamped bool   `json:"metrics_stamped"`
	// Warning says why the ticket's agent is still there after the landing.
	Warning string `json:"warning,omitempty"`
}

// MergeInput is everything Land needs from its caller.
type MergeInput struct {
	EpicPath      string
	ID            string
	From, To      string
	IgnoreLiveTab bool
	Continue      bool
	Abort         bool
	// AlreadyMerged marks the ticket done without picking: a person saw its
	// change on the feature branch already (see markAlreadyMerged).
	AlreadyMerged bool
	// FromUI is a merge from the web or the TUI, whose person has no worktree
	// to resolve a conflict in: a conflicted pick is aborted and refused, never
	// left pending, and a pending conflict the person already committed is
	// continued.
	FromUI bool
	// Source is who asked for the merge: it ends the ticket's open Pause round.
	Source string
	Cwd    string
	Getwd  func() (string, error)
}

// Merge lands a stuck ticket's commits (or continues/aborts a conflicted land)
// and returns the result with a human-readable summary line.
func Merge(in MergeInput, d deps.Deps) (MergeResult, string, error) {
	if branch, ok := IsRalphLoopBranch(in.Getwd); ok {
		return MergeResult{}, "", &RefusalError{Reason: ReasonRalphLoopCwd, Message: fmt.Sprintf("refusing to land from a ralph-loop/* working directory (%s); run from outside the iteration worktree", branch)}
	}
	if in.Continue && in.Abort {
		return MergeResult{}, "", errors.New("--continue and --abort are mutually exclusive")
	}
	if in.AlreadyMerged && (in.Continue || in.Abort || in.From != "" || in.To != "") {
		return MergeResult{}, "", errors.New("--already-merged cannot be combined with --continue, --abort, --from or --to")
	}
	if in.Continue || in.Abort {
		return resolveMerge(in, d)
	}
	if (in.From == "") != (in.To == "") {
		return MergeResult{}, "", errors.New("--from and --to must be given together")
	}

	_, t, err := FindEpicTicket(in.EpicPath, in.ID)
	if err != nil {
		return MergeResult{}, "", err
	}
	parsed, err := schema.ParseTicket(t.Path)
	if err != nil {
		return MergeResult{}, "", err
	}
	how, err := checkLandable(in.ID, parsed)
	if err != nil {
		return MergeResult{}, "", err
	}

	epic := filepath.Base(filepath.Clean(in.EpicPath))
	if sess, live := worktree.FindIterationSession(d, epic, t.Identifier); live && !in.IgnoreLiveTab {
		asked, err := hasOpenQuestion(t.Path)
		if err != nil {
			return MergeResult{}, "", err
		}
		if err := checkMergeSession(d.Runner, sess, in.ID, asked); err != nil {
			return MergeResult{}, "", err
		}
	}

	if how == landCloseCommitless {
		return closeCommitless(in, d, epic, t, parsed.Status)
	}
	if in.AlreadyMerged {
		return markAlreadyMerged(in, d, epic, t, parsed.Status)
	}
	featurePath, err := featureWorktree(d, in.Cwd, epic)
	if err != nil {
		return MergeResult{}, "", err
	}
	if parsed.PausedAsking() {
		if err := checkRecoverable(d, featurePath, epic, t.Identifier); err != nil {
			return MergeResult{}, "", err
		}
	}
	rng, err := mergeSourceRange(in, d, featurePath, epic, t.Identifier)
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
	if err := preflightMerge(lockDir, epic, in.ID, featurePath, d); err != nil {
		if continueResolved(in, err) {
			in.Continue = true
			return resolveMerge(in, d)
		}
		return MergeResult{}, "", err
	}
	if err := merge.AcquireMergeLockFor(lockDir, epic, in.ID); err != nil {
		if errors.Is(err, merge.ErrMergeLocked) {
			return MergeResult{}, "", mergeLockedRefusal(lockDir, in.EpicPath, in.ID)
		}
		return MergeResult{}, "", err
	}
	conflicted := false
	defer func() {
		// A conflict keeps the lock: it must outlive this process until a
		// --continue or --abort clears it.
		if !conflicted {
			_ = merge.ReleaseMergeLock(lockDir)
		}
	}()

	prePickHead, err := d.RevParse(featurePath, "HEAD")
	if err != nil {
		return MergeResult{}, "", fmt.Errorf("resolving %s HEAD: %w", epic, err)
	}
	session, recorded := merge.RecoverMergeSession(filepath.Dir(filepath.Clean(in.EpicPath)), epic, t.Identifier)
	res, err := merge.MergeTicket(merge.MergeDepsOf(d), merge.MergeParams{
		FeatureWorktree: featurePath,
		FeatureBranch:   epic,
		TicketID:        t.Identifier,
		TicketPath:      t.Path,
		SourceRange:     rng,
		RecordedSHA:     recorded,
		Session:         session,
	})
	if err != nil {
		return MergeResult{}, "", emptyRangeRefusal(d, featurePath, rng, err)
	}

	out := MergeResult{Outcome: jsonOutcome(res.Outcome), SHA: res.SHA, TrailerValue: res.TrailerValue, MetricsStamped: res.MetricsStamped}
	if res.Outcome == merge.Conflicted {
		if in.FromUI {
			if refusal := abortConflicted(d, featurePath, epic, in.ID); refusal != nil {
				return MergeResult{}, "", refusal
			}
		}
		conflicted = true
		marker := merge.MergeMarker{Epic: epic, Ticket: in.ID, SourceRange: rng.Base + ".." + rng.Tip, PrePickHead: prePickHead}
		if err := merge.WriteMergeMarker(lockDir, marker); err != nil {
			return MergeResult{}, "", fmt.Errorf("writing land marker: %w", err)
		}
		return out, fmt.Sprintf("%s: conflict landing %s; resolve it in %s, then --continue or --abort", EpicTicketLabel(in.EpicPath, in.ID), marker.SourceRange, featurePath), nil
	}

	asked, err := recordLanded(in.EpicPath, epic, in.Source, t, parsed.Status, res, session, "")
	if err != nil {
		return MergeResult{}, "", err
	}
	warning := closeLandedAgent(in, d, epic, t.Identifier, asked)
	return landedResult(out, landedSummary(in, out.Outcome, res.SHA), warning)
}

// mergeLockedRefusal names the lock's owner and, when no marker explains the
// lock, how to clear it.
func mergeLockedRefusal(lockDir, epicPath, id string) *RefusalError {
	msg := "another land is in progress (land lock is held)"
	owner, err := merge.OrphanMergeLock(lockDir)
	if err == nil && owner != nil {
		msg = fmt.Sprintf("land lock is held by %s with no conflict pending; if that land crashed, clear it with `gx server tickets merge %s --abort`", owner.Describe(), EpicTicketLabel(epicPath, id))
	}
	return &RefusalError{Reason: ReasonMergeLocked, Message: msg}
}

// abortOrphanLock clears a lock that has no marker. It refuses while the
// owner is still running, since that is a live land, not a crash leftover.
func abortOrphanLock(epicPath, lockDir, id string) (MergeResult, string, error) {
	owner, err := merge.ReadMergeLock(lockDir)
	if err != nil {
		return MergeResult{}, "", err
	}
	if owner == nil {
		return MergeResult{}, "", &RefusalError{Reason: ReasonNoPendingMerge, Message: fmt.Sprintf("no conflicted merge of ticket %s is pending", id)}
	}
	if owner.Alive() {
		return MergeResult{}, "", &RefusalError{Reason: ReasonMergeLocked, Message: fmt.Sprintf("land lock is held by running %s; wait for it to finish", owner.Describe())}
	}
	if err := merge.ReleaseMergeLock(lockDir); err != nil {
		return MergeResult{}, "", fmt.Errorf("clearing land lock: %w", err)
	}
	return MergeResult{Outcome: "unlocked"}, fmt.Sprintf("%s: cleared stale land lock held by %s", EpicTicketLabel(epicPath, id), owner.Describe()), nil
}

// recordLanded writes status: done (unless already) and the manual-merge event
// through the pause path. The ticket's open Pause round ends first, so a crash
// between the two leaves a closed round on a paused ticket, not an open one on a done ticket.
// asked is whether that round was an open question.
// note, when set, is the event's reason in place of the missing-session one.
func recordLanded(epicPath, epic, source string, t tickets.Ticket, status schema.Status, res merge.MergeResult, session merge.MergeSession, note string) (asked bool, err error) {
	if asked, err = hasOpenQuestion(t.Path); err != nil {
		return false, err
	}
	if err := ticketlog.EndOpenRound(t.Path, source, ticketlog.HowManualMerge, "manual-merge"); err != nil {
		return false, fmt.Errorf("end pause round of %s: %w", t.Identifier, err)
	}
	ev := runlog.Event{
		Outcome:      string(res.Outcome),
		SHA:          res.SHA,
		TrailerValue: res.TrailerValue,
		AgentSession: session.ID,
		Agent:        session.Agent,
	}
	switch {
	case note != "":
		ev.Reason = note
	case session.ID == "":
		ev.Reason = "no recoverable agent session; metrics not stamped"
	}
	if err := ticketops.RecordManualMerge(filepath.Dir(filepath.Clean(epicPath)), epic, t.Identifier, t.Path, status == schema.StatusDone, ev); err != nil {
		return false, fmt.Errorf("marking ticket %s done: %w", t.Identifier, err)
	}
	return asked, nil
}

// resolveMerge finishes (--continue) or abandons (--abort) the conflict a
// previous land left pending for in.ID.
func resolveMerge(in MergeInput, d deps.Deps) (MergeResult, string, error) {
	if in.From != "" || in.To != "" {
		return MergeResult{}, "", errors.New("--from/--to cannot be combined with --continue or --abort")
	}
	_, t, err := FindEpicTicket(in.EpicPath, in.ID)
	if err != nil {
		return MergeResult{}, "", err
	}
	epic := filepath.Base(filepath.Clean(in.EpicPath))
	lockDir, err := merge.MergeLockDirIn(d.MergeLockStateDir, in.EpicPath)
	if err != nil {
		return MergeResult{}, "", err
	}
	marker, err := merge.ReadMergeMarker(lockDir)
	if err != nil {
		return MergeResult{}, "", err
	}
	if marker == nil && in.Abort {
		return abortOrphanLock(in.EpicPath, lockDir, in.ID)
	}
	if marker == nil || marker.Ticket != in.ID {
		return MergeResult{}, "", &RefusalError{Reason: ReasonNoPendingMerge, Message: fmt.Sprintf("no conflicted merge of ticket %s is pending", in.ID)}
	}
	featurePath, err := featureWorktree(d, in.Cwd, epic)
	if err != nil {
		return MergeResult{}, "", err
	}
	inProgress, err := d.CherryPickInProgress(featurePath)
	if err != nil {
		return MergeResult{}, "", fmt.Errorf("checking cherry-pick state: %w", err)
	}

	if in.Abort {
		if inProgress {
			if err := d.AbortCherryPick(featurePath); err != nil {
				return MergeResult{}, "", fmt.Errorf("aborting cherry-pick: %w", err)
			}
		}
		if err := merge.ClearMerge(lockDir); err != nil {
			return MergeResult{}, "", fmt.Errorf("clearing land marker: %w", err)
		}
		return MergeResult{Outcome: "aborted"}, fmt.Sprintf("%s: merge aborted", EpicTicketLabel(in.EpicPath, in.ID)), nil
	}

	if inProgress {
		return MergeResult{}, "", &RefusalError{Reason: ReasonMergeConflictPending, Message: fmt.Sprintf("the cherry-pick for ticket %s is still in progress; resolve it and run `git cherry-pick --continue` first", in.ID)}
	}
	head, err := d.RevParse(featurePath, "HEAD")
	if err != nil {
		return MergeResult{}, "", fmt.Errorf("resolving %s HEAD: %w", epic, err)
	}
	if head == marker.PrePickHead {
		return MergeResult{}, "", &RefusalError{Reason: ReasonMergeNotResolved, Message: fmt.Sprintf("%s has not moved since the conflict; nothing was committed (use --abort to give up)", epic)}
	}
	// HEAD moving is not proof this ticket's pick finished: other landings move
	// it too, and stamping would then mark one of their commits as this one.
	// The resolved pick is unstamped, so any ticket trailer since the conflict
	// is someone else's landing.
	if ok, err := d.IsAncestor(featurePath, marker.PrePickHead, head); err != nil || !ok {
		return MergeResult{}, "", &RefusalError{Reason: ReasonMergeSuperseded, Message: fmt.Sprintf("%s no longer descends from the pre-conflict head %s; the conflicted pick for ticket %s is gone (run --abort, then merge again)", epic, marker.PrePickHead, in.ID)}
	}
	if others, err := d.TrailerMap(featurePath, marker.PrePickHead+"..HEAD", merge.TicketTrailerKey); err != nil {
		return MergeResult{}, "", fmt.Errorf("reading landings since the conflict on %s: %w", epic, err)
	} else if len(others) > 0 {
		return MergeResult{}, "", &RefusalError{Reason: ReasonMergeSuperseded, Message: fmt.Sprintf("other tickets merged into %s since the conflict; the conflicted pick for ticket %s is gone (run --abort, then merge again)", epic, in.ID)}
	}

	parsed, err := schema.ParseTicket(t.Path)
	if err != nil {
		return MergeResult{}, "", err
	}
	session, _ := merge.RecoverMergeSession(filepath.Dir(filepath.Clean(in.EpicPath)), epic, t.Identifier)
	res, err := merge.StampMerged(merge.MergeDepsOf(d), merge.MergeParams{
		FeatureWorktree: featurePath,
		FeatureBranch:   epic,
		TicketID:        t.Identifier,
		TicketPath:      t.Path,
		Session:         session,
		PickStart:       marker.PrePickHead,
	})
	if err != nil {
		return MergeResult{}, "", err
	}
	asked, err := recordLanded(in.EpicPath, epic, in.Source, t, parsed.Status, res, session, "")
	if err != nil {
		return MergeResult{}, "", err
	}
	if err := merge.ClearMerge(lockDir); err != nil {
		return MergeResult{}, "", fmt.Errorf("clearing land marker: %w", err)
	}
	warning := closeLandedAgent(in, d, epic, t.Identifier, asked)
	out := MergeResult{Outcome: jsonOutcome(res.Outcome), SHA: res.SHA, TrailerValue: res.TrailerValue, MetricsStamped: res.MetricsStamped}
	return landedResult(out, landedSummary(in, out.Outcome, res.SHA), warning)
}

// featureWorktree is the epic's feature worktree in cwd's repo. Without one
// the caller is in the wrong repo, which must not read as a missing branch.
func featureWorktree(d deps.Deps, cwd, epic string) (string, error) {
	if wtDir, err := d.WorktreeDir(cwd); err == nil {
		featurePath := filepath.Join(wtDir, epic)
		if _, err := d.RevParse(featurePath, "HEAD"); err == nil {
			return featurePath, nil
		}
	}
	return "", &RefusalError{Reason: ReasonWrongRepo, Message: fmt.Sprintf("wrong repo, run from the repo holding epic %s (%s has no %s worktree)", epic, cwd, epic)}
}

// landing is how Merge lands a ticket it accepts.
type landing int

const (
	landCommits landing = iota
	landCloseCommitless
)

// checkLandable applies the status and commitless rules and says how to land
// the ticket. Commitless is the explicit flag only, never the type-derived
// notion. An asking ticket merges only as a zero-commit pause, a late commit
// that came with no finish.
func checkLandable(id string, t schema.Ticket) (landing, error) {
	switch {
	case t.Status == schema.StatusDone, t.Status == schema.StatusClaimed, t.PausedForRepair():
	case t.PausedAsking() && (t.PauseReason == "" || t.PauseReason == schema.PauseZeroCommit):
	default:
		return 0, &RefusalError{Reason: ReasonStatusRefused, Message: fmt.Sprintf("ticket %s is %s; merge accepts only done, claimed, paused for repair or a zero-commit asking pause", id, describeStatus(t))}
	}
	switch {
	case t.FinishedCommitless():
		return landCloseCommitless, nil
	case t.Commitless:
		return 0, &RefusalError{Reason: ReasonCommitless, Message: fmt.Sprintf("ticket %s is flagged commitless; there is nothing to merge", id)}
	}
	return landCommits, nil
}

// closeCommitless closes a ticket that has no commits to land: only the done
// write remains.
func closeCommitless(in MergeInput, d deps.Deps, epic string, t tickets.Ticket, status schema.Status) (MergeResult, string, error) {
	asked, err := recordLanded(in.EpicPath, epic, in.Source, t, status, merge.MergeResult{}, merge.MergeSession{}, "")
	if err != nil {
		return MergeResult{}, "", err
	}
	warning := closeLandedAgent(in, d, epic, t.Identifier, asked)
	return landedResult(MergeResult{Outcome: "closed commitless"}, fmt.Sprintf("%s: closed commitless", EpicTicketLabel(in.EpicPath, in.ID)), warning)
}

func describeStatus(t schema.Ticket) string {
	if class := t.PausedClass(); class != "" {
		if class == schema.PauseClassAnswer && t.PauseReason != "" {
			return fmt.Sprintf("%s (%s)", class.LegacyStatus(), t.PauseReason.LegacyKind())
		}
		return string(class.LegacyStatus())
	}
	return string(t.Status)
}

// checkRecoverable is verify's recoverable test: the iteration branch exists
// and has commits past its merge-base with the feature branch.
func checkRecoverable(d deps.Deps, featurePath, epic, identifier string) error {
	branch := worktree.IterationBranch(epic, identifier)
	if _, err := d.RevParse(featurePath, branch); err != nil {
		return &RefusalError{Reason: ReasonIterationBranchMissing, Message: fmt.Sprintf("no iteration branch %s; commits not recoverable", branch)}
	}
	base, err := d.MergeBase(featurePath, branch, epic)
	if err != nil {
		return fmt.Errorf("resolving merge-base of %s and %s: %w", branch, epic, err)
	}
	ahead, err := d.CommitsAhead(featurePath, base, branch)
	if err != nil {
		return fmt.Errorf("counting commits on %s: %w", branch, err)
	}
	if ahead == 0 {
		return &RefusalError{Reason: ReasonNotRecoverable, Message: fmt.Sprintf("%s has no commits past %s; nothing to land", branch, epic)}
	}
	return nil
}

// mergeSourceRange is --from/--to when given, else the iteration branch's
// commits since its merge-base with the feature branch.
func mergeSourceRange(in MergeInput, d deps.Deps, featurePath, epic, identifier string) (merge.SourceRange, error) {
	if in.From != "" {
		return merge.SourceRange{Base: in.From, Tip: in.To}, nil
	}
	branch := worktree.IterationBranch(epic, identifier)
	if _, err := d.RevParse(featurePath, branch); err != nil {
		return merge.SourceRange{}, &RefusalError{Reason: ReasonIterationBranchMissing, Message: fmt.Sprintf("no iteration branch %s; commits not recoverable (--from/--to can still land an explicit range)", branch)}
	}
	base, err := d.MergeBase(featurePath, branch, epic)
	if err != nil {
		return merge.SourceRange{}, fmt.Errorf("resolving merge-base of %s and %s: %w", branch, epic, err)
	}
	return merge.SourceRange{Base: base, Tip: branch}, nil
}

// emptyRangeRefusal replaces the merge core's error for a range with no
// commits. It runs only after the core failed: a recorded SHA that is still
// reachable reports already-applied even when the range is empty.
func emptyRangeRefusal(d deps.Deps, featurePath string, rng merge.SourceRange, err error) error {
	if _, ambiguous := errors.AsType[*merge.AmbiguousMergeError](err); ambiguous {
		return err
	}
	if n, countErr := d.CommitsAhead(featurePath, rng.Base, rng.Tip); countErr != nil || n != 0 {
		return err
	}
	return &RefusalError{Reason: ReasonEmptyRange, Message: fmt.Sprintf("the range %s..%s holds no commits; if the change already landed inside another commit C on the feature branch, mark the ticket done with --from C^ --to C", rng.Base, rng.Tip)}
}

// preflightMerge is the three-way marker/cherry-pick check.
func preflightMerge(lockDir, epic, id, featurePath string, d deps.Deps) error {
	inProgress, err := d.CherryPickInProgress(featurePath)
	if err != nil {
		return fmt.Errorf("checking cherry-pick state: %w", err)
	}
	verdict, err := merge.MergePreflight(lockDir, epic, id, inProgress)
	if err != nil {
		return err
	}
	switch verdict {
	case merge.MergeConflictPending:
		return &RefusalError{Reason: ReasonMergeConflictPending, Message: fmt.Sprintf("a conflicted merge of ticket %s is pending; resolve it, then --continue or --abort", id)}
	case merge.MergeOtherTicket:
		return &RefusalError{Reason: ReasonMergeBlocked, Message: "a conflicted merge of a different ticket is pending; finish or abort it first"}
	case merge.MergeUnknownPick:
		return &RefusalError{Reason: ReasonMergeBlocked, Message: "a cherry-pick is in progress on the feature branch with no merge marker; refusing to trample it"}
	}
	return nil
}

// landedSummary is Merge's output line; an already-applied merge may have no
// commit to name.
func landedSummary(in MergeInput, outcome, sha string) string {
	line := fmt.Sprintf("%s: %s", EpicTicketLabel(in.EpicPath, in.ID), outcome)
	if sha == "" {
		return line
	}
	return fmt.Sprintf("%s (%s)", line, sha)
}

// jsonOutcome maps the Go outcome to the spec's kebab-case JSON vocabulary.
func jsonOutcome(o merge.MergeOutcome) string {
	if o == merge.AlreadyApplied {
		return "already-applied"
	}
	return string(o)
}
