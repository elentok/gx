package ticketsflow

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/elentok/gx/cmd/claimlint"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/cmd/ticketsmove"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicname"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/slicelookup"
	designslices "github.com/elentok/gx/tickets/slices"
	"github.com/elentok/gx/tickets/ticketmove"
	"github.com/elentok/gx/tickets/ticketspec"
	"github.com/spf13/cobra"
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
		a, t, err := ticketref.FindWriteTicket(d.dirs(), cwd, addr)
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
	for _, r := range p.UnorderedRefs {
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
		if p.Drafted[t.Slug] {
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

// printBundledAdvisories prints one line per implement ticket that reaches both
// bundled-ticket thresholds. It is advice only and never refuses.
func printBundledAdvisories(w io.Writer, topDirs []string, plan *publishPlan) {
	for _, t := range plan.Tickets {
		if line := ticketspec.BundledAdvisory(t.Slug, t.Type, t.Body, topDirs); line != "" {
			fmt.Fprintln(w, line)
		}
	}
}

// fileWriter is Deps.WriteFile, or os.WriteFile.
func (d Deps) fileWriter() func(string, []byte, os.FileMode) error {
	if d.WriteFile != nil {
		return d.WriteFile
	}
	return os.WriteFile
}

// runTicketsPublish publishes the manifest's tickets into the epic as one unit:
// every ticket is written as draft, checked, then all are opened in one pass at
// the end. Any failure removes what this run wrote (and the epic, if it created
// it), so a retry assigns the same IDs.
func runTicketsPublish(d Deps, epicArg, manifestPath string, opts publishOptions, w io.Writer) error {
	archive, err := d.publishTickets(epicArg, manifestPath, opts, w)
	if err != nil || archive == nil {
		return err
	}
	// Follow-ups are archived after publishTickets returns, so its rollback and
	// epic lock are gone: a failure here leaves the tickets in place. The archive
	// only touches the follow-ups epic, so running it unlocked is safe.
	return archive()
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

// publishTickets does the whole publish up to printing the table. It returns
// the step that archives the promoted follow-ups, or nil for a dry run, which
// writes nothing.
func (d Deps) publishTickets(epicArg, manifestPath string, opts publishOptions, w io.Writer) (_ func() error, err error) {
	cwd, err := d.Getwd()
	if err != nil {
		return nil, err
	}
	co, err := claimlint.CheckoutAt(cwd)
	if err != nil {
		return nil, err
	}
	projectDir, project, name, err := resolveEpicTarget(d.dirs(), cwd, epicArg)
	if err != nil {
		return nil, err
	}
	if manifestPath == "" {
		if manifestPath, err = designManifest(projectDir, project, name); err != nil {
			return nil, err
		}
	}
	epicPath := filepath.Join(projectDir, name)
	resolve := followUpResolver(d, cwd, project)

	// One checker for the whole publish, so it builds the checkout once.
	commands := claimlint.NewCommands(d.CommandTree(), d.Env, d.Delegation, cwd)
	defer commands.Close()
	planFor := func(epic tickets.Epic) (*publishPlan, error) {
		env := ticketspec.NewLintEnv(co.Root, commands.Check)
		return planPublish(epicPath, manifestPath, co.Commit, opts, epic, resolve, env)
	}

	info, statErr := os.Stat(epicPath)
	epicExists := statErr == nil && info.IsDir()

	var plan *publishPlan
	if epicExists {
		var unlock func()
		if plan, unlock, err = lockAndPlan(epicPath, planFor); err != nil {
			return nil, err
		}
		defer unlock()
	} else {
		if err := epicname.Refuse(projectDir, project, name); err != nil {
			return nil, err
		}
		if plan, err = planFor(tickets.Epic{}); err != nil {
			return nil, err
		}
	}

	// The lint report goes to stderr when the table is JSON, so stdout stays parseable.
	lintOut := w
	if opts.JSON && d.Stderr != nil {
		lintOut = d.Stderr
	}
	report, err := claimlint.LintEpic(commands, co, epicPath, manifestPath, nil, lintOut)
	if err != nil {
		return nil, err
	}
	if report.Refused() && !opts.AllowClaimMisses {
		return nil, &cmdbase.ExitError{Code: 1}
	}
	printBundledAdvisories(lintOut, co.TopDirs, plan)

	if opts.DryRun {
		return nil, printPublished(w, plan.rows(), opts.JSON)
	}

	if !epicExists {
		if err := runTicketsEpicAdd(d.dirs(), cwd, epicArg, tickets.KindLoop, string(schema.StatusDraft), "", io.Discard); err != nil {
			return nil, err
		}
		// Creating the epic may stamp a map's completion; that stamp stays on rollback.
		defer func() {
			if err != nil {
				_ = os.RemoveAll(epicPath)
				if design, ok := designslices.FirstOf(name); ok {
					_ = designslices.Remove(filepath.Join(projectDir, design), name)
				}
			}
		}()
		// Plan again: only the lock on the created epic makes the IDs safe.
		var unlock func()
		if plan, unlock, err = lockAndPlan(epicPath, planFor); err != nil {
			return nil, err
		}
		defer unlock()
	}

	if err = d.writeAll(projectDir, plan); err != nil {
		return nil, err
	}
	for _, t := range plan.Tickets {
		ticketref.PingServer(d.Env, t.Path)
	}
	if err = printPublished(w, plan.rows(), opts.JSON); err != nil {
		plan.remove()
		return nil, err
	}
	return func() error { return d.archivePromoted(plan) }, nil
}

// lockAndPlan locks the epic and plans against its tickets as read under the
// lock. The caller must call unlock; on error nothing stays locked.
func lockAndPlan(epicPath string, planFor func(tickets.Epic) (*publishPlan, error)) (_ *publishPlan, unlock func(), _ error) {
	epic, unlock, err := ticketmove.LoadLockedEpic(epicPath)
	if err != nil {
		return nil, nil, err
	}
	plan, err := planFor(*epic)
	if err != nil {
		unlock()
		return nil, nil, err
	}
	return plan, unlock, nil
}

// writeAll writes every planned ticket as draft, validates them, then opens
// them. On failure it removes the plan's tickets.
func (d Deps) writeAll(projectDir string, plan *publishPlan) (err error) {
	defer func() {
		if err != nil {
			plan.remove()
		}
	}()
	write := d.fileWriter()
	for _, t := range plan.Tickets {
		if err := write(t.Path, t.Draft, 0o644); err != nil {
			return fmt.Errorf("writing ticket %s: %w", t.Path, err)
		}
	}
	if err := tickets.ValidateTickets(projectDir, plan.paths()); err != nil {
		return err
	}
	for _, t := range plan.Tickets {
		if err := write(t.Path, t.Open, 0o644); err != nil {
			return fmt.Errorf("opening ticket %s: %w", t.Path, err)
		}
	}
	return nil
}

// archivePromoted closes each follow-up the plan promoted as `promoted`, noting
// the new addresses. It stops at the first failure and names the follow-up.
func (d Deps) archivePromoted(plan *publishPlan) error {
	closeFn := d.CloseFollowUp
	if closeFn == nil {
		closeFn = func(addr, reason, note string, w io.Writer) error {
			return ticketsmove.CloseFollowUp(d.Env, addr, reason, note, w)
		}
	}
	for _, from := range plan.PromotedOrder {
		note := "promoted to " + strings.Join(plan.Promoted[from], ", ")
		if err := closeFn(from, ticketsmove.ReasonPromoted, note, io.Discard); err != nil {
			return fmt.Errorf("tickets published, but archiving follow-up %s failed: %w", from, err)
		}
	}
	return nil
}

func printPublished(w io.Writer, rows []publishedTicket, jsonOut bool) error {
	if jsonOut {
		return json.NewEncoder(w).Encode(rows)
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "SLUG\tADDRESS\tWINDOW")
	for _, r := range rows {
		fmt.Fprintf(tw, "%s\t%s\t%d\n", r.Slug, r.Address, r.Window)
	}
	return tw.Flush()
}

func newTicketsPublishCmd(d Deps) *cobra.Command {
	var manifest string
	var opts publishOptions
	cmd := &cobra.Command{
		Use:   "publish <project:epic>",
		Short: "write a manifest's tickets into an epic as draft, then open them all at once",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return runTicketsPublish(d, args[0], manifest, opts, c.OutOrStdout())
		},
	}
	cmd.Flags().StringVar(&manifest, "manifest", "", "manifest file (YAML list of slug, type, blocked_by, expected_context_window, body); a Design's <map>-impl defaults to the one in <map>/drafts")
	cmd.Flags().BoolVar(&opts.DryRun, "dry-run", false, "print the IDs that would be assigned and write nothing")
	cmd.Flags().BoolVar(&opts.AllowClaimMisses, "allow-claim-misses", false, "publish even when the claim lint finds a miss in an implement or research ticket")
	cmd.Flags().BoolVar(&opts.AllowCheckMisses, "allow-check-misses", false, "publish even when an implement ticket lacks ## Test seams or ## Where to look, or its window is over the split limit")
	cmd.Flags().BoolVar(&opts.AllowFileOverlap, ticketspec.AllowFileOverlapFlag, false, "publish even when unchained implement tickets name the same file in ## Where to look or ## Test seams")
	cmd.Flags().BoolVar(&opts.AllowUnorderedRefs, "allow-unordered-refs", false, "publish even when a body refers to a {{slug}} that is not in the ticket's blocked_by chain")
	cmd.Flags().BoolVar(&opts.JSON, "json", false, "emit [{slug, address, window}] JSON instead of a table")
	return cmd
}
