package merge

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// MergeOutcome is what MergeTicket did with a ticket's commits.
type MergeOutcome string

const (
	// Merged: the source range was cherry-picked and stamped.
	Merged MergeOutcome = "merged"
	// AlreadyApplied: the evidence ladder found the commits on the feature
	// branch already; nothing was picked and no trailer was re-stamped.
	AlreadyApplied MergeOutcome = "already_applied"
	// Conflicted: the pick stopped on a conflict. Sequencer state is left
	// intact for the caller to resolve or abort; nothing was stamped.
	Conflicted MergeOutcome = "conflicted"
)

// SourceRange is the commit range base..Tip (base exclusive) a merging picks.
type SourceRange struct {
	Base string
	Tip  string
}

// MergeSession locates the agent session whose metrics a merging stamps. A
// zero ID means no session is recoverable, so no metrics are stamped.
type MergeSession struct {
	Agent agent.AgentKind
	Cwd   string
	ID    string
}

// MergeDeps is the slice of Deps a merging needs.
type MergeDeps struct {
	RevParse             func(dir, ref string) (string, error)
	IsAncestor           func(dir, ancestor, descendant string) (bool, error)
	PatchesApplied       func(dir, upstream, base, branch string) (bool, error)
	PatchMatch           func(dir, upstream, base, commit string) (string, error)
	CherryPickRange      func(dir, fromExclusive, toInclusive string) error
	CherryPickInProgress func(dir string) (bool, error)
	AppendTrailers       func(dir string, trailers ...history.Trailer) error
	StampTrailerRange    func(dir, start string, trailers ...history.Trailer) error
	MergedTickets        func(dir, base, featureBranch string, names []string) (map[string]bool, error)
	// SessionHomes are where the merging session's transcripts are read from.
	SessionHomes metrics.SessionHomes
}

// MergeParams describes one ticket merging onto FeatureBranch.
type MergeParams struct {
	FeatureWorktree string
	FeatureBranch   string
	TicketID        string
	TicketPath      string
	SourceRange     SourceRange
	// RecordedSHA is the SHA of a prior merging logged for this ticket, the
	// ladder's first rung; empty skips that rung.
	RecordedSHA string
	Session     MergeSession
	// PickStart is the feature branch's HEAD before the pick: StampMerged
	// stamps the ticket trailer on every commit of PickStart..HEAD. MergeTicket
	// sets it itself; a caller of StampMerged alone sets it. Empty stamps HEAD
	// only.
	PickStart string
}

// MergeResult is MergeTicket's outcome. SHA is empty for Conflicted, and for
// AlreadyApplied when no commit on the feature branch can be named.
type MergeResult struct {
	Outcome        MergeOutcome
	SHA            string
	TrailerValue   string
	MetricsStamped bool
}

// MergeDepsOf narrows d to what a merging needs.
func MergeDepsOf(d deps.Deps) MergeDeps {
	return MergeDeps{
		RevParse:             d.RevParse,
		IsAncestor:           d.IsAncestor,
		PatchesApplied:       d.PatchesApplied,
		PatchMatch:           d.PatchMatch,
		CherryPickRange:      d.CherryPickRange,
		CherryPickInProgress: d.CherryPickInProgress,
		AppendTrailers:       d.AppendTrailers,
		StampTrailerRange:    d.StampTrailerRange,
		MergedTickets:        MergedTicketsSince,
		SessionHomes:         d.SessionHomes,
	}
}

// MergeTicket merges lp.SourceRange onto the feature branch: an already-applied
// check (see alreadyApplied), the pick, then StampMerged. A conflict is a
// result, never an error.
func MergeTicket(d MergeDeps, lp MergeParams) (MergeResult, error) {
	start, err := d.RevParse(lp.FeatureWorktree, "HEAD")
	if err != nil {
		return MergeResult{}, fmt.Errorf("resolving %s before the pick: %w", lp.FeatureBranch, err)
	}
	lp.PickStart = start
	outcome, err := pickRange(d, lp)
	if err != nil {
		return MergeResult{}, err
	}
	switch outcome {
	case AlreadyApplied:
		sha, err := alreadyAppliedSHA(d, lp)
		if err != nil {
			return MergeResult{}, err
		}
		stamped, err := stampAppliedMetrics(d, lp)
		if err != nil {
			return MergeResult{}, err
		}
		return MergeResult{Outcome: AlreadyApplied, SHA: sha, TrailerValue: mergeTrailerValue(lp), MetricsStamped: stamped}, nil
	case Conflicted:
		return MergeResult{Outcome: Conflicted, TrailerValue: mergeTrailerValue(lp)}, nil
	}
	return StampMerged(d, lp)
}

// MarkAlreadyMerged is the result of a person's "already merged": the ticket's
// change sits on the feature branch inside another commit, which no patch-id
// matches. Nothing is picked or stamped; the session's metrics are, as for an
// already-applied merging.
func MarkAlreadyMerged(d MergeDeps, lp MergeParams) (MergeResult, error) {
	stamped, err := stampAppliedMetrics(d, lp)
	if err != nil {
		return MergeResult{}, err
	}
	return MergeResult{Outcome: AlreadyApplied, TrailerValue: mergeTrailerValue(lp), MetricsStamped: stamped}, nil
}

// pickRange runs the already-applied ladder, then the cherry-pick core. It
// reports Merged for a clean pick that is not yet stamped.
func pickRange(d MergeDeps, lp MergeParams) (MergeOutcome, error) {
	applied, err := alreadyApplied(d, lp)
	if err != nil {
		return "", err
	}
	if applied {
		return AlreadyApplied, nil
	}
	conflicted, err := cherryPickCore(d, lp)
	if err != nil {
		return "", err
	}
	if conflicted {
		return Conflicted, nil
	}
	return Merged, nil
}

// AmbiguousMergeError is a ticket whose trailer is on the feature branch while
// neither its recorded SHA nor its patches are: something merged under its
// name, but nothing proves it was these commits. Its Error is the pause reason.
type AmbiguousMergeError struct {
	TicketID      string
	FeatureBranch string
	RecordedSHA   string
	SourceRange   SourceRange
}

func (e *AmbiguousMergeError) Error() string {
	recorded := e.RecordedSHA
	if recorded == "" {
		recorded = "none"
	}
	return fmt.Sprintf("ticket %s has a merged trailer on %s, but neither its recorded SHA %s nor the patches of %s..%s are there; check by hand whether it really merged",
		e.TicketID, e.FeatureBranch, recorded, e.SourceRange.Base, e.SourceRange.Tip)
}

// alreadyApplied is the evidence ladder: recorded-SHA reachability, then
// patch-equivalence. A ticket trailer with neither is an AmbiguousMergeError,
// not proof: a re-resolved conflict and a different commit reusing the ticket
// trailer look the same, and picking again could merge it twice. Only trailers
// after the iteration base count (see MergedTicketsSince). An unreadable
// trailer history is inconclusive, not an error: the pick itself still guards
// against a double merging.
func alreadyApplied(d MergeDeps, lp MergeParams) (bool, error) {
	if lp.RecordedSHA != "" {
		reachable, err := d.IsAncestor(lp.FeatureWorktree, lp.RecordedSHA, lp.FeatureBranch)
		if err != nil {
			return false, fmt.Errorf("checking merged commit reachability for ticket %s: %w", lp.TicketID, err)
		}
		if reachable {
			return true, nil
		}
	}
	applied, err := d.PatchesApplied(lp.FeatureWorktree, lp.FeatureBranch, lp.SourceRange.Base, lp.SourceRange.Tip)
	if err != nil {
		return false, fmt.Errorf("checking whether ticket %s is already applied: %w", lp.TicketID, err)
	}
	if applied {
		return true, nil
	}
	names := []string{lp.FeatureBranch}
	if a, ok := tickets.AddressOfPath(lp.TicketPath, lp.TicketID); ok {
		// TicketPath is <scratch dir>/<epic>/issues/<file>.
		scratchDir := filepath.Dir(filepath.Dir(filepath.Dir(lp.TicketPath)))
		epic, err := FindEpic(scratchDir, a.Epic)
		if err != nil {
			return false, fmt.Errorf("reading the epic names of ticket %s: %w", lp.TicketID, err)
		}
		names = EpicNamesOr(epic, a.Epic)
	}
	merged, err := d.MergedTickets(lp.FeatureWorktree, lp.SourceRange.Base, lp.FeatureBranch, names)
	if err != nil || !merged[lp.TicketID] {
		return false, nil
	}
	return false, &AmbiguousMergeError{TicketID: lp.TicketID, FeatureBranch: lp.FeatureBranch, RecordedSHA: lp.RecordedSHA, SourceRange: lp.SourceRange}
}

// stampAppliedMetrics fills in the ticket's frontmatter metrics when commits
// were merged by hand, so a zero actual_cost doesn't read as never merged. The
// merged commit is already trailered, so nothing is amended. A nonzero cost
// means a prior merging stamped it; no recoverable session means nothing to
// stamp.
func stampAppliedMetrics(d MergeDeps, lp MergeParams) (bool, error) {
	if lp.TicketPath == "" || lp.Session.ID == "" {
		return false, nil
	}
	raw, err := os.ReadFile(lp.TicketPath)
	if err != nil {
		return false, fmt.Errorf("reading ticket %s: %w", lp.TicketID, err)
	}
	t, err := schema.ParseTicketFromRaw(string(raw), lp.TicketPath)
	if err != nil {
		return false, fmt.Errorf("parsing ticket %s: %w", lp.TicketID, err)
	}
	if t.TotalTokens != nil {
		return false, nil
	}
	_, ok, err := metrics.WriteMergedMetrics(d.SessionHomes, lp.Session.Agent, lp.Session.Cwd, lp.Session.ID, lp.TicketPath)
	if err != nil {
		return false, fmt.Errorf("writing merged metrics for ticket %s: %w", lp.TicketID, err)
	}
	return ok, nil
}

// alreadyAppliedSHA names the feature-branch commit that holds the ticket's
// change: the recorded SHA, the range's tip, or the tip's patch-equivalent. It
// is empty when none can be named; the SHA is trusted later as the ticket's
// merged commit, so HEAD is no stand-in.
func alreadyAppliedSHA(d MergeDeps, lp MergeParams) (string, error) {
	fail := func(err error) (string, error) {
		return "", fmt.Errorf("naming the already-applied commit of ticket %s on %s: %w", lp.TicketID, lp.FeatureBranch, err)
	}
	if lp.RecordedSHA != "" {
		reachable, err := d.IsAncestor(lp.FeatureWorktree, lp.RecordedSHA, lp.FeatureBranch)
		if err != nil {
			return fail(err)
		}
		if reachable {
			return lp.RecordedSHA, nil
		}
	}
	tip, err := d.RevParse(lp.FeatureWorktree, lp.SourceRange.Tip)
	if err != nil {
		return fail(err)
	}
	// An annotated tag resolves to the tag object, so peel to its commit.
	tip, err = d.RevParse(lp.FeatureWorktree, tip+"^{commit}")
	if err != nil {
		return fail(err)
	}
	reachable, err := d.IsAncestor(lp.FeatureWorktree, tip, lp.FeatureBranch)
	if err != nil {
		return fail(err)
	}
	if reachable {
		return tip, nil
	}
	sha, err := d.PatchMatch(lp.FeatureWorktree, lp.FeatureBranch, lp.SourceRange.Base, tip)
	if err != nil {
		return fail(err)
	}
	return sha, nil
}

// cherryPickCore picks lp.SourceRange onto lp.FeatureWorktree and reports
// whether it stopped on a conflict. On conflict the sequencer state is left
// intact for the caller to resolve or abort; any other failure is returned as
// an error.
func cherryPickCore(d MergeDeps, lp MergeParams) (conflicted bool, err error) {
	pickErr := d.CherryPickRange(lp.FeatureWorktree, lp.SourceRange.Base, lp.SourceRange.Tip)
	if pickErr == nil {
		return false, nil
	}
	inProgress, err := d.CherryPickInProgress(lp.FeatureWorktree)
	if err != nil {
		return false, fmt.Errorf("checking cherry-pick state onto %s: %w", lp.FeatureBranch, err)
	}
	if !inProgress {
		return false, fmt.Errorf("cherry-picking onto %s: %w", lp.FeatureBranch, pickErr)
	}
	return true, nil
}

// mergeTrailerValue is the ticket's canonical address, so identity survives a
// retarget; a ticket outside the tracker layout has none and keeps the legacy
// <featureBranch>/<id> form (MergedTickets reads both).
func mergeTrailerValue(lp MergeParams) string {
	if a, ok := tickets.AddressOfPath(lp.TicketPath, lp.TicketID); ok {
		return a.String()
	}
	return TicketTrailerValue(lp.FeatureBranch, lp.TicketID)
}

// StampMerged writes the ticket's metrics into its frontmatter, then stamps
// HEAD with the ticket trailer — plus the metrics trailers for whatever could
// be measured (see metrics.WriteMergedMetrics) — in a single amend. The ticket
// trailer then goes on every earlier commit of lp.PickStart..HEAD too, so the
// metrics are counted once. The merged SHA is HEAD after that rewrite.
// Metrics are omitted, never fabricated, when no session is recoverable. It is
// also the stamping half of MergeTicket, for a resolved conflict
// (`merge --continue`).
func StampMerged(d MergeDeps, lp MergeParams) (MergeResult, error) {
	m, hasMetrics, err := metrics.WriteMergedMetrics(d.SessionHomes, lp.Session.Agent, lp.Session.Cwd, lp.Session.ID, lp.TicketPath)
	if err != nil {
		return MergeResult{}, fmt.Errorf("writing merged metrics for ticket %s: %w", lp.TicketID, err)
	}

	trailerValue := mergeTrailerValue(lp)
	trailers := []history.Trailer{{Key: TicketTrailerKey, Value: trailerValue}}
	if m.ContextStamped {
		trailers = append(trailers, history.Trailer{Key: TokensTrailerKey, Value: strconv.Itoa(m.ContextWindow)})
	}
	if hasMetrics {
		trailers = append(trailers, history.Trailer{Key: ElapsedTrailerKey, Value: strconv.Itoa(m.ElapsedSeconds) + "s"})
		if m.CostStamped {
			trailers = append(trailers, history.Trailer{Key: CostTrailerKey, Value: tickets.FormatCost(m.Cost)})
		}
	}
	if err := d.AppendTrailers(lp.FeatureWorktree, trailers...); err != nil {
		return MergeResult{}, fmt.Errorf("stamping trailers on merged commit: %w", err)
	}
	if lp.PickStart != "" {
		if err := d.StampTrailerRange(lp.FeatureWorktree, lp.PickStart, trailers[0]); err != nil {
			return MergeResult{}, fmt.Errorf("stamping the ticket trailer on the earlier commits of the pick: %w", err)
		}
	}

	sha, err := d.RevParse(lp.FeatureWorktree, "HEAD")
	if err != nil {
		return MergeResult{}, fmt.Errorf("resolving merged commit on %s: %w", lp.FeatureBranch, err)
	}
	return MergeResult{Outcome: Merged, SHA: sha, TrailerValue: trailerValue, MetricsStamped: hasMetrics}, nil
}
