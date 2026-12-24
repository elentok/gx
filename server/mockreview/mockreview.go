// Package mockreview adds the one mock review ticket of an epic that has a
// "## Mock check".
package mockreview

import (
	"io"
	"log/slog"
	"path/filepath"
	"slices"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/mockresults"
	"github.com/elentok/gx/tickets/oneoff"
	"github.com/elentok/gx/tickets/ticketmove"
	"github.com/elentok/gx/tickets/typedticket"
)

// EnsureAdded adds the mock review ticket to the epic at epicPath when it needs
// one, and reports whether this call added it.
func EnsureAdded(epicPath string) (bool, error) {
	epicPath = filepath.Clean(epicPath)
	epic, unlock, err := ticketmove.LoadLockedEpic(epicPath)
	if err != nil {
		return false, err
	}
	defer unlock()
	if !needsMockReview(*epic) {
		return false, nil
	}
	if err := typedticket.EnsureLocked(*epic, epicPath, io.Discard, typedticket.MockReview()); err != nil {
		return false, err
	}
	return true, nil
}

// Missing reports whether e, as loaded, needs a mock review it does not hold,
// and adds it. The caller must not complete or merge e then, even when another
// caller added the ticket since e was loaded. A failed add holds e too.
func Missing(log *slog.Logger, e tickets.Epic) bool {
	if !needsMockReview(e) {
		return false
	}
	if _, err := EnsureAdded(e.Path); err != nil {
		log.Warn("add mock review", "epic", e.Path, "err", err)
	}
	return true
}

// AddMissing adds the mock review of every epic of loaded that needs one, and
// the verify tickets its fixes owe.
func AddMissing(log *slog.Logger, loaded map[string][]tickets.Epic) {
	for _, epics := range loaded {
		for _, e := range epics {
			Missing(log, e)
			addFixVerifies(log, e)
		}
	}
}

// needsMockReview runs on every rescan of every epic, so the fixture question,
// which reads the project file and runs git, comes last: only an epic that
// would otherwise get a review pays for it.
func needsMockReview(e tickets.Epic) bool {
	projectDir := filepath.Dir(e.Path)
	if !e.MergedAt.IsZero() || !e.CompletedAt.IsZero() || !e.HoldsLoopWork() || oneoff.IsOneOffEpic(e) ||
		filepath.Base(projectDir) == filepath.Base(tickets.ArchiveDir("")) {
		return false
	}
	if slices.ContainsFunc(e.Tickets, tickets.Ticket.IsMockReview) ||
		!slices.ContainsFunc(e.Tickets, func(t tickets.Ticket) bool {
			return len(mockmisses.Units(projectDir, t.Body)) > 0
		}) {
		return false
	}
	// An error means not exempt: the review then says what is wrong.
	exempt, err := mockresults.NoFixture(projectDir)
	return err != nil || !exempt
}
