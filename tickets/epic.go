package tickets

import (
	"cmp"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/elentok/gx/tickets/schema"
	sliceslist "github.com/elentok/gx/tickets/slices"
)

// KindMap is the ticket.md `kind:` of a wayfinder map epic. A map epic is
// hand-driven: its tickets are decisions a person resolves, so the scheduler
// never runs it and `tickets set` may claim and close its tickets directly.
const KindMap = "map"

// KindBacklog is the ticket.md `kind:` of a backlog epic: it holds follow-ups that
// need deciding and never runs a Design. Its kind never changes.
const KindBacklog = "backlog"

// KindInitiative is the ticket.md `kind:` of an initiative epic: it groups maps
// and is never scheduled or queued. Its kind never changes.
const KindInitiative = "initiative"

// KindLoop is the ticket.md `kind:` of an epic the scheduler runs.
const KindLoop = "loop"

// MaxBacklogs is the most live backlog epics one project may have.
const MaxBacklogs = 12

// BacklogNames lists the live backlog epics under projectDir; dot directories such
// as .archive are skipped. A missing projectDir has none.
func BacklogNames(projectDir string) ([]string, error) {
	entries, err := os.ReadDir(projectDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && IsBacklogEpic(filepath.Join(projectDir, e.Name())) {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

// The epics a person files follow-ups into, live and archived. Neither is
// schedulable work, so neither can be queued.
const (
	FollowUpsEpic         = "follow-ups"
	ArchivedFollowUpsEpic = "follow-ups-archived"
)

// ReadyFollowUpsEpic is the name of a project's first Ready epic.
const ReadyFollowUpsEpic = "ready-follow-ups"

// QueueRefusal is why an epic's name or status rules out queueing it; the
// server and the TUI share it.
type QueueRefusal string

const (
	QueueRefusalNone      QueueRefusal = ""
	QueueRefusalFollowUps QueueRefusal = "follow-ups"
	QueueRefusalNotOpen   QueueRefusal = "not-open"
)

// QueueRefusal returns why the epic's name or status rules out queueing it,
// or QueueRefusalNone. It does not look at tickets, merge state or the queue.
func (e Epic) QueueRefusal() QueueRefusal {
	// In server mode the TUI's Name is a "project:epic" address.
	name := e.Name
	if i := strings.LastIndex(name, ":"); i >= 0 {
		name = name[i+1:]
	}
	switch {
	case name == FollowUpsEpic || name == ArchivedFollowUpsEpic:
		return QueueRefusalFollowUps
	case schema.Status(strings.ToLower(strings.TrimSpace(e.Status))) != schema.StatusOpen:
		return QueueRefusalNotOpen
	}
	return QueueRefusalNone
}

// IsMapEpic reports whether the epic at epicPath is a wayfinder map, without
// loading its tickets: its ticket.md says kind: map.
func IsMapEpic(epicPath string) bool { return LoadEpicTicketMD(epicPath).IsMap }

// IsBacklogEpic reports whether the epic at epicPath is a backlog, without loading
// its tickets: its ticket.md says kind: backlog.
func IsBacklogEpic(epicPath string) bool { return LoadEpicTicketMD(epicPath).IsBacklog }

// IsInitiativeEpic reports whether the epic at epicPath is an initiative, without
// loading its tickets: its ticket.md says kind: initiative.
func IsInitiativeEpic(epicPath string) bool { return LoadEpicTicketMD(epicPath).IsInitiative }

// LoadEpicTicketMD reads the epic at epicPath's ticket.md, without loading
// its tickets.
func LoadEpicTicketMD(epicPath string) Epic {
	epic, _ := ReadEpicTicketMD(epicPath)
	return epic
}

// ReadEpicTicketMD is LoadEpicTicketMD that returns the read error too; a
// missing file wraps fs.ErrNotExist.
func ReadEpicTicketMD(epicPath string) (epic Epic, err error) {
	epic.Path = epicPath
	err = loadEpicTicketMD(&epic)
	return
}

// Epic is one immediate subdirectory of `.scratch/`. Discovery is dumb: an
// epic is counted regardless of which files exist inside it (ticket.md,
// spec.md, only issues/, or nothing yet).
type Epic struct {
	Name      string
	Path      string
	IsMap     bool // a wayfinder map: ticket.md says kind: map
	IsBacklog bool // a backlog: ticket.md says kind: backlog
	// IsInitiative: ticket.md says kind: initiative.
	IsInitiative bool
	// Initiative and Milestone are a map's optional ticket.md fields.
	Initiative string
	Milestone  string
	Body       string // ticket.md's body
	Tickets    []Ticket

	// HasTicketMD is true when the epic has its ticket.md entry file, whose
	// frontmatter supplies Status, BlockedBy, Base and timing. An epic
	// without one fails ValidateProject.
	HasTicketMD bool
	Status      string
	BlockedBy   []string
	Base        string
	AutoMerge   *bool // auto_merge; nil inherits the project's auto-ff-merge

	// UnreleasedBlockers are the bare names of the epics in BlockedBy that
	// still block, in blocked_by order; InvalidBlockers are the stored refs
	// that do not resolve (a ticket ref, a deleted, map or other-project
	// epic). Both are set in memory by resolveEpicHold.
	UnreleasedBlockers []string
	InvalidBlockers    []string

	// StartedAt and CompletedAt come from ticket.md's frontmatter; zero when
	// it doesn't set the field.
	StartedAt   time.Time
	CompletedAt time.Time
	// CreatedAt is when the epic was created; zero on an epic that predates
	// the field and hasn't been migrated.
	CreatedAt time.Time
	// MergedAt is when the epic's branch merged into its target; a Merged epic
	// is one with it set.
	MergedAt time.Time
	// PRNumber and PRURL name the epic's pull request; zero until stamped.
	PRNumber int
	PRURL    string
	// ReadyFollowUps marks a Ready epic. RemovableBlockers are the BlockedBy
	// entries gx added, so it removes only those.
	ReadyFollowUps    bool
	RemovableBlockers []string
	// ArchivedAt, ArchivedWorkspace and BranchName are server-stamped. Zero
	// means never archived, no stored workspace, or never renamed. On a Design
	// pair they live on the Design and apply to both halves.
	ArchivedAt        time.Time
	ArchivedWorkspace string
	BranchName        string
	// RangeBase and RangeTip are the full SHAs of the Epic range, stamped
	// together with MergedAt. Both empty means no recorded range; equal and
	// non-empty is the stamped empty range of an epic with no commits.
	RangeBase string
	RangeTip  string
	// QueuedAt is when the epic was first added to the queue; zero on an epic
	// queued before the field existed.
	QueuedAt time.Time
	// DesignStartedAt is when a map's first design session opened; zero on a map
	// designed before the field existed, which is never backfilled.
	DesignStartedAt time.Time
	// The stats fields come from ticket.md's frontmatter. The pointers read nil
	// when unstamped, so a stamped zero differs from no stamp; ActualCost is
	// stamped whenever TotalTokens is.
	LinesAdded   *int
	LinesRemoved *int
	TotalTokens  *int64
	ActualCost   float64
	HadCodex     bool
	Friction     *schema.FrictionSummary
	// MergeBlockKind and MergeBlockReason are why the last merge paused the epic;
	// the merge step clears both before it decides. A stored reason with no kind
	// loads as needs-rebase.
	MergeBlockKind   string
	MergeBlockReason string
	MergeBlockFiles  []string // every file a dirty-trunk pause names; the reason text caps it
	// RebaseState, RebaseReason and RebasePush are gx-written; empty means no rebase.
	RebaseState, RebaseReason, RebasePush string
	// TrunkFastForwardedAt is when "Stash, merge and restore" fast-forwarded the
	// target. It is not MergedAt: the epic merges for good once its trunk-conflict
	// ticket is done. TrunkConflictBackup and TrunkConflictFiles name the backup
	// ref and the files that ticket resolves.
	TrunkFastForwardedAt time.Time
	TrunkConflictBackup  string
	TrunkConflictFiles   []string
	MergeTarget          string // the branch the epic merges into; only a server snapshot sets it

	// The evolve fields come from ticket.md's frontmatter; zero when unset.
	EvolvedAt              time.Time
	EvolveSkipped          bool
	EvolveTicket           string // address of the epic's evolve ticket
	DestinationUnconfirmed bool
	DesignStep             string // the Progress step a map has reached; empty on a loop epic and an unmigrated map
	// DesignGxVersion is the gx version a Design's numbers were first saved by,
	// and DesignStepStats those numbers; empty and nil when never saved.
	DesignGxVersion string
	DesignStepStats *schema.DesignStepStats
	ImplStepStats   schema.ImplStepStats // splits a loop epic's done tickets by implementation part
	// DesignWriterStats and DesignFaults are saved with them.
	DesignWriterStats schema.DesignWriterStats
	DesignFaults      *schema.DesignFaults
	// DesignBuildCost is the cost per implementation ticket of building the
	// Design, nil when no ticket's sessions could be read.
	DesignBuildCost *float64
	// Slices is a Design's ordered Slice list (the `slices:` key). Read it
	// through package slices, which ignores it on a Design that is not a map.
	Slices     []sliceslist.Entry
	Planned    []sliceslist.Entry `json:"-"` // the draft manifest's Slice records, filled by the loaders
	PlannedErr string             `json:"-"` // the manifest's read or parse error; ValidateProject reports it
	// ListedBranch is the branch a Design's list stores for this epic; the loader stamps it.
	ListedBranch string

	// FrontmatterErrs holds ticket.md field values that failed to parse, each
	// prefixed with its field name; ValidateProject reports them.
	FrontmatterErrs []string

	// cache holds lookups derived from Tickets; only the loader sets it (see
	// epicCache).
	cache *epicCache
}

// Branch is the epic's effective git branch: branch_name when set, else its
// name. A rename keeps the branch.
func (e Epic) Branch() string {
	if e.BranchName != "" {
		return e.BranchName
	}
	return e.Name
}

// SliceBranch is the listed branch of a Slice, else Branch.
func (e Epic) SliceBranch() string { return cmp.Or(e.ListedBranch, e.Branch()) }

// DesignBranch is the branch of a Design's design half.
func DesignBranch(design Epic) string { return design.Branch() + "-design" }

// WithTickets returns a copy of e holding ts and no cache, so every lookup
// reads ts as it stands. A caller that edits ts in place (a
// status flip in a plan simulation) uses it, because a cache holds Ticket
// values and would keep serving the old ones.
func (e Epic) WithTickets(ts []Ticket) Epic {
	e.Tickets = ts
	e.cache = nil
	return e
}

// TotalCount is the epic's total ticket count.
func (e Epic) TotalCount() int {
	return len(e.Tickets)
}

// HoldsLoopWork reports whether the epic's tickets are loop work: false for a
// wayfinder map (resolved by hand), a backlog (follow-ups) and an initiative.
func (e Epic) HoldsLoopWork() bool {
	return !e.IsMap && !e.IsPlanEpic()
}

// DirtyTrunkSuperseded reports whether a stored dirty-trunk block no longer
// counts: the epic has a pull request, so the person merges on GitHub.
func (e Epic) DirtyTrunkSuperseded() bool {
	return e.PRNumber != 0 && e.MergeBlockKind == string(schema.PauseDirtyTrunk)
}

// IsPlanEpic reports whether the epic is a backlog or an initiative: planning
// containers that are no loop epic and no design.
func (e Epic) IsPlanEpic() bool {
	return e.IsBacklog || e.IsInitiative
}

// IsCharting: a map whose Design has not started past the chart step.
func (e Epic) IsCharting() bool {
	return e.IsMap && (e.DesignStep == "" || e.DesignStep == string(schema.StepChart))
}

// OpenTicketCount is how many tickets are open or draft as rendered: a ticket
// blocked on another is not open. Start Design needs at least one.
func (e Epic) OpenTicketCount() int {
	n := 0
	for _, t := range e.Tickets {
		if st := e.RenderedStatus(t); st == StatusOpen || st == StatusDraft {
			n++
		}
	}
	return n
}

// OpenCount is how many of the epic's tickets are not done — a ticket
// rendering as waiting-for-children (see Epic.RenderedStatus) counts as open
// here too, since its fork subtree is still outstanding work.
func (e Epic) OpenCount() int {
	open := 0
	for _, t := range e.Tickets {
		if !e.RenderedStatus(t).Terminal() {
			open++
		}
	}
	return open
}

// DoneCount is how many of the epic's tickets are done.
func (e Epic) DoneCount() int {
	return e.TotalCount() - e.OpenCount()
}

// CompletionDuration returns the epic's wall-clock span from ticket.md's
// started_at to completed_at, and whether both are set — an epic missing
// either (not yet done, or predating this feature) reports ok=false.
func (e Epic) CompletionDuration() (duration time.Duration, ok bool) {
	if e.StartedAt.IsZero() || e.CompletedAt.IsZero() {
		return 0, false
	}
	return e.CompletedAt.Sub(e.StartedAt), true
}

// AllDone reports whether every one of the epic's tickets is done. A
// zero-ticket epic is not considered "all done" — it starts expanded, not
// collapsed, since "nothing here yet" is distinct from "everything closed".
func (e Epic) AllDone() bool {
	if len(e.Tickets) == 0 {
		return false
	}
	return e.OpenCount() == 0
}
