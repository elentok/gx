package ralphloop

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/ralphloop/agent/agentargs"
	"github.com/elentok/gx/ralphloop/agent/agentskill"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/supervise"
	"github.com/elentok/gx/ralphloop/supervise/startprompt"
	"github.com/elentok/gx/ralphloop/ticketops"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/ralphloop/runlog"

	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// conflictResolutionTimeoutMs bounds how long a conflict-resolution agent may
// run before it's treated as stuck, so a hung resolution surfaces as a
// distinct, actionable error instead of hanging the whole loop forever.
const conflictResolutionTimeoutMs = int(merge.ConflictResolutionTimeout / time.Millisecond)

// cherryPickWithConflictResolution cherry-picks base..branch onto
// p.FeatureWorktree. On a conflict, it launches a fresh pane in the feature
// worktree (where the conflict markers are, not the iteration worktree),
// sends "/gx-resolving-merge-conflicts", and waits for that agent to finish
// before confirming the cherry-pick sequence completed. sessionID/pane/tab
// attach the iteration agent's own session to the conflict-hit event (the
// resolution agent hasn't launched yet at that point). On resolution it
// returns that agent's distinct session so mergeCherryPick can emit
// conflict-resolved with the final post-trailer SHA. The returned result is
// merge.Merged (stamped) or merge.AlreadyApplied, never merge.Conflicted.
func cherryPickWithConflictResolution(d deps.Deps, p iterationParams, base, branch, sessionID, pane string) (res merge.MergeResult, resolutionSessionID string, resultErr error) {
	ld, lp := merge.MergeDepsOf(d), mergeParamsFor(p, base, branch, sessionID)
	p.Sink.CherryPickStarted(p.Ticket.Identifier)

	inProgress, err := d.CherryPickInProgress(p.FeatureWorktree)
	if err != nil {
		return merge.MergeResult{}, "", fmt.Errorf("checking for stale cherry-pick onto %s: %w", p.FeatureBranch, err)
	}
	// A claimed child is an earlier call's resolution that never settled. A new
	// pick before it is settled would repeat commits its resolver already made,
	// or run into the sequencer state its live resolver still owns.
	// One snapshot per attempt: a retry reloads, so it sees a holder that settled.
	snapshot, err := epicTickets(p)
	if err != nil {
		return merge.MergeResult{}, "", err
	}
	child, claimed := findConflictResolutionChildTicket(p, snapshot)
	// A saved wait to start the resolver has no agent to reattach, and its pick
	// is not debris: it goes on as the restart found it.
	if h := p.resumeHold.Peek(); claimed && inProgress && h != nil && h.ToStart == claudeauth.ToStartConflict {
		return resolveConflictedPick(d, p, lp, sessionID, pane, &child)
	}
	if claimed {
		label := worktree.ConflictLabel(child.Identifier)
		live, found, err := d.Runner.Find(label)
		if err != nil {
			return merge.MergeResult{}, "", fmt.Errorf("looking for a live conflict-resolution agent %s: %w", label, err)
		}
		resolutionSessionID := ""
		// A resolver in a Login hold is waited for even when it did not outlive
		// the restart: the hold resumes it on the pick it left.
		held := p.resumeHold.Peek() != nil && inProgress
		if found || held {
			if !found {
				live = agentrunner.Session{Label: label}
			}
			resolutionSessionID, err = reattachLiveConflictResolver(d, p, live, !found, child.Path, p.resumeHold.Take())
			if err != nil {
				return merge.MergeResult{}, "", err
			}
		}
		if found || held || !inProgress {
			res, err := acceptResolvedPick(d, p, lp, child, resolutionSessionID)
			return res, resolutionSessionID, err
		}
	}
	// A previous invocation may have died after starting a cherry-pick but
	// before recording its outcome. Never let this merge inherit it: the
	// iteration branch is durable, so aborting is lossless.
	if inProgress {
		if err := abortStalePick(d, p, snapshot); err != nil {
			return merge.MergeResult{}, "", err
		}
		if claimed {
			if err := cancelReplacedChild(child.Path); err != nil {
				return merge.MergeResult{}, "", fmt.Errorf("cancelling replaced conflict child %s: %w", child.Identifier, err)
			}
		}
	}

	// git refuses a pick over uncommitted edits and leaves sequencer state that
	// reads as a conflict no resolver can fix.
	if err := deferOnDirtyWorktree(d, p); err != nil {
		return merge.MergeResult{}, "", err
	}

	// MergeTicket recognizes an iteration whose patch concurrent work already
	// made redundant (git would stop that as an empty cherry-pick and leave
	// sequencer state behind) before touching the worktree.
	res, err = merge.MergeTicket(ld, lp)
	if err != nil {
		return merge.MergeResult{}, "", err
	}
	if res.Outcome != merge.Conflicted {
		return res, "", nil
	}
	return resolveConflictedPick(d, p, lp, sessionID, pane, nil)
}

// maxDirtyFilesNamed caps the file list in a deferral's reason.
const maxDirtyFilesNamed = 5

// deferOnDirtyWorktree defers the merge while the feature worktree has
// uncommitted changes to tracked files. Untracked ones do not count: harmless
// leftovers would defer every merge.
func deferOnDirtyWorktree(d deps.Deps, p iterationParams) error {
	changes, err := d.UncommittedChanges(p.FeatureWorktree)
	if err != nil {
		return fmt.Errorf("checking %s for uncommitted changes: %w", p.FeatureWorktree, err)
	}
	var files []string
	for _, c := range changes {
		if c.Kind != git.ChangeUntracked {
			files = append(files, c.Path)
		}
	}
	if len(files) == 0 {
		return nil
	}
	if extra := len(files) - maxDirtyFilesNamed; extra > 0 {
		files = append(files[:maxDirtyFilesNamed], fmt.Sprintf("and %d more", extra))
	}
	return &mergeDeferredError{dirty: "the feature worktree has uncommitted changes: " + strings.Join(files, ", ")}
}

// resolveConflictedPick has a resolver finish the conflicted pick in the feature
// worktree and stamps it. waiting is the child whose resolver a gx restart found
// not yet started, nil for a pick this call made.
func resolveConflictedPick(d deps.Deps, p iterationParams, lp merge.MergeParams, sessionID, pane string, waiting *tickets.Ticket) (res merge.MergeResult, resolutionSessionID string, resultErr error) {
	// A conflicted pick leaves HEAD where it was before the pick.
	pickStart, err := d.RevParse(p.FeatureWorktree, "HEAD")
	if err != nil {
		return merge.MergeResult{}, "", fmt.Errorf("resolving %s before stamping the conflicted pick: %w", p.FeatureBranch, err)
	}
	// This call now owns the active sequencer state. Always clean it up on
	// failure, otherwise the next merging serialized behind this one could
	// mistake this ticket's CHERRY_PICK_HEAD for its own conflict. A server stop
	// is not a failure: the resolver lives on and still owns that state. Nor are
	// spent login retries: the child stays claimed, and without its pick the next
	// finish would accept a resolution that never happened.
	defer func() {
		_, loginSpent := errors.AsType[*supervise.LoginRetriesError](resultErr)
		if resultErr == nil || loginSpent || errors.Is(resultErr, supervise.ErrServerStopping) {
			return
		}
		active, checkErr := d.CherryPickInProgress(p.FeatureWorktree)
		if checkErr != nil {
			resultErr = fmt.Errorf("%w (also failed checking cherry-pick cleanup: %v)", resultErr, checkErr)
			return
		}
		if !active {
			return
		}
		if abortErr := d.AbortCherryPick(p.FeatureWorktree); abortErr != nil {
			resultErr = fmt.Errorf("%w (also failed aborting owned cherry-pick: %v)", resultErr, abortErr)
		}
	}()
	if waiting == nil {
		p.logTicketEventSHA(string(events.ConflictHit), pane, sessionID, p.FeatureWorktree, "", pickStart)
	}
	p.Sink.ConflictResolutionStarted(p.Ticket.Identifier)

	// resolveCherryPickConflict itself corroborates against the sequencer
	// before returning success (see its doc comment), so a nil error here
	// already means the cherry-pick sequence is genuinely clear.
	var saved *claudeauth.LoginHold
	if waiting != nil {
		saved = p.resumeHold.Take()
	}
	resolutionSessionID, err = resolveCherryPickConflict(d, p, waiting, saved)
	if err != nil {
		return merge.MergeResult{}, "", err
	}

	lp.PickStart = pickStart
	res, err = merge.StampMerged(merge.MergeDepsOf(d), lp)
	return res, resolutionSessionID, err
}

// abortStalePick aborts a cherry-pick left in the feature worktree, unless it
// is a person's.
func abortStalePick(d deps.Deps, p iterationParams, snapshot []tickets.Ticket) error {
	// A merge marker means the sequencer state is a human's pending conflict,
	// not crash debris: aborting would discard their work.
	lockDir, err := mergeLockDirFor(d, p.ScratchDir, p.FeatureBranch)
	if err != nil {
		return err
	}
	marker, err := merge.ReadMergeMarker(lockDir)
	if err != nil {
		return fmt.Errorf("reading merge marker: %w", err)
	}
	if marker != nil {
		return errMergeDeferred
	}
	// Another ticket's claimed conflict child may own the pick: aborting would
	// kill its sequencer state. Wait for that ticket's own merge to settle it.
	if holder := siblingConflictHolder(p, snapshot); holder != "" {
		return &mergeDeferredError{holder: holder}
	}
	// Only gx's own debris is lossless to abort: a pick of some iteration
	// branch's commit. Anything else is a person's work in progress.
	if foreign, sha := foreignCherryPick(d, p, snapshot); foreign {
		return fmt.Errorf("the feature worktree %s has a cherry-pick of %s in progress that gx did not start; finish or abort it, then merge again", p.FeatureWorktree, sha)
	}
	if err := d.AbortCherryPick(p.FeatureWorktree); err != nil {
		return fmt.Errorf("aborting stale cherry-pick onto %s: %w", p.FeatureBranch, err)
	}
	return nil
}

// acceptResolvedPick settles a claimed child whose resolver has finished or is
// gone: it stamps the pick and marks the child done, or pauses the child and
// leaves the feature branch as it is. sessionID is empty for a gone resolver.
func acceptResolvedPick(d deps.Deps, p iterationParams, lp merge.MergeParams, child tickets.Ticket, sessionID string) (merge.MergeResult, error) {
	pre, err := recordedPrePickHead(d, p)
	if err != nil {
		return merge.MergeResult{}, err
	}
	reason, err := rejectResolvedPick(d, p, pre)
	if err != nil {
		return merge.MergeResult{}, fmt.Errorf("checking the resolved pick of %s onto %s: %w", p.Ticket.Identifier, p.FeatureBranch, err)
	}
	if reason != "" {
		err := pauseConflictResolutionChildRepair(p, child.Path, child.Identifier, worktree.ConflictLabel(child.Identifier), "the resolved cherry-pick was not accepted: "+reason)
		return merge.MergeResult{}, fmt.Errorf("%w: %w", errConflictPickKept, err)
	}
	lp.PickStart = pre
	res, err := merge.StampMerged(merge.MergeDepsOf(d), lp)
	if err != nil {
		return merge.MergeResult{}, err
	}
	if err := ticketops.MarkChildDone(child.Path, sessionID); err != nil {
		return merge.MergeResult{}, fmt.Errorf("marking conflict-resolution ticket %s done: %w", child.Path, err)
	}
	if sessionID != "" {
		stampConflictChildMetrics(d, p, sessionID, child.Path)
	}
	return res, nil
}

// rejectResolvedPick says why pre..HEAD cannot be taken as p.Ticket's resolved
// pick, "" when it can. HEAD moving is not proof by itself: other merges move
// it too, and the resolved pick is unstamped.
func rejectResolvedPick(d deps.Deps, p iterationParams, pre string) (string, error) {
	if pre == "" {
		return "no pre-pick HEAD was recorded", nil
	}
	head, err := d.RevParse(p.FeatureWorktree, "HEAD")
	if err != nil {
		return "", err
	}
	if head == pre {
		return "HEAD has not moved since the conflict", nil
	}
	descends, err := d.IsAncestor(p.FeatureWorktree, pre, head)
	if err != nil {
		return "", err
	}
	if !descends {
		return "HEAD no longer descends from the pre-pick HEAD " + pre, nil
	}
	trailers, err := d.TrailerMap(p.FeatureWorktree, pre+"..HEAD", merge.TicketTrailerKey)
	if err != nil {
		return "", err
	}
	epic, err := merge.FindEpic(p.ScratchDir, p.FeatureBranch)
	if err != nil {
		return "", err
	}
	names := merge.EpicNamesOr(epic, p.FeatureBranch)
	for value := range trailers {
		if id, ok := merge.TicketIDIn(value, names); !ok || id != p.Ticket.Identifier {
			return "another ticket (" + value + ") merged since the conflict", nil
		}
	}
	dirty, err := d.UncommittedChanges(p.FeatureWorktree)
	if err != nil {
		return "", err
	}
	if len(dirty) > 0 {
		return "the feature worktree has uncommitted changes", nil
	}
	return "", nil
}

// recordedPrePickHead is the feature branch's HEAD before the pick being
// resolved. The ticket's latest conflict-hit event comes first: a restart takes
// a new merge lock that records the already-moved HEAD. The lock's owner and a
// merge marker are the fallbacks. Empty means nothing recorded it.
func recordedPrePickHead(d deps.Deps, p iterationParams) (string, error) {
	evs, _, err := runlog.ReadEvents(p.ScratchDir, p.FeatureBranch)
	if err != nil {
		return "", fmt.Errorf("reading run log: %w", err)
	}
	hit := ""
	for _, ev := range evs {
		if ev.Type == string(events.ConflictHit) && ev.Ticket == p.Ticket.Identifier {
			hit = ev.SHA
		}
	}
	if hit != "" {
		return hit, nil
	}
	lockDir, err := mergeLockDirFor(d, p.ScratchDir, p.FeatureBranch)
	if err != nil {
		return "", err
	}
	owner, err := merge.ReadMergeLock(lockDir)
	if err != nil {
		return "", fmt.Errorf("reading merge lock: %w", err)
	}
	if owner != nil && owner.PrePickHead != "" {
		return owner.PrePickHead, nil
	}
	marker, err := merge.ReadMergeMarker(lockDir)
	if err != nil {
		return "", fmt.Errorf("reading merge marker: %w", err)
	}
	if marker != nil {
		return marker.PrePickHead, nil
	}
	return "", nil
}

// foreignCherryPick reports whether the cherry-pick in progress in the feature
// worktree picks a commit no iteration branch of this epic holds. Anything it
// cannot tell (no CHERRY_PICK_HEAD, no tickets for the epic) counts as gx's own,
// the behaviour before this check existed.
func foreignCherryPick(d deps.Deps, p iterationParams, snapshot []tickets.Ticket) (foreign bool, sha string) {
	sha, err := d.RevParse(p.FeatureWorktree, "CHERRY_PICK_HEAD")
	if err != nil || sha == "" || d.IsAncestor == nil {
		return false, sha
	}
	for _, t := range snapshot {
		if ok, err := d.IsAncestor(p.FeatureWorktree, sha, worktree.IterationBranch(p.FeatureBranch, t.Identifier)); err == nil && ok {
			return false, sha
		}
	}
	return len(snapshot) > 0, sha
}

// mergeParamsFor maps an iteration's merging onto MergeParams. The recorded SHA
// (ladder rung one) is best-effort: an unreadable run log just skips that rung.
func mergeParamsFor(p iterationParams, base, branch, sessionID string) merge.MergeParams {
	recorded := ""
	if events, ok, err := runlog.ReadEvents(p.ScratchDir, p.FeatureBranch); err == nil && ok {
		recorded = merge.LatestCherryPickedSHA(events, p.Ticket.Identifier)
	}
	return merge.MergeParams{
		FeatureWorktree: p.FeatureWorktree,
		FeatureBranch:   p.FeatureBranch,
		TicketID:        p.Ticket.Identifier,
		TicketPath:      p.Ticket.Path,
		SourceRange:     merge.SourceRange{Base: base, Tip: branch},
		RecordedSHA:     recorded,
		Session: merge.MergeSession{
			Agent: p.Agent,
			Cwd:   worktree.IterationWorktreePath(p.WorktreeDir, p.FeatureBranch, p.Ticket.Identifier),
			ID:    sessionID,
		},
	}
}

// errConflictResolutionUnresolved is resolveCherryPickConflict's sentinel for
// a conflict-resolution failure caught by its own sequencer corroboration
// (as opposed to a plain launch/wait error, e.g. a stuck agent, which is
// reported the normal way). The failure is already recorded — paused (repair) —
// on the conflict-resolution child ticket by the time this is returned, so
// finishIteration must swallow it rather than let it fall into the generic
// per-iteration error path, which would wrongly also mark the parent
// iteration ticket paused (repair) (see ticket conflict-lifecycle/03: failures
// here belong to the child, not the parent).
var errConflictResolutionUnresolved = errors.New("conflict-resolution child ticket paused for repair")

// errConflictPickKept marks an unresolved child whose commits are still on the
// feature branch, so nobody is told the pick was rolled back.
var errConflictPickKept = errors.New("the feature branch was left as it is")

// epicTickets reads p's epic from the store, nil when the store has no such epic.
func epicTickets(p iterationParams) ([]tickets.Ticket, error) {
	epics, err := tickets.Load(p.ScratchDir)
	if err != nil {
		return nil, fmt.Errorf("loading epics to find conflict-resolution children of %s: %w", p.Ticket.Identifier, err)
	}
	for _, epic := range epics {
		if epic.Name == p.FeatureBranch {
			return epic.Tickets, nil
		}
	}
	return nil, nil
}

// conflictChildren lists the conflict-resolution tickets forked from p.Ticket,
// in id order.
func conflictChildren(p iterationParams, snapshot []tickets.Ticket) []tickets.Ticket {
	var children []tickets.Ticket
	for _, t := range snapshot {
		if t.Type == string(schema.TypeConflictResolution) && t.Parent != nil && *t.Parent == p.Ticket.Identifier {
			children = append(children, t)
		}
	}
	return children
}

// siblingConflictHolder is the parent ticket of a claimed conflict-resolution
// child of another ticket in the epic: its resolver owns the feature worktree's
// pick. holder is empty when there is none.
func siblingConflictHolder(p iterationParams, snapshot []tickets.Ticket) (holder string) {
	for _, t := range snapshot {
		if t.Type != string(schema.TypeConflictResolution) || t.Parent == nil || *t.Parent == p.Ticket.Identifier {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(t.Status), string(schema.StatusClaimed)) {
			return *t.Parent
		}
	}
	return ""
}

// findConflictResolutionChildTicket is p.Ticket's newest still-claimed
// conflict-resolution child: the one that owns the latest pick.
func findConflictResolutionChildTicket(p iterationParams, snapshot []tickets.Ticket) (child tickets.Ticket, found bool) {
	for _, t := range conflictChildren(p, snapshot) {
		if strings.EqualFold(strings.TrimSpace(t.Status), string(schema.StatusClaimed)) {
			child, found = t, true
		}
	}
	return child, found
}

// ClaimedConflictChild is ticketID's claimed conflict-resolution child in epic:
// its resolver may still own the cherry-pick in the feature worktree.
func ClaimedConflictChild(projectDir, epic, ticketID string) (tickets.Ticket, bool, error) {
	p := iterationParams{ScratchDir: projectDir, FeatureBranch: epic, Ticket: tickets.Ticket{Identifier: ticketID}}
	snapshot, err := epicTickets(p)
	if err != nil {
		return tickets.Ticket{}, false, err
	}
	child, found := findConflictResolutionChildTicket(p, snapshot)
	return child, found, nil
}

// stopStaleConflictAgents ends any agent still running for an earlier conflict
// child, so only the new resolver works in the feature worktree.
func stopStaleConflictAgents(d deps.Deps, p iterationParams, currentID string) error {
	snapshot, err := epicTickets(p)
	if err != nil {
		return err
	}
	for _, t := range conflictChildren(p, snapshot) {
		if t.Identifier == currentID {
			continue
		}
		label := worktree.ConflictLabel(t.Identifier)
		session, found, err := d.Runner.Find(label)
		if err != nil {
			return fmt.Errorf("looking for a stale conflict-resolution agent %s: %w", label, err)
		}
		if !found {
			continue
		}
		if err := d.Runner.Stop(session); err != nil {
			return fmt.Errorf("stopping stale conflict-resolution agent %s: %w", label, err)
		}
	}
	return nil
}

// reattachLiveConflictResolver waits out a conflict-resolution agent that
// survived a restart, instead of aborting the cherry-pick sequencer state it
// still owns, then ends its session. A resolver in a saved Login hold goes on
// with it first, gone (not found) or not. Accepting its work is the caller's job.
func reattachLiveConflictResolver(d deps.Deps, p iterationParams, live agentrunner.Session, gone bool, childPath string, saved *claudeauth.LoginHold) (sessionID string, resultErr error) {
	label := live.Label

	launchParams := p.launchAndPromptParams(label, live.ID, "", p.FeatureWorktree)
	launchParams.ReportPath = childPath
	launchParams.Session = live
	launchParams.FinishTimeoutMs = conflictResolutionTimeoutMs
	launchParams.Resume = resumeConflictResolver(d, p, &live)
	defer cancelChildOnStop(childPath, &resultErr)
	defer stopConflictResolver(d, &live, &resultErr)

	if saved != nil {
		before, err := d.Runner.Status(live)
		gone = gone || errors.Is(err, agentrunner.ErrSessionDied)
		sessionID = before.SessionID
		held, err := supervise.ResumeLoginHold(d, &launchParams, &sessionID, *saved, gone)
		if err != nil {
			return "", fmt.Errorf("holding reattached conflict-resolution agent %s: %w", label, err)
		}
		// It reported before it died: there is nothing left to wait for.
		if !held && gone {
			return "", nil
		}
	}

	// An open hold has a turn running whatever the status says, and the id it
	// gave is the one to follow.
	wait := launchParams.LoginHeldOpen()
	if !wait {
		agent, err := d.Runner.Status(live)
		if err != nil {
			return "", fmt.Errorf("conflict-resolution session %s: %w", label, err)
		}
		sessionID = agent.SessionID
		wait = !supervise.AlreadyFinished(string(agent.State))
		// A turn that ended while gx was down may have ended on a login error.
		if !wait {
			if wait, err = supervise.HoldClaudeLogin(d, &launchParams, &sessionID, nil); err != nil {
				return "", fmt.Errorf("holding reattached conflict-resolution agent %s: %w", label, err)
			}
		}
	}

	if wait {
		if err := supervise.WaitForFinish(d, launchParams, sessionID); err != nil {
			return "", fmt.Errorf("waiting for reattached conflict-resolution agent %s to finish: %w", label, err)
		}
	}

	inProgress, err := d.CherryPickInProgress(p.FeatureWorktree)
	if err != nil {
		return "", fmt.Errorf("checking cherry-pick state onto %s after reattached resolution: %w", p.FeatureBranch, err)
	}
	if inProgress {
		return "", fmt.Errorf("cherry-pick onto %s still in progress after reattached conflict-resolution agent %s finished", p.FeatureBranch, label)
	}

	return sessionID, nil
}

// cancelReplacedChild cancels a conflict child whose resolver is gone and whose
// stale pick gx aborted: the next pick forks a new child, so this one is a
// finished record, not something to repair.
func cancelReplacedChild(childPath string) error {
	return ticketops.CancelWithResolution(childPath,
		"gx replaced this conflict-resolution ticket with a new one: its resolver was gone and its cherry-pick was still in progress, so gx aborted the pick and picked again.")
}

// cancelChildOnStop cancels the conflict child of a resolver whose run was
// stopped, once its pick is aborted: a claimed child with no pick would read as a
// resolution to accept at the next finish, and a Retry of the parent forks a new one.
func cancelChildOnStop(childPath string, resultErr *error) {
	if !errors.Is(*resultErr, supervise.ErrRunStopped) {
		return
	}
	if err := ticketops.SetStatus(childPath, string(schema.StatusCancelled)); err != nil {
		*resultErr = fmt.Errorf("%w (also failed cancelling the conflict child: %v)", *resultErr, err)
	}
}

// stopConflictResolver is deferred by whoever waits on a resolver: it ends the
// agent however the wait went. session is a pointer because a resume changes it.
// A server stop leaves the agent: the next server finds it still waiting on its
// turn.
func stopConflictResolver(d deps.Deps, session *agentrunner.Session, resultErr *error) {
	if errors.Is(*resultErr, supervise.ErrServerStopping) {
		return
	}
	stopErr := d.Runner.Stop(*session)
	switch {
	case stopErr == nil:
	case *resultErr != nil:
		*resultErr = fmt.Errorf("%w (also failed stopping conflict-resolution agent: %v)", *resultErr, stopErr)
	default:
		*resultErr = fmt.Errorf("stopping conflict-resolution agent: %w", stopErr)
	}
}

func conflictPrompt(p iterationParams) string {
	return agentskill.SkillPrompt(p.Agent, "gx-resolving-merge-conflicts", "")
}

// startConflictResolver starts the conflict-resolution agent label in the
// feature worktree, resuming resumeID when set.
func startConflictResolver(d deps.Deps, p iterationParams, label, resumeID, prompt string) (startprompt.Launched, error) {
	var vars, codexRoots []string
	if d.LaunchVariables != nil {
		vars = d.LaunchVariables(p.ScratchDir)
	}
	if p.Agent == agent.AgentCodex && d.CodexRoots != nil {
		codexRoots = d.CodexRoots(p.ScratchDir, vars)
	}
	return startprompt.StartAndPrompt(context.Background(), d.Runner, agentrunner.StartOptions{
		Label:           label,
		Env:             vars,
		Epic:            p.FeatureBranch,
		Cwd:             p.FeatureWorktree,
		Kind:            agentrunner.Kind(p.Agent),
		ResumeSessionID: resumeID,
		Args:            harness.WritableDirectoryArgs(agentrunner.Kind(p.Agent), agentargs.AgentArgs(agentargs.LaunchOptions{Kind: p.Agent, Cwd: p.FeatureWorktree, ScratchDir: p.ScratchDir, EpicName: p.FeatureBranch, Model: p.Model, Effort: p.Effort, CodexPassEnv: p.CodexPassEnv, ExtraDirs: codexRoots}), p.WritableDirectories, d.SessionHomes.Claude, d.SessionHomes.Codex, p.FeatureWorktree),
	}, prompt, startprompt.Hooks{
		OnFail: func(attempt int, kind events.Kind, err error) {
			p.logLaunchFailed(label, attempt, kind, err)
		},
		OnNudge: func(attempt int, decision string) {
			p.logPromptNudged(label, attempt, decision)
		},
		RefreshSkills: d.RefreshSkills,
		OnRefresh:     func(err error) { p.logSkillsRefreshed(label, err) },
	})
}

// resumeConflictResolver is the supervise.LaunchParams.Resume of the resolver in
// session, which it points at the new one. The cherry-pick stays as it is.
func resumeConflictResolver(d deps.Deps, p iterationParams, session *agentrunner.Session) func(string) (agentrunner.Session, error) {
	return func(sessionID string) (agentrunner.Session, error) {
		label := session.Label
		stop := func(s agentrunner.Session) error {
			if err := d.Runner.Stop(s); err != nil {
				return fmt.Errorf("stopping dead conflict-resolution agent %s: %w", label, err)
			}
			return nil
		}
		if err := stop(*session); err != nil {
			return agentrunner.Session{}, err
		}
		var l startprompt.Launched
		var err error
		if sessionID != "" {
			l, err = startConflictResolver(d, p, label, sessionID, "continue")
		}
		if sessionID == "" || err != nil {
			if l.Session.Label != "" {
				if serr := stop(l.Session); serr != nil {
					return agentrunner.Session{}, errors.Join(err, serr)
				}
			}
			l, err = startConflictResolver(d, p, label, "", conflictPrompt(p))
		}
		if err != nil {
			return agentrunner.Session{}, fmt.Errorf("restarting conflict-resolution agent %s: %w", label, err)
		}
		*session = l.Session
		return l.Session, nil
	}
}

// resolveCherryPickConflict forks p.Ticket into a claimed conflict-resolution
// child ticket (see forkConflictResolutionTicket), then starts a fresh Runner
// session in the feature worktree and drives a "/gx-resolving-merge-conflicts"
// agent to completion in it, returning its agent session id. The iteration's
// own worktree/session are untouched while this runs. The idle signal is not
// trusted on its own — see the 2.1.228 incident, where the runner misdetected the
// agent as idle while the agent was still working — so once the wait reports
// the agent done, the child is only marked done after
// corroborating against the git sequencer itself (the ground truth for
// whether the resolution actually finished). A sequencer that's still
// conflicted at that point means the "done" signal was premature; the child
// ticket is marked paused (repair) instead of done, and this returns
// errConflictResolutionUnresolved so the failure isn't also blamed on the
// parent iteration ticket. The agent starts only once the Claude login works.
// A non-nil waiting is the child already forked by a wait a gx restart cut off:
// it is reused, and saved, its Login hold, goes on.
func resolveCherryPickConflict(d deps.Deps, p iterationParams, waiting *tickets.Ticket, saved *claudeauth.LoginHold) (sessionID string, resultErr error) {
	var childPath, childID string
	var err error
	hold := claudeauth.LoginHold{ToStart: claudeauth.ToStartConflict}
	if waiting != nil {
		childPath, childID = waiting.Path, waiting.Identifier
		hold = *saved
	} else if childPath, childID, err = forkConflictResolutionTicket(p); err != nil {
		return "", fmt.Errorf("forking conflict-resolution ticket: %w", err)
	}

	defer cancelChildOnStop(childPath, &resultErr)
	label := worktree.ConflictLabel(childID)
	prompt := conflictPrompt(p)
	if err := stopStaleConflictAgents(d, p, childID); err != nil {
		return "", err
	}

	// The feature worktree may have no installed web dependencies, and a
	// resolver that cannot run the tests commits its hand-merge unverified.
	installFor := OneIteration{Epic: p.FeatureBranch, ScratchDir: p.ScratchDir, Ticket: p.Ticket, Agent: p.Agent}
	if err := installDepsIn(d, installFor, p.FeatureWorktree, false); err != nil {
		reason := fmt.Sprintf("installing dependencies before conflict-resolution agent %s: %v", label, err)
		return "", pauseConflictResolutionChildRepair(p, childPath, childID, label, reason)
	}

	if err := supervise.WaitClaudeLogin(d, p.launchAndPromptParams(label, "", "", p.FeatureWorktree), hold); err != nil {
		return "", fmt.Errorf("waiting for the Claude login to start conflict-resolution agent %s: %w", label, err)
	}

	launchedAt := supervise.ClockOf(d)
	l, err := startConflictResolver(d, p, label, "", prompt)

	var launchFail *startprompt.LaunchFailure
	if errors.As(err, &launchFail) {
		return "", fmt.Errorf("starting conflict-resolution agent %s: %w", label, err)
	}
	defer stopConflictResolver(d, &l.Session, &resultErr)

	launchParams := p.launchAndPromptParams(label, l.ID, prompt, p.FeatureWorktree)
	launchParams.ReportPath = childPath
	launchParams.Session = l.Session
	launchParams.FinishTimeoutMs = conflictResolutionTimeoutMs
	// l.Session follows the resumed agent, so the deferred stop closes it.
	launchParams.Resume = resumeConflictResolver(d, p, &l.Session)
	switch {
	case err != nil:
		err = fmt.Errorf("sending initial prompt: %w", err)
	case l.Adopted:
		// Launched before this call, at a time nobody kept.
		sessionID, err = startprompt.AdoptedLaunch(d, launchParams)
	default:
		launchParams.LaunchedAt = launchedAt
		sessionID, err = startprompt.PromptedLaunch(d, launchParams, l.Baseline)
	}
	if err != nil {
		return "", fmt.Errorf("conflict-resolution agent %s did not finish (possibly stuck): %w", label, err)
	}

	// launchAndPrompt reports the agent done — corroborate against the git
	// sequencer itself before trusting that as "the resolution actually
	// finished" (see errConflictResolutionUnresolved's doc comment).
	inProgress, cpErr := d.CherryPickInProgress(p.FeatureWorktree)
	if cpErr != nil {
		reason := fmt.Sprintf("checking cherry-pick state after conflict-resolution agent %s reported done: %v", label, cpErr)
		return "", pauseConflictResolutionChildRepair(p, childPath, childID, label, reason)
	}
	if inProgress {
		reason := fmt.Sprintf("conflict-resolution agent %s reported done, but the cherry-pick sequencer is still conflicted onto %s", label, p.FeatureBranch)
		return "", pauseConflictResolutionChildRepair(p, childPath, childID, label, reason)
	}

	if err := ticketops.MarkChildDone(childPath, sessionID); err != nil {
		return "", fmt.Errorf("marking conflict-resolution ticket %s done: %w", childPath, err)
	}
	stampConflictChildMetrics(d, p, sessionID, childPath)

	return sessionID, nil
}

// pauseConflictResolutionChildRepair marks the conflict-resolution child
// ticket (not the parent iteration ticket — see errConflictResolutionUnresolved)
// paused (repair) with reason, reports it, and returns the sentinel error that
// tells finishIteration to swallow this failure rather than also blaming the
// parent.
func pauseConflictResolutionChildRepair(p iterationParams, childPath, childID, label, reason string) error {
	state := schema.FaultState{
		Label:    label,
		Branch:   p.FeatureBranch,
		Worktree: p.FeatureWorktree,
	}
	ticketops.PauseTicket(p.Sink, ticketops.PauseRequest{
		ScratchDir: p.ScratchDir, EpicName: p.FeatureBranch, Ticket: childID, Path: childPath,
		Type: events.Paused, Kind: events.IterationError, Reason: reason, Repair: state,
	})
	return fmt.Errorf("%w: %s: %s", errConflictResolutionUnresolved, childID, reason)
}

// stampConflictChildMetrics records the resolver session's tokens and elapsed
// time on its done child ticket so calibration sees the cost. Best effort: an
// unreadable transcript must not block the sequencer.
func stampConflictChildMetrics(d deps.Deps, p iterationParams, sessionID, childPath string) {
	if _, _, err := metrics.WriteMergedMetrics(d.SessionHomes, p.Agent, p.FeatureWorktree, sessionID, childPath); err != nil {
		slog.Warn("stamping conflict-resolution metrics", "ticket", childPath, "err", err)
	}
}
