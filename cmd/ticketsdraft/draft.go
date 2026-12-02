// Package ticketsdraft holds `gx tickets draft`, which writes a publish
// manifest and body skeletons from a draft plan. Root hands it to tickets.New
// as an extra command.
package ticketsdraft

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/cmd/claimlint"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/tickets/ticketspec"
)

// Deps is the hooks of the draft verb.
type Deps struct {
	cmdbase.Env
}

// New returns `gx tickets draft`.
func New(d Deps) *cobra.Command {
	var planPath, manifestPath string
	var noGopls bool
	c := &cobra.Command{
		Use:   "draft <project:epic> --plan <plan.yaml> --manifest <manifest.yaml>",
		Short: "write a publish manifest and body skeletons from a draft plan",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if planPath == "" || manifestPath == "" {
				return fmt.Errorf("draft needs --plan <plan.yaml> and --manifest <manifest.yaml>")
			}
			cwd, err := d.Getwd()
			if err != nil {
				return err
			}
			return runDraft(draftOptions{
				Cwd: cwd, Env: d.Env.Env, PlanPath: planPath, ManifestPath: manifestPath,
				NoGopls: noGopls,
			}, c.OutOrStdout())
		},
	}
	c.Flags().StringVar(&planPath, "plan", "", "the draft plan (YAML)")
	c.Flags().StringVar(&manifestPath, "manifest", "", "publish manifest to write or extend; body files go next to it")
	c.Flags().BoolVar(&noGopls, "no-gopls", false, "find callers with rg only, never gopls")
	return c
}

// draftOptions is everything one draft run needs besides its output writer.
type draftOptions struct {
	Cwd          string
	Env          []string
	PlanPath     string
	ManifestPath string
	NoGopls      bool
}

// runDraft renders every ticket of the plan. A re-run keeps the agent's parts
// of an existing body, and deletes the body file of a slug the plan dropped.
// It then checks the plan's names against the checkout at cwd and exits
// non-zero when any is missing; the files are written either way.
func runDraft(o draftOptions, w io.Writer) error {
	start := time.Now()
	data, err := os.ReadFile(o.PlanPath)
	if err != nil {
		return err
	}
	plan, err := ticketspec.ParseDraftPlan(data)
	if err != nil {
		return err
	}
	co, err := claimlint.CheckoutAt(o.Cwd)
	if err != nil {
		return err
	}
	root := co.Root
	finder := newCallerFinder(root, co.Commit, o.Env, o.NoGopls)
	misses, callers := draftMisses(&plan, root, finder)
	for i := range plan.Tickets {
		plan.Tickets[i].Callers = callers
	}
	dir := filepath.Dir(o.ManifestPath)
	rows := make([]ticketspec.ManifestRow, 0, len(plan.Tickets))
	bodies := map[string]string{}
	for _, t := range plan.Tickets {
		var what, accept string
		if old, err := os.ReadFile(filepath.Join(dir, t.BodyFileName())); err == nil {
			what, accept = ticketspec.AgentParts(string(old))
		}
		bodies[t.BodyFileName()] = ticketspec.RenderDraftBody(t, plan.Scenario, what, accept)
		rows = append(rows, ticketspec.ManifestRow{Slug: t.Slug, Type: t.Type, BlockedBy: t.BlockedBy, Window: t.Window, Body: t.BodyFileName()})
	}
	misses = append(claimMisses(&plan, root, bodies), misses...)

	existing, err := os.ReadFile(o.ManifestPath)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	out, removed, err := ticketspec.AppendDraftManifest(existing, rows)
	if err != nil {
		return err
	}
	for name, body := range bodies {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			return err
		}
	}
	if err := os.WriteFile(o.ManifestPath, out, 0o644); err != nil {
		return err
	}
	for _, name := range removed {
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	for _, r := range rows {
		fmt.Fprintf(w, "%s: %s\n", r.Slug, r.Body)
	}
	for _, m := range misses {
		fmt.Fprintf(w, "miss: %s\n", m)
	}
	if note := finder.goplsNote(); note != "" {
		fmt.Fprintf(w, "note: %s\n", note)
	}
	fmt.Fprintf(w, "draft took %s\n", time.Since(start).Round(time.Millisecond))
	if len(misses) > 0 {
		return &cmdbase.ExitError{Code: 1}
	}
	return nil
}
