package ticketspublish

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	designslices "github.com/elentok/gx/tickets/slices"
	"github.com/elentok/gx/tickets/ticketmove"
	"github.com/elentok/gx/tickets/ticketspec"
)

// publishedTicket is one row of publish's output.
type publishedTicket struct {
	Slug    string `json:"slug"`
	Address string `json:"address"`
	Window  int    `json:"window"`
	Deleted bool   `json:"deleted,omitempty"`
}

// plannedTicket is a manifest entry rendered in memory: its ID, path and the
// bytes of both the draft file written first and the open file written last.
type plannedTicket struct {
	publishedTicket
	ID        string
	Path      string
	Type      string
	Body      string
	BlockedBy []schema.TicketID
	// Report is the per-body checks of the body as written.
	Report ticketspec.BodyReport
	Draft  []byte
	Open   []byte
	// Record is this ticket's row of the publish record.
	Record ticketspec.PublishedRow
}

// publishOptions are publish's boolean flags.
type publishOptions struct {
	DryRun, JSON                                         bool
	AllowClaimMisses, AllowCheckMisses, AllowFileOverlap bool
	AllowUnorderedRefs                                   bool
}

type publishPlan struct {
	EpicPath string
	// Existing are the tickets the epic held before this publish.
	Existing []tickets.Ticket
	// Tickets are the missing ones, the only ones checked and written.
	Tickets []plannedTicket
	// Rows is the output table: every manifest entry.
	Rows []publishedTicket
	// Lint is the missing entries as the claim lint reads them.
	Lint []ticketspec.LintEntry
	// LintOthers are every entry of a split, so that Lint resolves the blockers
	// of an earlier Slice, written or not.
	LintOthers       []ticketspec.LintEntry
	ManifestPath     string
	Record           ticketspec.Published
	AllowCheckMisses bool
	AllowFileOverlap bool
	// EpicKey is "project:epic", as the publish record names it.
	EpicKey string
	// Keys are the EpicKey of every epic of the publish.
	Keys []string
	// Unopened are the written tickets whose row does not say opened.
	Unopened []unopenedTicket
	// Drafted holds the slugs of the manifest's progress file.
	Drafted map[string]bool
	// UnorderedRefs is empty under --allow-unordered-refs.
	UnorderedRefs []ticketspec.UnorderedRef
}

// resolveFrom turns a manifest `from:` address into its canonical form, or
// refuses it when it is not a draft/open follow-up of the target's project.
// promoted reports a closed one that this publish promoted, which is accepted.
type resolveFrom func(addr string) (canon string, promoted bool, err error)

// followUpResolver is the resolveFrom of project: every address must name a
// ticket in that project's follow-ups epic.
func followUpResolver(d Deps, cwd, project, projectDir, manifestPath string) resolveFrom {
	return func(addr string) (string, bool, error) {
		a, at, err := ticketref.Locate(d.Dirs(), cwd, addr)
		if err != nil {
			return "", false, fmt.Errorf("from %q: %w", addr, err)
		}
		refusal := at.FollowedRefusal(a)
		closed := refusal != nil || !isUnclosed(at.Ticket.Status)
		if closed && a.Project == project && a.Epic == tickets.FollowUpsEpic {
			ours, err := promotedByRecord(projectDir, manifestPath, a)
			if err != nil || ours {
				return a.String(), ours, err
			}
		}
		if refusal != nil {
			return "", false, fmt.Errorf("from %q: %w", addr, refusal)
		}
		a = at.Addr
		switch {
		case a.Project != project:
			return "", false, fmt.Errorf("from %q: follow-up is in project %q, not %q", addr, a.Project, project)
		case a.Epic != tickets.FollowUpsEpic:
			return "", false, fmt.Errorf("from %q: not a ticket of a %s epic", addr, tickets.FollowUpsEpic)
		case closed:
			return "", false, fmt.Errorf("from %q: follow-up is %s; want draft or open", addr, at.Ticket.Status)
		}
		return a.String(), false, nil
	}
}

func (p *publishPlan) paths() []string {
	out := make([]string, len(p.Tickets))
	for i, t := range p.Tickets {
		out[i] = t.Path
	}
	return out
}

// remove deletes the plan's ticket files and their record rows, so a retry
// assigns the same IDs.
func (p *publishPlan) remove() {
	if record, err := ticketspec.ReadPublished(p.ManifestPath); err == nil {
		p.Record = record
	}
	for _, t := range p.Tickets {
		_ = os.Remove(t.Path)
		p.Record.Remove(t.Record.Epic, t.Slug)
	}
	_ = ticketspec.WritePublished(p.ManifestPath, p.Record)
}

// record sets the state of the given tickets' rows in one write.
func (p *publishPlan) record(state string, planned ...plannedTicket) error {
	for _, t := range planned {
		row := t.Record
		row.State = state
		p.Record.Remove(row.Epic, row.Slug)
		p.Record.Tickets = append(p.Record.Tickets, row)
	}
	return ticketspec.WritePublished(p.ManifestPath, p.Record)
}

// planScope places one epic's plan in its publish.
type planScope struct {
	// Design is the Design of the address published into.
	Design string
	// Slice is the manifest `slice` of the entries planned; 0 takes every entry.
	Slice int
	// Keys are the "project:epic" of every epic this publish writes.
	Keys []string
	// Earlier are the rows of the Slices before this one, by slug.
	Earlier map[string]publishedTicket
	// Ranks maps a manifest `slice` number to its Slice in publish order, which
	// the Design's list sets. Nil keeps the manifest numbers.
	Ranks map[int]int
}

// rank renumbers entries read from the manifest into publish order.
func (s planScope) rank(entries []ticketspec.ManifestEntry) {
	if s.Ranks == nil {
		return
	}
	for i, e := range entries {
		if r, ok := s.Ranks[e.Slice]; ok {
			entries[i].Slice = r
		}
	}
}

func (s planScope) holds(e ticketspec.ManifestEntry) bool { return s.Slice == 0 || e.Slice == s.Slice }

// planPublish reads and checks the manifest against the epic's current tickets
// and renders every ticket, assigning IDs in manifest order and stamping
// {{commit}} with commit. Nothing is written.
func planPublish(epicPath, manifestPath, commit string, opts publishOptions, scope planScope, epic tickets.Epic, resolve resolveFrom, env ticketspec.LintEnv) (*publishPlan, error) {
	canon := func(addr string) string {
		if c, _, err := resolve(addr); err == nil {
			return c
		}
		return addr
	}
	entries, err := ticketspec.LoadBodies(manifestPath)
	if err != nil {
		return nil, err
	}
	scope.rank(entries)
	others := map[string]bool{}
	var otherEntries []ticketspec.ManifestEntry
	for _, e := range entries {
		if !scope.holds(e) {
			others[e.Slug] = true
			otherEntries = append(otherEntries, e)
		}
	}
	// The blockers of each entry of a split, Slice order included, and the whole
	// split as the claim lint reads it.
	ordered := map[string][]string{}
	var lintOthers []ticketspec.LintEntry
	if scope.Slice > 0 {
		for _, e := range ticketspec.SliceOrder(entries) {
			ordered[e.Slug] = e.BlockedBy
			lintOthers = append(lintOthers, ticketspec.LintEntry{Name: e.Slug, Type: e.Type, Body: e.Body, BlockedBy: e.BlockedBy})
		}
	}
	outside := func(e ticketspec.ManifestEntry) bool { return others[e.Slug] }
	entries = slices.DeleteFunc(entries, outside)
	projectDir := filepath.Dir(filepath.Clean(epicPath))
	record, err := ticketspec.ReadPublished(manifestPath)
	if err != nil {
		return nil, err
	}
	target, ok := tickets.AddressOfPath(filepath.Join(epicPath, "issues", "01-x.md"), "01")
	if !ok {
		return nil, fmt.Errorf("no address for epic %s", epicPath)
	}
	epicKey := target.Project + ":" + target.Epic
	groups, err := sortEntries(record, scope.Keys, projectDir, epicPath, epic, entries)
	if err != nil {
		return nil, err
	}
	checker := ticketspec.BodyChecker{
		Entries:    append(groups.missingEntries(entries), otherEntries...),
		Written:    groups.done(),
		Env:        env,
		ProjectDir: projectDir,
		MapName:    scope.Design,
		Canon:      canon,
	}
	var epicIDs []string
	for _, t := range epic.Tickets {
		epicIDs = append(epicIDs, t.Identifier)
		checker.Existing = append(checker.Existing, ticketspec.LintEntry{Name: t.DisplayNumber(), Type: t.Type, Body: t.Body, BlockedBy: t.BlockedBy})
	}
	progress, err := ticketspec.ReadProgress(manifestPath)
	if err != nil {
		return nil, err
	}
	// Ahead of ParseManifest, so that every ticket not handed in is named.
	own := progress
	own.Tickets = slices.DeleteFunc(slices.Clone(progress.Tickets), func(r ticketspec.TicketProgress) bool { return others[r.Slug] })
	if err := checkHandIns(manifestPath, own, checker, opts.AllowClaimMisses); err != nil {
		return nil, err
	}
	skip := groups.done()
	maps.Copy(skip, others)
	m, err := ticketspec.ParseManifestExcept(manifestPath, epicIDs, skip)
	if err != nil {
		return nil, err
	}
	scope.rank(m.Entries)
	// Read over the whole manifest, which knows the Slice order.
	unordered := m.UnorderedRefs()
	m.Entries = slices.DeleteFunc(m.Entries, outside)
	var laterErrs []error
	for _, e := range m.Entries {
		if !groups.missing(e.Slug) {
			continue
		}
		for _, ref := range e.BlockedBy {
			// Not by Earlier, which lacks a Slice that failed to plan.
			if slices.ContainsFunc(otherEntries, func(o ticketspec.ManifestEntry) bool { return o.Slug == ref && o.Slice > scope.Slice }) {
				laterErrs = append(laterErrs, fmt.Errorf("%s: blocked_by names %s, a ticket of a later Slice", e.Slug, ref))
			}
		}
	}
	if err := errors.Join(laterErrs...); err != nil {
		return nil, err
	}
	// The entries of the other Slices, later ones too. They are looked up apart:
	// a written one is named by its address and never blocks by ID.
	outer, err := sortEntries(record, scope.Keys, projectDir, epicPath, epic, otherEntries)
	if err != nil {
		return nil, err
	}
	maps.Copy(groups.deleted, outer.deleted)
	if err := groups.refusals(m.Entries); err != nil {
		return nil, err
	}
	first, err := ticketmove.NextTicketID(epic, "")
	if err != nil {
		return nil, err
	}
	start, err := strconv.Atoi(first)
	if err != nil {
		return nil, err
	}
	// The renderer's one pass also stamps {{commit}}; the slug "commit" is reserved.
	ids := map[string]string{}
	bodyIDs := map[string]string{ticketspec.CommitSlug: commit}
	for slug, row := range scope.Earlier {
		bodyIDs[slug] = row.Address
	}
	for slug, f := range outer.written {
		bodyIDs[slug] = f.Address
	}
	for slug, f := range groups.written {
		ids[slug], bodyIDs[slug] = f.ID, f.ref()
	}
	missing := groups.missingEntries(m.Entries)
	for i, e := range missing {
		id := fmt.Sprintf("%02d", start+i)
		ids[e.Slug], bodyIDs[e.Slug] = id, id
	}

	plan := &publishPlan{
		EpicPath:         epicPath,
		Existing:         epic.Tickets,
		ManifestPath:     manifestPath,
		Record:           record,
		AllowCheckMisses: opts.AllowCheckMisses,
		AllowFileOverlap: opts.AllowFileOverlap,
		EpicKey:          epicKey,
		Keys:             scope.Keys,
		LintOthers:       lintOthers,
		Drafted:          map[string]bool{},
	}
	for _, row := range progress.Tickets {
		plan.Drafted[row.Slug] = true
	}
	if !opts.AllowUnorderedRefs {
		plan.UnorderedRefs = unordered
	}
	var fromErrs []error
	now := time.Now().UTC()
	for _, e := range m.Entries {
		if !groups.missing(e.Slug) {
			row := publishedTicket{Slug: e.Slug, Window: e.ExpectedContextWindow}
			if f, ok := groups.written[e.Slug]; ok {
				row.Address = f.Address
				if record.Row(e.Slug, scope.Keys...).State != ticketspec.PublishedOpened {
					plan.Unopened = append(plan.Unopened, unopenedTicket{Slug: e.Slug, Path: f.Path, Draft: f.Status == string(schema.StatusDraft)})
				}
			} else {
				row.Address, row.Deleted = groups.deleted[e.Slug], true
			}
			plan.Rows = append(plan.Rows, row)
			continue
		}
		// The copy whose written blockers are already IDs.
		e = missing[len(plan.Tickets)]
		id := ids[e.Slug]
		path := filepath.Join(epicPath, "issues", fmt.Sprintf("%s-%s.md", id, e.Slug))
		address, ok := tickets.AddressOfPath(path, id)
		if !ok {
			return nil, fmt.Errorf("no address for new ticket %s", path)
		}
		t := schema.Ticket{
			ID:                    schema.TicketID(id),
			Status:                schema.StatusDraft,
			Type:                  schema.TicketType(e.Type),
			ExpectedContextWindow: e.ExpectedContextWindow,
		}
		for _, ref := range e.BlockedBy {
			// The epic blocker covers the order. A later Slice is refused above.
			if others[ref] {
				continue
			}
			if mapped, ok := ids[ref]; ok {
				ref = mapped
			}
			t.BlockedBy = append(t.BlockedBy, schema.TicketID(ref))
		}
		var from, closedFrom []string
		for _, raw := range e.From {
			canon, promoted, err := resolve(raw)
			if err != nil {
				fromErrs = append(fromErrs, fmt.Errorf("%s: %w", e.Slug, err))
				continue
			}
			if promoted {
				closedFrom = append(closedFrom, canon)
			}
			from = append(from, canon)
		}
		origins := from
		if len(e.From) == 0 {
			origins = []string{address.String()}
		}
		t.StampCreated(now, origins...)
		rendered := ticketspec.RenderManifestBody(e.Body, bodyIDs)
		text := "\n" + strings.Trim(rendered, "\n") + "\n"
		draft, err := schema.MarshalTicket(t, text)
		if err != nil {
			return nil, fmt.Errorf("marshaling %s: %w", e.Slug, err)
		}
		t.Status = schema.StatusOpen
		open, err := schema.MarshalTicket(t, text)
		if err != nil {
			return nil, fmt.Errorf("marshaling %s: %w", e.Slug, err)
		}
		row := publishedTicket{Slug: e.Slug, Address: address.String(), Window: e.ExpectedContextWindow}
		plan.Rows = append(plan.Rows, row)
		lintBlockers := e.BlockedBy
		if scope.Slice > 0 {
			lintBlockers = ordered[e.Slug]
		}
		plan.Lint = append(plan.Lint, ticketspec.LintEntry{Name: e.Slug, Type: e.Type, Body: e.Body, BlockedBy: lintBlockers})
		plan.Tickets = append(plan.Tickets, plannedTicket{
			publishedTicket: row,
			Record:          ticketspec.PublishedRow{Epic: epicKey, Slug: e.Slug, ID: id, CreatedAt: now, From: from, ClosedFrom: closedFrom},
			ID:              id,
			Path:            path,
			Type:            e.Type,
			Body:            rendered,
			BlockedBy:       t.BlockedBy,
			Report:          checker.Check(e),
			Draft:           draft,
			Open:            open,
		})
	}

	if err := errors.Join(fromErrs...); err != nil {
		return nil, err
	}
	var errs []error
	for _, check := range publishPreWriteChecks {
		errs = append(errs, check(plan)...)
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return plan, nil
}

// designManifest is the manifest a publish into epic reads when --manifest is
// not given: the one in the drafts folder of the epic's Design.
func designManifest(projectDir, project, epic string) (string, error) {
	base, manifest := ticketspec.DesignDrafts(projectDir, epic)
	switch {
	case manifest == "":
		return "", fmt.Errorf("%s:%s belongs to no Design: name the manifest with --manifest <manifest.yaml>", project, epic)
	case epic == base:
		return "", fmt.Errorf("%s:%s is a map: publish into %s:%s", project, epic, project, designslices.FirstEpic(base))
	}
	return manifest, nil
}
