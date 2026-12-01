// Package ticketsdraft holds `gx tickets draft` and `gx tickets draft submit`:
// the manifest and body skeletons of a draft plan, the hand-in checks and the
// progress file.
package ticketsdraft

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/cmd/claimlint"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/tickets/ticketspec"
)

// Deps is what the draft verbs need on top of the shared env.
type Deps struct {
	cmdbase.Env
	// CommandTree builds the gx command tree the claim lint checks command
	// claims against. Root supplies it lazily.
	CommandTree func() *cobra.Command
}

// New returns `gx tickets draft` with its `submit` verb.
func New(d Deps) *cobra.Command {
	var planPath, manifestPath string
	var noGopls bool
	c := &cobra.Command{
		Use:   "draft <project:epic> --plan <plan.yaml> [--manifest <manifest.yaml>]",
		Short: "write a publish manifest and body skeletons from a draft plan",
		Long: "Write a publish manifest and body skeletons from a draft plan.\n\n" +
			"For a Design the files go to the drafts folder of its map. Any other epic needs --manifest.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if planPath == "" {
				return fmt.Errorf("draft needs --plan <plan.yaml>")
			}
			cwd, err := d.Getwd()
			if err != nil {
				return err
			}
			return d.runDraft(draftOptions{
				Cwd: cwd, Epic: args[0], PlanPath: planPath, ManifestPath: manifestPath,
				NoGopls: noGopls,
			}, c.OutOrStdout())
		},
	}
	c.Flags().StringVar(&planPath, "plan", "", "the draft plan (YAML)")
	c.Flags().StringVar(&manifestPath, "manifest", "", "publish manifest to write or extend, with body files next to it; only for an epic with no Design")
	c.Flags().BoolVar(&noGopls, "no-gopls", false, "find callers with rg only, never gopls")
	c.AddCommand(newTicketsDraftSubmitCmd(d))
	return c
}

// draftOptions is everything one draft run needs besides its output writer.
type draftOptions struct {
	Cwd          string
	Epic         string
	PlanPath     string
	ManifestPath string
	NoGopls      bool
}

// runDraft renders every ticket of the plan. A re-run keeps the writer parts of
// an existing body, deletes the body file of a slug the plan dropped, and checks
// again every body that was handed in. It checks the plan's names against the
// checkout at cwd and exits non-zero when any is missing or a handed-in body is
// refused; the files are written either way.
func (d Deps) runDraft(o draftOptions, w io.Writer) error {
	start := time.Now()
	data, err := os.ReadFile(o.PlanPath)
	if err != nil {
		return err
	}
	plan, err := ticketspec.ParseDraftPlan(data)
	if err != nil {
		return err
	}
	target, err := d.resolveDraftTarget(o.Cwd, o.Epic, o.ManifestPath)
	if err != nil {
		return err
	}
	co, err := claimlint.CheckoutAt(o.Cwd)
	if err != nil {
		return err
	}
	if target.design {
		if err := os.MkdirAll(target.dir(), 0o755); err != nil {
			return err
		}
	}
	unlock, err := ticketspec.LockProgress(target.manifest)
	if err != nil {
		return err
	}
	defer unlock()

	// The writer parts are checked at hand-in, where a name can be planned.
	env := ticketspec.LintEnv{
		Root:    co.Root,
		GoTests: ticketspec.LoadGoTestNames(co.Root),
		Flows:   ticketspec.LoadFlowCatalog(co.Root),
		TopDirs: co.TopDirs,
	}
	found := Lookup(&plan, co, LookupOptions{
		Env: env, Environ: d.Env.Env, NoGopls: o.NoGopls, Fact: ticketspec.CodeClaim.Verified,
	})
	rows := make([]ticketspec.ManifestRow, 0, len(plan.Tickets))
	bodies := map[string]string{}
	for _, t := range plan.Tickets {
		var parts ticketspec.WriterParts
		if old, err := os.ReadFile(filepath.Join(target.dir(), t.BodyFileName())); err == nil {
			parts = ticketspec.ParseWriterParts(string(old))
		}
		bodies[t.BodyFileName()] = ticketspec.RenderDraftBody(t, plan.Scenario, parts)
		rows = append(rows, ticketspec.ManifestRow{Slug: t.Slug, Type: t.Type, BlockedBy: t.BlockedBy, Window: t.Window, Body: t.BodyFileName()})
	}
	existing, err := os.ReadFile(target.manifest)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	out, removed, err := ticketspec.AppendDraftManifest(existing, rows)
	if err != nil {
		return err
	}
	for name, body := range bodies {
		if err := os.WriteFile(filepath.Join(target.dir(), name), []byte(body), 0o644); err != nil {
			return err
		}
	}
	if err := fsutil.WriteFileAtomic(target.manifest, out); err != nil {
		return err
	}
	for _, name := range removed {
		if err := os.Remove(filepath.Join(target.dir(), name)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	progress, err := d.redraftProgress(co, target, plan)
	if err != nil {
		return err
	}

	fmt.Fprintf(w, "manifest: %s\n", target.manifest)
	for _, t := range plan.Tickets {
		writer := "main session"
		if t.Writer > 0 {
			writer = fmt.Sprintf("writer %d", t.Writer)
		}
		fmt.Fprintf(w, "%s (%s): %s\n", t.Slug, writer, filepath.Join(target.dir(), t.BodyFileName()))
	}
	if len(found.LeftOut) > 0 {
		fmt.Fprintf(w, "note: claims not verified, so left out of the writers' facts: %s\n", strings.Join(found.LeftOut, ", "))
	}
	for _, m := range found.Misses {
		fmt.Fprintf(w, "miss: %s\n", m)
	}
	refused := false
	for _, row := range progress.Tickets {
		if row.State == ticketspec.ProgressRefused {
			refused = true
			printRefused(w, row.Slug, row.Problems)
		}
	}
	if found.GoplsNote != "" {
		fmt.Fprintf(w, "note: %s\n", found.GoplsNote)
	}
	fmt.Fprintf(w, "draft took %s\n", time.Since(start).Round(time.Millisecond))
	if len(found.Misses) > 0 || refused {
		return &cmdbase.ExitError{Code: 1}
	}
	return nil
}

// redraftProgress writes the progress file of the drafted plan. A ticket that
// was never handed in waits; one that was is checked again, as its generated
// parts, its blockers or the checkout may have changed.
func (d Deps) redraftProgress(co claimlint.Checkout, target draftTarget, plan ticketspec.DraftPlan) (ticketspec.Progress, error) {
	old, err := ticketspec.ReadProgress(target.manifest)
	if err != nil {
		return old, err
	}
	var next ticketspec.Progress
	var checker *handInChecker
	for _, t := range plan.Tickets {
		row := ticketspec.TicketProgress{Slug: t.Slug, Title: t.Title, Writer: t.Writer, State: ticketspec.ProgressWaiting}
		if prev := old.Ticket(t.Slug); prev != nil && prev.State != ticketspec.ProgressWaiting {
			if checker == nil {
				if checker, err = d.newHandInChecker(co, target); err != nil {
					return next, err
				}
			}
			result, err := checker.check(t.Slug)
			if err != nil {
				return next, err
			}
			row.State, row.Problems = result.state(), result.problems
		}
		next.Tickets = append(next.Tickets, row)
	}
	return next, ticketspec.WriteProgress(target.manifest, next)
}
