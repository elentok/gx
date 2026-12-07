package ticketspublish

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/slicelookup"
	designslices "github.com/elentok/gx/tickets/slices"
	"github.com/elentok/gx/tickets/ticketmove"
	"github.com/elentok/gx/tickets/ticketspec"
)

// publishedTicket is one row of publish's output.
type publishedTicket struct {
	Slug    string `json:"slug"`
	Address string `json:"address"`
	Window  int    `json:"window"`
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
	Existing         []tickets.Ticket
	Tickets          []plannedTicket
	AllowCheckMisses bool
	AllowFileOverlap bool
	// Promoted maps each follow-up address the manifest names to the addresses
	// of the new tickets that cite it, in the order the follow-ups first appear.
	Promoted      map[string][]string
	PromotedOrder []string
	// Drafted holds the slugs of the manifest's progress file.
	Drafted map[string]bool
	// UnorderedRefs is empty under --allow-unordered-refs.
	UnorderedRefs []ticketspec.UnorderedRef
}

// resolveFrom turns a manifest `from:` address into its canonical form, or
// refuses it when it is not a draft/open follow-up of the target's project.
type resolveFrom func(addr string) (string, error)

// followUpResolver is the resolveFrom of project: every address must name a
// draft or open ticket in that project's follow-ups epic.
func followUpResolver(d Deps, cwd, project string) resolveFrom {
	return func(addr string) (string, error) {
		a, t, err := ticketref.FindWriteTicket(d.Dirs(), cwd, addr)
		if err != nil {
			return "", fmt.Errorf("from %q: %w", addr, err)
		}
		switch {
		case a.Project != project:
			return "", fmt.Errorf("from %q: follow-up is in project %q, not %q", addr, a.Project, project)
		case a.Epic != tickets.FollowUpsEpic:
			return "", fmt.Errorf("from %q: not a ticket of a %s epic", addr, tickets.FollowUpsEpic)
		case t.Status != string(schema.StatusDraft) && t.Status != string(schema.StatusOpen):
			return "", fmt.Errorf("from %q: follow-up is %s; want draft or open", addr, t.Status)
		}
		return a.String(), nil
	}
}

func (p *publishPlan) paths() []string {
	out := make([]string, len(p.Tickets))
	for i, t := range p.Tickets {
		out[i] = t.Path
	}
	return out
}

// remove deletes the plan's ticket files, so a retry assigns the same IDs.
func (p *publishPlan) remove() {
	for _, path := range p.paths() {
		_ = os.Remove(path)
	}
}

func (p *publishPlan) rows() []publishedTicket {
	out := make([]publishedTicket, len(p.Tickets))
	for i, t := range p.Tickets {
		out[i] = t.publishedTicket
	}
	return out
}

// planPublish reads and checks the manifest against the epic's current tickets
// and renders every ticket, assigning IDs in manifest order and stamping
// {{commit}} with commit. Nothing is written.
func planPublish(epicPath, manifestPath, commit string, opts publishOptions, epic tickets.Epic, resolve resolveFrom, env ticketspec.LintEnv) (*publishPlan, error) {
	canon := func(addr string) string {
		if c, err := resolve(addr); err == nil {
			return c
		}
		return addr
	}
	entries, err := ticketspec.LoadBodies(manifestPath)
	if err != nil {
		return nil, err
	}
	projectDir, epicName := filepath.Split(filepath.Clean(epicPath))
	design, err := slicelookup.DesignOrSelf(filepath.Clean(projectDir), epicName)
	if err != nil {
		return nil, err
	}
	checker := ticketspec.BodyChecker{
		Entries:    entries,
		Env:        env,
		ProjectDir: filepath.Clean(projectDir),
		MapName:    design,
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
	if err := checkHandIns(manifestPath, progress, checker, opts.AllowClaimMisses); err != nil {
		return nil, err
	}
	m, err := ticketspec.ParseManifest(manifestPath, epicIDs)
	if err != nil {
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
	ids := map[string]string{}
	for i, e := range m.Entries {
		ids[e.Slug] = fmt.Sprintf("%02d", start+i)
	}

	// The renderer's one pass also stamps {{commit}}; the slug "commit" is reserved.
	bodyIDs := map[string]string{ticketspec.CommitSlug: commit}
	for slug, id := range ids {
		bodyIDs[slug] = id
	}

	plan := &publishPlan{
		EpicPath:         epicPath,
		Existing:         epic.Tickets,
		AllowCheckMisses: opts.AllowCheckMisses,
		AllowFileOverlap: opts.AllowFileOverlap,
		Promoted:         map[string][]string{},
		Drafted:          map[string]bool{},
	}
	for _, row := range progress.Tickets {
		plan.Drafted[row.Slug] = true
	}
	if !opts.AllowUnorderedRefs {
		plan.UnorderedRefs = m.UnorderedRefs()
	}
	var fromErrs []error
	now := time.Now().UTC()
	for _, e := range m.Entries {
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
			if mapped, ok := ids[ref]; ok {
				ref = mapped
			}
			t.BlockedBy = append(t.BlockedBy, schema.TicketID(ref))
		}
		var from []string
		for _, raw := range e.From {
			canon, err := resolve(raw)
			if err != nil {
				fromErrs = append(fromErrs, fmt.Errorf("%s: %w", e.Slug, err))
				continue
			}
			if _, seen := plan.Promoted[canon]; !seen {
				plan.PromotedOrder = append(plan.PromotedOrder, canon)
			}
			plan.Promoted[canon] = append(plan.Promoted[canon], address.String())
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
		plan.Tickets = append(plan.Tickets, plannedTicket{
			publishedTicket: publishedTicket{Slug: e.Slug, Address: address.String(), Window: e.ExpectedContextWindow},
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
