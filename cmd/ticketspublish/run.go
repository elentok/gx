package ticketspublish

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/elentok/gx/cmd/claimlint"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/cmd/ticketsmove"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicname"
	"github.com/elentok/gx/tickets/epicwrite"
	"github.com/elentok/gx/tickets/schema"
	designslices "github.com/elentok/gx/tickets/slices"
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
		plan, err = planFor(tickets.Epic{})
		// A repeat run with nothing missing creates no epic, so its name is free
		// to be refused.
		if err != nil || len(plan.Tickets) > 0 {
			if err := epicname.Refuse(projectDir, project, name); err != nil {
				return nil, err
			}
		}
		if err != nil {
			return nil, err
		}
	}
	if len(plan.Tickets) == 0 {
		return nil, printPublished(w, plan.Rows, opts.JSON)
	}

	// The lint report goes to stderr when the table is JSON, so stdout stays parseable.
	lintOut := w
	if opts.JSON && d.Stderr != nil {
		lintOut = d.Stderr
	}
	report, err := claimlint.LintEpic(commands, co, epicPath, "", plan.Lint, lintOut)
	if err != nil {
		return nil, err
	}
	if report.Refused() && !opts.AllowClaimMisses {
		return nil, &cmdbase.ExitError{Code: 1}
	}
	printBundledAdvisories(lintOut, co.TopDirs, plan)

	if opts.DryRun {
		return nil, printPublished(w, plan.Rows, opts.JSON)
	}

	if !epicExists {
		if err := createDraftLoopEpic(d.Dirs(), projectDir, project, name); err != nil {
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
	if err = printPublished(w, plan.Rows, opts.JSON); err != nil {
		plan.remove()
		return nil, err
	}
	return func() error { return d.archivePromoted(plan) }, nil
}

// createDraftLoopEpic creates the epic a publish is into, when it is missing.
func createDraftLoopEpic(cfgDirs config.Dirs, projectDir, project, name string) error {
	// The name is checked again: it can be taken since the pre-plan check.
	if err := epicname.Refuse(projectDir, project, name); err != nil {
		return err
	}
	records, err := conversations.DirIn(cfgDirs)
	if err != nil {
		return err
	}
	fields := epicwrite.EpicFields{Kind: tickets.KindLoop, Status: string(schema.StatusDraft)}
	_, err = epicwrite.CreateEpic(records, projectDir, name, fields, "")
	return err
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
	if err := plan.record(ticketspec.PublishedPlanned, plan.Tickets...); err != nil {
		return err
	}
	for _, t := range plan.Tickets {
		if err := write(t.Path, t.Draft, 0o644); err != nil {
			return fmt.Errorf("writing ticket %s: %w", t.Path, err)
		}
		if err := plan.record(ticketspec.PublishedDraft, t); err != nil {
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
		if err := plan.record(ticketspec.PublishedOpened, t); err != nil {
			return err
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
		address := r.Address
		if r.Deleted {
			address = "deleted, skipped"
		}
		fmt.Fprintf(tw, "%s\t%s\t%d\n", r.Slug, address, r.Window)
	}
	return tw.Flush()
}
