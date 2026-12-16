package ticketspublish

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"text/tabwriter"

	"github.com/elentok/gx/cmd/claimlint"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketmove"
	"github.com/elentok/gx/tickets/ticketspec"
)

// printBundledAdvisories prints one line per implement ticket that reaches both
// bundled-ticket thresholds. It is advice only and never refuses.
func printBundledAdvisories(w io.Writer, topDirs []string, plan *publishPlan) {
	for _, t := range plan.Tickets {
		if line := ticketspec.BundledAdvisory(t.Slug, t.Type, t.Body, topDirs); line != "" {
			fmt.Fprintln(w, line)
		}
	}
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
	projectDir, project, name, err := tickets.ResolveEpicTarget(d.Dirs(), cwd, epicArg)
	if err != nil {
		return nil, err
	}
	if manifestPath == "" {
		if manifestPath, err = designManifest(projectDir, project, name); err != nil {
			return nil, err
		}
	}
	// Held over the publish record, and taken before the epic lock. A missing
	// manifest is left to the plan to report.
	if _, err := os.Stat(manifestPath); err == nil {
		unlock, err := ticketspec.LockProgress(manifestPath)
		if err != nil {
			return nil, err
		}
		defer unlock()
	}
	design, targets, err := publishTargets(projectDir, project, name, manifestPath)
	if err != nil {
		return nil, err
	}
	resolve := followUpResolver(d, cwd, project, projectDir, manifestPath)
	record, err := readPublishRecord(manifestPath)
	if err != nil {
		return nil, err
	}
	if err := checkSliceNames(projectDir, project, record.Published, targets); err != nil {
		return nil, err
	}
	keys := make([]string, len(targets))
	for i, t := range targets {
		keys[i] = project + ":" + t.Name
	}

	// A failure of this run takes back what it added, newest first; the defer is
	// not run by a kill.
	var undo []func()
	defer func() {
		if err != nil {
			for _, step := range slices.Backward(undo) {
				step()
			}
		}
	}()
	setup := func(t publishTarget) error {
		step, err := d.setupEpic(record, projectDir, project, t)
		if err == nil {
			undo = append(undo, step)
		}
		return err
	}
	// Finish the epics a killed run was creating.
	for i, t := range targets {
		if note := record.Epic(keys[i]); note != nil && !note.Done && !opts.DryRun {
			if err := setup(t); err != nil {
				return nil, err
			}
		}
	}

	// One checker for the whole publish, so it builds the checkout once.
	commands := claimlint.NewCommands(d.CommandTree(), d.Env, d.Delegation, cwd)
	defer commands.Close()
	split := slices.ContainsFunc(targets, func(t publishTarget) bool { return t.Slice > 0 })
	pctx, err := loadPublishContext(manifestPath, record, keys, opts, split)
	if err != nil {
		return nil, err
	}
	plans := make([]*publishPlan, len(targets))
	// planFor plans targets[i] after the plans of the targets before it.
	planFor := func(i int) func(tickets.Epic) (*publishPlan, error) {
		t := targets[i]
		return func(epic tickets.Epic) (*publishPlan, error) {
			env := ticketspec.NewLintEnv(co.Root, commands.Check).WithArchive(projectDir)
			scope := planScope{Design: design, Slice: t.Slice, Ranks: t.Ranks, Earlier: map[string]publishedTicket{}}
			for _, p := range plans[:i] {
				// A Slice that failed to plan is already an error.
				if p == nil {
					continue
				}
				for _, row := range p.Rows {
					scope.Earlier[row.Slug] = row
				}
			}
			return planPublish(filepath.Join(projectDir, t.Name), co.Commit, pctx, opts, scope, epic, resolve, env)
		}
	}

	exists := make([]bool, len(targets))
	var planErrs []error
	for i, t := range targets {
		epicPath := filepath.Join(projectDir, t.Name)
		info, statErr := os.Stat(epicPath)
		exists[i] = statErr == nil && info.IsDir()
		if exists[i] {
			plan, unlock, err := lockAndPlan(epicPath, planFor(i))
			if err != nil {
				planErrs = append(planErrs, err)
				continue
			}
			defer unlock()
			plans[i] = plan
			continue
		}
		plan, err := planFor(i)(tickets.Epic{})
		// A repeat run with nothing missing creates no epic, so its name is free
		// to be refused. Planned names were checked above.
		if t.Planned == nil && (err != nil || len(plan.Tickets) > 0) {
			if err := t.refuseName(projectDir, project); err != nil {
				return nil, err
			}
		}
		plans[i], planErrs = plan, append(planErrs, err)
	}
	if err := errors.Join(planErrs...); err != nil {
		return nil, err
	}

	// The lint report goes to stderr when the table is JSON, so stdout stays parseable.
	lintOut := w
	if opts.JSON && d.Stderr != nil {
		lintOut = d.Stderr
	}
	var lint, lintOthers []ticketspec.LintEntry
	lintEpic := ""
	for _, plan := range plans {
		if lintEpic == "" && len(plan.Tickets) > 0 {
			lintEpic = plan.EpicPath
		}
		lint = append(lint, plan.Lint...)
		lintOthers = plan.Ctx.LintOthers // the same in every plan
	}
	if len(lint) > 0 {
		report, err := claimlint.LintEpic(commands, co, lintEpic, "", lint, lintOut, lintOthers...)
		if err != nil {
			return nil, err
		}
		if report.Refused() && !opts.AllowClaimMisses {
			return nil, &cmdbase.ExitError{Code: 1}
		}
		for _, plan := range plans {
			printBundledAdvisories(lintOut, co.TopDirs, plan)
		}
	}

	if opts.DryRun {
		return nil, printPublished(w, allRows(plans), opts.JSON)
	}

	for i, t := range targets {
		// An existing Slice epic may be one a person created and listed by hand.
		if exists[i] && t.Slice > 0 {
			step, err := t.Planned.listAndBlock(filepath.Join(projectDir, t.Name))
			if err != nil {
				return nil, err
			}
			undo = append(undo, step)
		}
		if !exists[i] && len(plans[i].Tickets) > 0 {
			// Creating the epic may stamp a map's completion; that stamp stays on rollback.
			if err := setup(t); err != nil {
				return nil, err
			}
			// Plan again: only the lock on the created epic makes the IDs safe.
			plan, unlock, err := lockAndPlan(filepath.Join(projectDir, t.Name), planFor(i))
			if err != nil {
				return nil, err
			}
			defer unlock()
			plans[i] = plan
		}
		if err := d.writeAll(projectDir, plans[i]); err != nil {
			return nil, err
		}
		undo = append(undo, plans[i].remove)
	}
	for _, plan := range plans {
		for _, t := range plan.Tickets {
			ticketref.PingServer(d.Env, t.Path)
		}
	}
	rows := allRows(plans)
	if err := printPublished(w, rows, opts.JSON); err != nil {
		return nil, err
	}
	var written []string
	for _, row := range rows {
		if !row.Deleted {
			written = append(written, row.Slug)
		}
	}
	return func() error { return d.archivePromoted(cwd, manifestPath, keys, written) }, nil
}

func allRows(plans []*publishPlan) []publishedTicket {
	var rows []publishedTicket
	for _, p := range plans {
		rows = append(rows, p.Rows...)
	}
	return rows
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
// them and the drafts a killed run left. On failure it removes the plan's
// tickets.
func (d Deps) writeAll(projectDir string, plan *publishPlan) (err error) {
	defer func() {
		if err != nil {
			plan.remove()
		}
	}()
	write := d.fileWriter()
	if len(plan.Tickets) > 0 {
		if err := plan.Ctx.Record.SetState(ticketspec.PublishedPlanned, plan.Tickets...); err != nil {
			return err
		}
	}
	for _, t := range plan.Tickets {
		if err := write(t.Path, t.Draft, 0o644); err != nil {
			return fmt.Errorf("writing ticket %s: %w", t.Path, err)
		}
		if err := plan.Ctx.Record.SetState(ticketspec.PublishedDraft, t); err != nil {
			return err
		}
	}
	if err := tickets.ValidateTickets(projectDir, plan.paths()); err != nil {
		return err
	}
	for _, t := range plan.Tickets {
		if err := write(t.Path, t.Open, 0o644); err != nil {
			return fmt.Errorf("opening ticket %s: %w", t.Path, err)
		}
		if err := plan.Ctx.Record.SetState(ticketspec.PublishedOpened, t); err != nil {
			return err
		}
	}
	return plan.openLeftovers()
}

func printPublished(w io.Writer, rows []publishedTicket, jsonOut bool) error {
	if jsonOut {
		return json.NewEncoder(w).Encode(rows)
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "SLUG\tADDRESS\tWINDOW")
	for _, r := range rows {
		address := r.Address
		if r.Deleted {
			address = "deleted, skipped"
		}
		fmt.Fprintf(tw, "%s\t%s\t%d\n", r.Slug, address, r.Window)
	}
	return tw.Flush()
}
