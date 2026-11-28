package ticketmigrate

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// MigrationResult is Migrate's report, in Path-sorted order. A nil Changes
// means scratchRoot was already fully in the post-refactor shape.
type MigrationResult struct {
	Changes []tickets.MigrationChange
}

// migratedTicketFile is one on-disk ticket file's before/after state, tracked
// while Migrate walks scratchRoot so nothing is written until every file has
// been computed and validated.
type migratedTicketFile struct {
	path      string
	body      string
	newTicket schema.Ticket
	notes     []string
	// inMapEpic keeps an old needs-answer / needs-repair status as stored.
	inMapEpic bool
	// mtime is the collect-time fallback for claimed_at and done_at, kept so
	// the locked re-run uses the same value.
	mtime time.Time
}

// Migrate rewrites every ticket under scratchRoot into the post-refactor
// frontmatter shape: it drops the retired `children` field (trusting each
// ticket's own `parent` edge instead — see migrateTicket), drops a
// `blocked_by` entry naming the ticket's own parent, stamps an explicit
// `status` on any ticket that omits one, and maps the three retiring status
// values onto their replacements.
//
// The whole tracker root is one transaction: every ticket's migrated result
// is computed and validated — including, via Epic.ValidateParentGraph, every
// epic's parent graph — before anything is written. If any part of the
// result would be invalid, nothing is written and the returned error names
// what failed. A ticket whose migration is a no-op is left byte-identical: a
// second run over an already-migrated tree reports no changes and writes
// nothing.
//
// The epics under scratchRoot's ".archive/" are migrated in the same
// transaction: the store backfills read archived tickets too, and one
// retired value there would otherwise fail the whole migrate run. Archived
// tickets never fall back to the file's mtime for claimed_at and done_at:
// archiving and earlier migrations rewrote those files, so the mtime is a
// recent day, not the day the work happened.
func Migrate(scratchRoot string) (MigrationResult, error) {
	var epics []tickets.Epic
	var files []migratedTicketFile
	if err := collectMigration(scratchRoot, false, &epics, &files); err != nil {
		return MigrationResult{}, err
	}
	archive := tickets.ArchiveDir(scratchRoot)
	if _, err := os.Stat(archive); err == nil {
		if err := collectMigration(archive, true, &epics, &files); err != nil {
			return MigrationResult{}, err
		}
	}

	if err := validateMigration(files, epics); err != nil {
		return MigrationResult{}, err
	}

	return writeMigration(files)
}

// collectMigration computes the migrated state of every ticket in the epics
// directly under root, appending to epics and files. It writes nothing.
// archived drops the mtime fallback for claimed_at and done_at.
func collectMigration(root string, archived bool, epics *[]tickets.Epic, files *[]migratedTicketFile) error {
	entries, err := os.ReadDir(root)
	if err != nil {
		return fmt.Errorf("reading tracker root %s: %w", root, err)
	}

	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}

		epicPath := filepath.Join(root, entry.Name())
		issuesDir := filepath.Join(epicPath, "issues")
		issueEntries, err := os.ReadDir(issuesDir)
		if err != nil {
			continue
		}

		epic := tickets.Epic{Name: entry.Name(), Path: epicPath}
		isMap := tickets.IsMapEpic(epicPath)

		for _, issueEntry := range issueEntries {
			if issueEntry.IsDir() {
				continue
			}
			number, identifier, title, ok := tickets.ParseTicketFilename(issueEntry.Name())
			if !ok {
				continue
			}

			ticketPath := filepath.Join(issuesDir, issueEntry.Name())
			raw, err := os.ReadFile(ticketPath)
			if err != nil {
				return fmt.Errorf("reading %s: %w", ticketPath, err)
			}

			old, err := schema.ParseTicketRaw(string(raw), ticketPath)
			if err != nil {
				return fmt.Errorf("parsing %s: %w", ticketPath, err)
			}
			info, err := issueEntry.Info()
			if err != nil {
				return fmt.Errorf("stat %s: %w", ticketPath, err)
			}
			mtime := info.ModTime().UTC()
			if archived {
				mtime = time.Time{}
			}
			newTicket, notes := migrateTicket(old, mtime)

			*files = append(*files, migratedTicketFile{
				path:      ticketPath,
				body:      schema.ParseBody(string(raw)),
				newTicket: newTicket,
				notes:     notes,
				inMapEpic: isMap,
				mtime:     mtime,
			})

			epic.Tickets = append(epic.Tickets, tickets.Ticket{
				Number:     number,
				Identifier: identifier,
				Title:      title,
				Path:       ticketPath,
				Type:       string(newTicket.Type),
				BlockedBy:  tickets.IDsToStrings(newTicket.BlockedBy),
				Parent:     tickets.IDToStringPtr(newTicket.Parent),
				Status:     string(newTicket.Status),
			})
		}

		*epics = append(*epics, epic)
	}
	return nil
}

// validateMigration checks every file's migrated ticket via schema.Validate
// and every epic's migrated parent graph via Epic.ValidateParentGraph,
// joining every failure so a caller sees the whole picture at once rather
// than stopping at the first bad file.
func validateMigration(files []migratedTicketFile, epics []tickets.Epic) error {
	var errs []error
	for _, f := range files {
		if err := schema.Validate(f.newTicket); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", f.path, err))
		}
	}
	for _, epic := range epics {
		if err := epic.ValidateParentGraph(); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", epic.Path, err))
		}
	}
	return errors.Join(errs...)
}

// beforeMigrationWrite runs between the collect/validate pass and the locked
// write pass. Tests use it to land a concurrent write in that window.
var beforeMigrationWrite func()

// writeMigration writes only the files that actually changed (non-empty
// notes) — a file migrateTicket left untouched keeps its exact original
// bytes rather than being rewritten to a byte-identical copy.
//
// The collect pass read the files without a lock, so by now they may be
// stale. Every changed file is locked in path order (a lock timeout fails
// the run before anything is written), then re-read, re-migrated and
// re-validated under its lock, and only then are all of them written.
func writeMigration(files []migratedTicketFile) (MigrationResult, error) {
	if beforeMigrationWrite != nil {
		beforeMigrationWrite()
	}
	var changed []migratedTicketFile
	for _, f := range files {
		if len(f.notes) > 0 {
			changed = append(changed, f)
		}
	}
	sort.Slice(changed, func(i, j int) bool { return changed[i].path < changed[j].path })

	unlock, err := lockAll(changed)
	if err != nil {
		return MigrationResult{}, err
	}
	defer unlock()

	pending, err := prepareWrites(changed)
	if err != nil {
		return MigrationResult{}, err
	}

	var result MigrationResult
	for _, p := range pending {
		if err := fsutil.WriteFileAtomic(p.path, p.out); err != nil {
			return MigrationResult{}, fmt.Errorf("writing %s: %w", p.path, err)
		}
		result.Changes = append(result.Changes, tickets.MigrationChange{Path: p.path, Notes: p.notes})
	}
	return result, nil
}

// lockAll locks every file in the given order. The returned func releases them
// all; on an error nothing stays locked.
func lockAll(files []migratedTicketFile) (func(), error) {
	var unlocks []func()
	unlockAll := func() {
		for _, unlock := range unlocks {
			unlock()
		}
	}
	for _, f := range files {
		unlock, err := schema.LockTicket(f.path)
		if err != nil {
			unlockAll()
			return nil, err
		}
		unlocks = append(unlocks, unlock)
	}
	return unlockAll, nil
}

type pendingWrite struct {
	path  string
	out   []byte
	notes []string
}

// prepareWrites re-reads, re-migrates and re-validates every file, and returns
// the bytes to write for those that still need a change. The caller holds the
// files' locks.
func prepareWrites(files []migratedTicketFile) ([]pendingWrite, error) {
	var pending []pendingWrite
	var errs []error
	for _, f := range files {
		raw, err := os.ReadFile(f.path)
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", f.path, err)
		}
		old, err := schema.ParseTicketRaw(string(raw), f.path)
		if err != nil {
			return nil, fmt.Errorf("parsing %s: %w", f.path, err)
		}
		fresh, notes := migrateTicket(old, f.mtime)
		if err := schema.Validate(fresh); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", f.path, err))
			continue
		}
		if len(notes) == 0 {
			continue
		}
		marshal := schema.MarshalTicket
		if f.inMapEpic {
			marshal = schema.MarshalTicketUnshimmed
		}
		out, err := marshal(fresh, schema.ParseBody(string(raw)))
		if err != nil {
			return nil, fmt.Errorf("marshaling %s: %w", f.path, err)
		}
		pending = append(pending, pendingWrite{path: f.path, out: out, notes: notes})
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return pending, nil
}

// The retired status values, named here rather than in schema: they are no
// longer members of the status enum, and migration is the only code left
// that has to recognize them at all.
const (
	legacyStatusNeedsTriage    schema.Status = "needs-triage"
	legacyStatusReadyForAgent  schema.Status = "ready-for-agent"
	legacyStatusReadyForHuman  schema.Status = "ready-for-human"
	legacyStatusNeedsInfo      schema.Status = "needs-info"
	legacyStatusNeedsAttention schema.Status = "needs-attention"
	legacyStatusSuperseded     schema.Status = "superseded"
)

// migratedStatusOf maps the status values the lifecycle-refactor and
// no-silent-stalls contractions retire onto their replacements, and stamps
// "open" onto a ticket that omits status: entirely (today, a missing
// status: silently reads as open — see tickets.openStatuses — which is
// also a way around draft for a hand-authored empty file; requiring
// status: explicit is what makes the coming contraction safe). Every other
// status passes through unchanged.
func migratedStatusOf(s schema.Status) schema.Status {
	switch s {
	case "":
		return schema.StatusOpen
	case legacyStatusReadyForAgent:
		return schema.StatusOpen
	case legacyStatusNeedsTriage:
		return schema.StatusDraft
	case legacyStatusReadyForHuman:
		// "Handed back to a human" is exactly what a pause for an answer covers;
		// mapping to open would let the orchestrator re-claim a ticket that
		// was deliberately handed back.
		return schema.StatusLegacyAnswer
	case legacyStatusNeedsInfo:
		return schema.StatusLegacyAnswer
	case legacyStatusNeedsAttention:
		return schema.StatusLegacyRepair
	case legacyStatusSuperseded:
		return schema.StatusDone
	default:
		return s
	}
}

// migrateTicket returns old rewritten into the post-refactor shape, plus a
// note per field it actually changed. A nil notes slice means old already
// matched the new shape, the signal writeMigration uses to leave the file
// untouched. It takes the raw parse rather than the typed ticket because the
// retired children field no longer has a home on schema.Ticket: a rewrite
// drops it on its own, and migration's only remaining job is to notice the
// field was there and report it.
//
// Dropping children unconditionally — rather than trying to reconcile it
// against Parent — is the fix for the malformed-fork-chain gotcha (a fork
// root listing both its direct fork and that fork's own child): Parent is
// the edge every other consumer (Epic.ValidateParentGraph,
// Epic.UnresolvedBlockers) already treats as authoritative, so discarding
// children never loses information a correct graph needs.
func migrateTicket(old schema.RawTicket, mtime time.Time) (schema.Ticket, []string) {
	out := old.Ticket
	var notes []string

	if old.HasChildren {
		notes = append(notes, "children removed")
	}

	if old.HasLegacyFinishedAt {
		notes = append(notes, "finished_at renamed to iteration_finished_at")
	}

	if out.Parent != nil && len(out.BlockedBy) > 0 {
		var kept []schema.TicketID
		for _, b := range out.BlockedBy {
			if b == *out.Parent {
				notes = append(notes, fmt.Sprintf("blocked_by: removed self-parent entry %q", b))
				continue
			}
			kept = append(kept, b)
		}
		out.BlockedBy = kept
	}

	// superseded carried nothing that done plus commitless does not, so it
	// becomes exactly that.
	if out.Status == legacyStatusSuperseded && !out.Commitless {
		out.Commitless = true
		notes = append(notes, "commitless: true")
	}

	if migrated := migratedStatusOf(out.Status); migrated != out.Status {
		from := string(out.Status)
		if from == "" {
			from = "(missing)"
		}
		notes = append(notes, fmt.Sprintf("status: %s -> %s", from, migrated))
		out.Status = migrated
	}

	return backfillStatusTimes(out, notes, mtime)
}

// backfillStatusTimes stamps claimed_at and done_at on a ticket that reached
// those states before gx recorded them. Sources, best first: done_at from
// completed_at or iteration_finished_at; claimed_at from
// iteration_finished_at; both fall back to the file's mtime. An open, draft or
// cancelled ticket gets neither field.
func backfillStatusTimes(t schema.Ticket, notes []string, mtime time.Time) (schema.Ticket, []string) {
	switch t.Status {
	case schema.StatusOpen, schema.StatusDraft, schema.StatusCancelled:
		return t, notes
	}
	if done := firstNonZero(t.CompletedAt, t.IterationFinishedAt, mtime); t.Status == schema.StatusDone && t.DoneAt.IsZero() && !done.IsZero() {
		t.DoneAt = done
		notes = append(notes, "done_at backfilled")
	}
	if claimed := firstNonZero(t.IterationFinishedAt, mtime); t.ClaimedAt.IsZero() && !claimed.IsZero() {
		t.ClaimedAt = claimed
		notes = append(notes, "claimed_at backfilled")
	}
	return t, notes
}

func firstNonZero(times ...time.Time) time.Time {
	for _, tm := range times {
		if !tm.IsZero() {
			return tm
		}
	}
	return time.Time{}
}
