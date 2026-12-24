// Package events owns the run-log event contract: the wire codes for event
// types, the closed enum of failure/recovery kinds, which events must carry a
// kind, and the size cap that keeps every append atomic. The ralphloop event
// log writes through it, and the SSE stream will serialize the same codes.
package events

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Type is an event's wire code (the "type" field of a run-log line). The
// strings are fixed: renaming one breaks readers of existing logs.
type Type string

// Event types written by the event log today.
const (
	IterationStarted           Type = "iteration-started"
	IterationFinished          Type = "iteration-finished"
	CherryPicked               Type = "cherry-picked"
	MergeDeferred              Type = "merge-deferred"
	ConflictHit                Type = "conflict-hit"
	ConflictResolved           Type = "conflict-resolved"
	PausedSmartZone            Type = "paused-smart-zone"
	SmartZoneRecoveryFailed    Type = "smart-zone-recovery-failed"
	SmartZoneWaitExpired       Type = "smart-zone-wait-expired"
	SmartZoneGateReleased      Type = "smart-zone-gate-released"
	BackgroundTaskGateHeld     Type = "background-task-gate-held"
	BackgroundTaskGateReleased Type = "background-task-gate-released"
	BackgroundTaskGateExpired  Type = "background-task-gate-expired"
	// BackgroundTaskStillWaiting is a periodic state-only check of a held task.
	BackgroundTaskStillWaiting Type = "background-task-still-waiting"
	PausedRateLimit            Type = "paused-rate-limit"
	// RateLimitPromptRefused is a hold's "continue" the runner refused as not
	// ready; only a note, the hold keeps waiting.
	RateLimitPromptRefused Type = "rate-limit-prompt-refused"
	// ModelCheckSkipped is an implement launch that got no model check because
	// it carries no expected model. A note, not a pause: nothing ran on a wrong
	// model, so it is a Type and not a pause Kind.
	ModelCheckSkipped Type = "model-check-skipped"
	// LoginHeld starts a Login hold; Resumed ends it.
	LoginHeld        Type = "login-held"
	Resumed          Type = "resumed"
	VerifyCapStopped Type = "verify-cap-stopped"
	// ForkGuardFired is an implement session interrupted before its smart zone
	// and told to commit what passes, then finish a tiny remainder or fork a
	// larger one.
	ForkGuardFired Type = "fork-guard-fired"
	// CapPromptDelivered is the wrap-up prompt of a cap stop reaching its
	// session. A stop logged with PromptOwed counts only once this follows.
	CapPromptDelivered Type = "cap-prompt-delivered"
	// CapDeferred is a cap stop held back by a live background task while the
	// agent is not in a running turn. TaskID names the task (empty for Codex);
	// written when a deferral starts and when its task changes, not every poll.
	CapDeferred Type = "cap-deferred"
	// InterruptPending is an interrupt gx is still working on: refused with no
	// key sent, sent with the agent not idle yet, or its follow-up prompt not
	// delivered yet.
	InterruptPending Type = "interrupt-pending"
	// Paused is a ticket paused for a person; the kind is the pause reason and
	// its class says whether the person answers or repairs.
	Paused     Type = "paused"
	Commitless Type = "commitless"
	// FinishBlocked is a verify `finished` report that gx refused because some
	// Stories units had no live Verified entry at HEAD; the unit list is the
	// Reason. Additive: logs without it load unchanged.
	FinishBlocked           Type = "finish-blocked"
	DepsInstalled           Type = "deps-installed"
	SchedulerScan           Type = "scheduler-scan"
	NotificationsConfigured Type = "notifications-configured"
	NotificationSent        Type = "notification-sent"
	NotificationFailed      Type = "notification-failed"
	NotificationDegraded    Type = "notification-degraded"
	NotificationSuppressed  Type = "notification-suppressed"
	ManualMerge             Type = "manual-merge"
	TicketStartedOver       Type = "ticket-started-over"
	// Nudged is text typed into a live iteration pane through the server.
	Nudged Type = "nudged"
	// StallNudged is the fixed text the server typed into an agent that sat idle
	// with no open question and no finished report.
	StallNudged Type = "stall-nudged"
	// HolderUnreachable is a holder whose dial timed out on every retry. The
	// session is not treated as dead; the event clears when a dial works.
	HolderUnreachable Type = "holder-unreachable"
	// PromptNudged is one step a runner took on a launch prompt the agent
	// didn't pick up; its reason is a claudeui.NudgeDecision.
	PromptNudged Type = "prompt-nudged"
	// PausePrompted is a person's Retry that prompted the live agent of a
	// paused ticket; the pause stays open.
	PausePrompted Type = "pause-prompted"
	// SessionPrompted is a person's text typed into a design session; the
	// server log records its size, never the text.
	SessionPrompted Type = "session-prompted"
	// SessionKeyed is a person's keys or literal text sent to a session; the
	// server log records the count, never the text.
	SessionKeyed Type = "session-keyed"
	// DirtyTrunkLanded is an epic landed over uncommitted files in the target's
	// checkout: set aside, fast-forwarded and restored with no pause. Reason
	// lists the files; the event names the backup ref that held them.
	DirtyTrunkLanded Type = "dirty-trunk-landed"
	// TrunkConflictOpened is "Stash, merge and restore": the target was
	// fast-forwarded and restoring the uncommitted files left conflict markers.
	// Reason lists the files; the event names the backup ref that held them.
	TrunkConflictOpened Type = "trunk-conflict-opened"
	// EpicRebaseSkipped is an epic's first launch that could not rebase the
	// epic branch onto its base (a conflict): the rebase was aborted and the
	// ticket launched on the old tip. Reason holds the rebase error.
	EpicRebaseSkipped Type = "epic-rebase-skipped"
	// The rebase-* events record an epic's rebase onto main. Ticket events name
	// the ticket; rebase-failed and rebase-conflict put the failing step and
	// the conflicting files in Reason. rebase-conflict is written at the start
	// and at the end of the conflict agent, the end line carrying its Outcome.
	RebaseStarted       Type = "rebase-started"
	RebaseStep          Type = "rebase-step"
	RebaseConflict      Type = "rebase-conflict"
	RebaseTicketOldBase Type = "rebase-ticket-old-base"
	RebaseFinished      Type = "rebase-finished"
	RebaseFailed        Type = "rebase-failed"
	RebasePushRefused   Type = "rebase-push-refused"
	RebaseAbandoned     Type = "rebase-abandoned"
	// SkillsRefreshed is gx reinstalling the skills after a launch ended with an
	// unknown-skill error; Reason holds the refresh error, empty on success.
	SkillsRefreshed Type = "skills-refreshed"
	// LaunchRetried is the one more start that follows a successful refresh.
	LaunchRetried Type = "launch-retried"
)

// SlowLaunch is the claim-to-prompt time past which a launch counts as slow.
// Every reader of launch-timed events (gx evolve, Stats) compares against it.
const SlowLaunch = 15 * time.Second

// Event types added by the orchestrator-daemon stages. Fixed now so S0 ships
// with the final wire codes.
const (
	LaunchFailed Type = "launch-failed"
	Reclaimed    Type = "reclaimed"
	// LaunchTimed is a launch that reached prompt delivered: its claim time,
	// total and the time in each of the four launch steps.
	LaunchTimed Type = "launch-timed"
	// ClaimReopened is a claim a restarted server found dead and empty, so it
	// cleared the iteration and reopened the ticket instead of pausing it.
	ClaimReopened Type = "claim-reopened"
	// ClaimReleased is a claim given back on the agent's block report: the ticket
	// is open again behind the blocker the Reason names.
	ClaimReleased Type = "claim-released"
	// StalePaneClosed is a launch that found its label held by a pane no run
	// tracks and not mid-turn, so it closed that pane and retried.
	StalePaneClosed Type = "stale-pane-closed"
	// HumanRelaunch is a relaunch a person asked for; recovery's budget
	// counts only what came after the latest one.
	HumanRelaunch Type = "human-relaunch"
	// LateFinishAdopted is a zero-commit pause whose agent reported finished
	// after it, which the server then landed or closed.
	LateFinishAdopted Type = "late-finish-adopted"
	Submitted         Type = "submitted"
	SubmitRefused     Type = "submit-refused"
	Deadlocked        Type = "deadlocked"
	// WaitingForAnswer is an epic whose every remaining ticket is paused on a
	// person's answer: a normal wait, not a deadlock, so no recovery runs.
	WaitingForAnswer Type = "waiting-for-answer"
	// TicketGraphDefect is a ticket file whose graph fields contradict its ID,
	// found by a scan of the epic's issue files rather than by a run.
	TicketGraphDefect Type = "ticket-graph-defect"
	RecoveryMatched   Type = "recovery-matched"
	RecoveryApplied   Type = "recovery-applied"
	RecoveryProposed  Type = "recovery-proposed"
	RecoveryEscalated Type = "recovery-escalated"
	// RecoveryDeferred records an investigation skipped because the epic was removed.
	RecoveryDeferred Type = "recovery-deferred"
	// RecoveryReplayed records a deferred failure that the epic's next queueing found nothing to do for.
	RecoveryReplayed Type = "recovery-replayed"

	BudgetThresholdCrossed Type = "budget-threshold-crossed"
	BudgetSoftLimitPaused  Type = "budget-soft-limit-paused"
	BudgetHardLimitKilled  Type = "budget-hard-limit-killed"

	// Stream-only: published on the SSE stream, never written to the log.
	TicketChanged        Type = "ticket-changed"
	ExplainVerdictChange Type = "explain-verdict-change"
)

// Kind is the closed enum of failure/recovery causes. Catalog signatures
// match on (type, kind), never on the human-prose reason.
type Kind string

const (
	AgentNameTaken Kind = "agent_name_taken"
	// AgentPromptStalled is agent_prompt_stalled: the initial prompt
	// never reached the pane.
	AgentPromptStalled Kind = "agent_prompt_stalled"
	ZeroCommit         Kind = "zero-commit"
	BlockedPane        Kind = "blocked-pane"
	SelfReported       Kind = "self-reported"
	HandleMismatch     Kind = "handle-mismatch"
	RetryExhausted     Kind = "retry-exhausted"
	Spinning           Kind = "spinning"
	BudgetKilled       Kind = "budget-killed"
	AmbiguousMerge     Kind = "ambiguous-merge"
	AllPaused          Kind = "all-paused"
	BlockedCycle       Kind = "blocked-cycle"
	DuplicateLive      Kind = "duplicate-live"
	// IterationError is the loop's catch-all: an iteration or land failed
	// with an error no more specific kind names.
	IterationError Kind = "iteration-error"
	// Manual is a person pausing a ticket through `gx server tickets pause`.
	Manual Kind = "manual"
	// AmbiguousBase is a claim that found two or more unlanded blockers and no
	// base: to choose between them.
	AmbiguousBase Kind = "ambiguous-base"
	// MergeConflict is a merge whose cherry-pick conflicted and whose
	// conflict-resolution child could not resolve it.
	MergeConflict Kind = "merge-conflict"
	// ParentDefect is a lettered ticket whose parent is missing or is not an
	// ancestor its ID allows.
	ParentDefect Kind = "parent-defect"
	// BackgroundTaskGate is a finish held on a background task. The loop logs
	// the hold kind-less; the failure recovery raises from it carries this, and
	// so does R10's pause of a dirty worktree with commits ahead.
	BackgroundTaskGate Kind = "background-task-gate"
	// StrandedCommits is a commitless ticket that committed on its detached
	// worktree anyway; the worktree stays until a person lands or drops them.
	StrandedCommits Kind = "stranded-commits"
	// TrunkMissing is a landing whose project's trunk could not be resolved.
	TrunkMissing Kind = "trunk-missing"
	// DirtyTrunk is a root merge git refused because trunk's checkout has
	// local changes.
	DirtyTrunk Kind = "dirty-trunk"
	// MergeError is a root merge that failed for any reason no other kind names.
	MergeError Kind = "merge-error"
	// MergeUnreported is a merge agent that stopped without reporting finished
	// or asking. Unlike the other merge faults, a late finish adopts it.
	MergeUnreported Kind = "merge-unreported"
	// NeedsRebase is an epic merge block that needs the branch rebased first.
	NeedsRebase Kind = "needs-rebase"
	// ConflictMarkers is a trunk-conflict ticket whose agent finished with
	// conflict markers left in the files.
	ConflictMarkers Kind = "conflict-markers"
	// ModelMismatch is an implement launch that ran on a model other than the
	// one its tier resolved to. Only a person knows if that was deliberate.
	ModelMismatch Kind = "model-mismatch"
	// ClassifierOutage is an agent whose auto-mode classifier gave no verdict
	// through every re-send. Its own kind lets the run log and stats count outages.
	ClassifierOutage Kind = "classifier-outage"
	// ProcessStorm is a run the watchdog killed because its process tree grew
	// past the threshold. A retry would run the same code and storm again.
	ProcessStorm Kind = "process-storm"
	// CIFailing is an epic whose pull request's CI is red and whose automatic
	// fix attempts are used up.
	CIFailing Kind = "ci-failing"
	// PRTextFailed is an epic whose pull request title and description could
	// not be generated.
	PRTextFailed Kind = "pr-text-failed"
	// PRForeignConflict is an epic whose pull request conflicts with commits
	// someone else pushed to the target.
	PRForeignConflict Kind = "pr-foreign-conflict"
	// PRDirtyTrunk is a pull request flow step git refused because trunk's
	// checkout has local changes.
	PRDirtyTrunk Kind = "pr-dirty-trunk"
	// PRTrunkUpdate is a failed update of trunk from the merged pull request.
	PRTrunkUpdate Kind = "pr-trunk-update"
	// MockReview is an epic held for the Person's look at the built screens.
	// gx raises it itself and logs no question for it.
	MockReview Kind = "mock-review"
)

// kinds is the closed set; Valid checks membership.
var kinds = map[Kind]bool{
	AgentNameTaken: true, AgentPromptStalled: true, ZeroCommit: true, BlockedPane: true,
	SelfReported: true, HandleMismatch: true, RetryExhausted: true, Spinning: true,
	BudgetKilled: true, AmbiguousMerge: true, AllPaused: true, BlockedCycle: true,
	DuplicateLive: true, IterationError: true, Manual: true, AmbiguousBase: true,
	MergeConflict: true, ParentDefect: true, BackgroundTaskGate: true, StrandedCommits: true,
	TrunkMissing: true, DirtyTrunk: true, MergeError: true, MergeUnreported: true,
	NeedsRebase: true, ConflictMarkers: true, ModelMismatch: true,
	ClassifierOutage: true, ProcessStorm: true,
	CIFailing: true, PRTextFailed: true, PRForeignConflict: true, PRDirtyTrunk: true, PRTrunkUpdate: true,
	MockReview: true,
}

// Kinds returns every kind in the enum, sorted so the CLI verb that publishes
// them has stable output.
func Kinds() []Kind {
	out := make([]Kind, 0, len(kinds))
	for k := range kinds {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// Valid reports whether k is in the closed enum.
func (k Kind) Valid() bool { return kinds[k] }

// KindNames is the closed enum, sorted.
func KindNames() []string {
	out := make([]string, 0, len(kinds))
	for k := range kinds {
		out = append(out, string(k))
	}
	slices.Sort(out)
	return out
}

// kindAwaitsAnswer lists the kinds that pause a ticket as a question for a
// person; every other kind is a fault to repair. schema's class table is the
// same decision, and a test there keeps the two equal (events cannot import
// schema).
var kindAwaitsAnswer = map[Kind]bool{
	ZeroCommit: true, BlockedPane: true, SelfReported: true, AmbiguousBase: true, StrandedCommits: true,
	BackgroundTaskGate: true, ModelMismatch: true,
}

// AwaitsAnswer reports whether a pause of this kind is a question for a
// person rather than a fault to repair.
func (k Kind) AwaitsAnswer() bool { return kindAwaitsAnswer[k] }

// kindRequired lists the types that must carry a valid kind: the failure and
// recovery events introduced with the contract. Older failure types
// (paused, commitless, ...) predate it; their call sites
// don't pass a kind yet, so a kind on them is validated if present but not
// demanded until they migrate.
var kindRequired = map[Type]bool{
	LaunchFailed:      true,
	SubmitRefused:     true,
	Deadlocked:        true,
	TicketGraphDefect: true,
	RecoveryMatched:   true,
	RecoveryApplied:   true,
	RecoveryProposed:  true,
	RecoveryEscalated: true,
	RecoveryDeferred:  true,
	RecoveryReplayed:  true,
}

// KindRequired reports whether t is a failure or recovery event that must
// carry a kind.
func KindRequired(t Type) bool { return kindRequired[t] }

// Validate checks the contract for an event of type t with the given kind:
// kind is mandatory on failure/recovery events, and any kind present must be
// in the closed enum.
func Validate(t Type, k Kind) error {
	if t == "" {
		return fmt.Errorf("event has no type")
	}
	if k == "" {
		if KindRequired(t) {
			return fmt.Errorf("event %q requires a kind", t)
		}
		return nil
	}
	if !k.Valid() {
		return fmt.Errorf("event %q has unknown kind %q", t, k)
	}
	return nil
}

// MaxLineBytes is the size cap for one run-log line, newline included. POSIX
// only keeps a single O_APPEND write(2) from interleaving with another
// writer's when it is at most PIPE_BUF-ish, so appends take no on-disk lock
// and rely on staying under this.
const MaxLineBytes = 4096

// Fit marshals an event and, while the line (plus newline) exceeds
// MaxLineBytes, shortens the given free-text fields in order — put reason
// first so it is cut before anything else. marshal must read the fields
// through the same pointers. It errors only if the line is still too big with
// every field emptied.
func Fit(marshal func() ([]byte, error), truncate ...*string) ([]byte, error) {
	data, err := marshal()
	if err != nil {
		return nil, err
	}
	for _, field := range truncate {
		// A raw byte encodes to between 1 and 6 JSON bytes, so cutting
		// excess/6 raw bytes never overshoots; re-measure and repeat.
		for len(data)+1 > MaxLineBytes && *field != "" {
			cut := max((len(data)+1-MaxLineBytes)/6, 1)
			keep := max(len(*field)-cut, 0)
			*field = strings.ToValidUTF8((*field)[:keep], "")
			if data, err = marshal(); err != nil {
				return nil, err
			}
		}
	}
	if len(data)+1 > MaxLineBytes {
		return nil, fmt.Errorf("event line is %d bytes, over the %d cap", len(data)+1, MaxLineBytes)
	}
	return data, nil
}
