package ticketspublish

import (
	"errors"
	"fmt"
	"slices"

	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketspec"
)

// publishPreWriteChecks run in order over the rendered plan before the first
// write; each returns the failures it found. Later checks (lint, advisories)
// are added here.
var publishPreWriteChecks = []func(*publishPlan) []error{
	checkRenderedTickets,
	checkBodies,
	checkFileOverlap,
	checkUnorderedRefs,
}

// checkUnorderedRefs refuses a body that names a sibling it is not blocked by.
func checkUnorderedRefs(p *publishPlan) []error {
	var errs []error
	for _, r := range p.unorderedRefs() {
		errs = append(errs, fmt.Errorf("%s: body refers to {{%s}}, which does not block it; add %s to blocked_by or pass --allow-unordered-refs", r.From, r.To, r.To))
	}
	return errs
}

// checkFileOverlap refuses a new ticket that could run at the same time as
// another that edits the same file, unless --allow-file-overlap.
func checkFileOverlap(p *publishPlan) []error {
	if p.AllowFileOverlap {
		return nil
	}
	var added []ticketspec.NewTicket
	for _, t := range p.Tickets {
		added = append(added, ticketspec.NewTicket{Name: t.Slug, ID: t.ID, Type: t.Type, Body: t.Body, BlockedBy: t.BlockedBy})
	}
	return ticketspec.NewTicketOverlaps(p.EpicPath, p.Existing, added...)
}

// checkBodies applies the per-body checks that `draft submit` also runs. Claim
// misses are left to the claim lint report, and unordered refs to
// checkUnorderedRefs. --allow-check-misses skips the shape and group checks
// only. Empty parts refuse only a drafted ticket.
func checkBodies(p *publishPlan) []error {
	var errs []error
	for _, t := range p.Tickets {
		fail := func(format string, a ...any) {
			errs = append(errs, fmt.Errorf("%s: "+format, append([]any{t.Slug}, a...)...))
		}
		if t.Report.Marker {
			fail("%s", ticketspec.MarkerProblem)
		}
		if p.Ctx.Drafted[t.Slug] {
			for _, miss := range t.Report.Empty {
				fail("%s", miss)
			}
		}
		for _, miss := range t.Report.Mock {
			fail("%s", miss)
		}
		if p.AllowCheckMisses {
			continue
		}
		for _, miss := range slices.Concat(t.Report.Shape, t.Report.Group) {
			fail("%s (--allow-check-misses publishes anyway)", miss)
		}
	}
	return errs
}

// checkHandIns refuses a drafted manifest while a ticket of it is not written.
// With allowClaimMisses a refused ticket passes when the claim lint is all that
// refuses its current body. A manifest with no progress file is not gated.
func checkHandIns(manifestPath string, progress ticketspec.Progress, checker ticketspec.BodyChecker, allowClaimMisses bool) error {
	var errs []error
	for _, row := range progress.Tickets {
		i := slices.IndexFunc(checker.Entries, func(e ticketspec.ManifestEntry) bool { return e.Slug == row.Slug })
		if i < 0 || row.State == ticketspec.ProgressWritten {
			continue
		}
		if row.State == ticketspec.ProgressRefused && allowClaimMisses && checker.Check(checker.Entries[i]).ClaimMissesOnly() {
			continue
		}
		errs = append(errs, fmt.Errorf("%s: %s; hand it in with `gx tickets draft submit` (manifest %s)", row.Slug, row.State, manifestPath))
	}
	return errors.Join(errs...)
}

// checkRenderedTickets runs the ticket validation of `gx tickets validate` over
// each rendered ticket, in memory.
func checkRenderedTickets(p *publishPlan) []error {
	var errs []error
	for _, t := range p.Tickets {
		if _, err := schema.ParseTicketFromRaw(string(t.Open), t.Path); err != nil {
			errs = append(errs, err)
		}
	}
	return errs
}
