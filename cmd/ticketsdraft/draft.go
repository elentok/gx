// Package ticketsdraft holds `gx tickets draft`, which writes a publish
// manifest and body skeletons from a draft plan. Root hands it to tickets.New
// as an extra command. `draft submit` records each handed-in body in the
// progress file beside the manifest, which publish gates on.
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
	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/selfbuild"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketspec"
)

// Deps is the hooks of the draft verb.
type Deps struct {
	cmdbase.Env
	// CommandTree is the whole gx command tree, which quoted commands are checked
	// against.
	CommandTree func() *cobra.Command
	// Delegation has a gx checkout's own build judge those commands instead; nil
	// always uses CommandTree.
	Delegation *selfbuild.Delegation
}

// commandChecker is the judge of one run started in cwd. The caller closes it.
func (d Deps) commandChecker(cwd string) *claimlint.Commands {
	return claimlint.NewCommands(d.CommandTree(), d.Env, d.Delegation, cwd)
}

// New returns `gx tickets draft`.
func New(d Deps) *cobra.Command {
	var planPath, manifestPath string
	var noGopls bool
	c := &cobra.Command{
		Use:   "draft <project:epic> --plan <plan.yaml> [--manifest <manifest.yaml>]",
		Short: "write a publish manifest and body skeletons from a draft plan",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if planPath == "" {
				return fmt.Errorf("draft needs --plan <plan.yaml>")
			}
			cwd, err := d.Getwd()
			if err != nil {
				return err
			}
			manifest, design, err := d.draftManifest(cwd, args[0], manifestPath)
			if err != nil {
				return err
			}
			err = d.runDraft(draftOptions{
				Cwd: cwd, Env: d.Env.Env, EpicArg: args[0], PlanPath: planPath, ManifestPath: manifest,
				Design: design, NoGopls: noGopls,
			}, c.OutOrStdout())
			ticketref.PingServer(d.Env, manifest)
			return err
		},
	}
	c.AddCommand(newSubmitCmd(d))
	c.AddCommand(newResumeCmds(d)...)
	c.Flags().StringVar(&planPath, "plan", "", "the draft plan (YAML)")
	c.Flags().StringVar(&manifestPath, "manifest", "", "publish manifest to write or extend, body files go next to it; only for an epic with no Design")
	c.Flags().BoolVar(&noGopls, "no-gopls", false, "find callers with rg only, never gopls")
	return c
}

// draftManifest places the draft files of epicArg. A Design keeps them in the
// drafts folder of its map; any other epic names its manifest itself.
func (d Deps) draftManifest(cwd, epicArg, flag string) (manifest string, design bool, err error) {
	projectDir, project, name, err := tickets.ResolveEpicTarget(d.Dirs(), cwd, epicArg)
	if err != nil {
		return "", false, err
	}
	base, manifest := ticketspec.DesignDrafts(projectDir, name)
	switch {
	case manifest == "" && flag == "":
		return "", false, fmt.Errorf("%s:%s belongs to no Design: name the manifest with --manifest <manifest.yaml>", project, name)
	case manifest == "":
		return flag, false, nil
	case flag != "":
		return "", false, fmt.Errorf("%s:%s is a Design, so gx keeps its draft files in %s: drop --manifest", project, base, filepath.Dir(manifest))
	}
	return manifest, true, nil
}

// draftOptions is everything one draft run needs besides its output writer.
type draftOptions struct {
	Cwd          string
	Env          []string
	EpicArg      string
	PlanPath     string
	ManifestPath string
	// Design means ManifestPath sits in the drafts folder of a map: gx creates
	// that folder and reads the map's code areas.
	Design  bool
	NoGopls bool
}

// runDraft renders every ticket of the plan. A re-run keeps the writer parts
// of an existing body, and deletes the body file of a slug the plan dropped.
// It then checks the plan's names against the checkout at cwd and exits
// non-zero when any is missing or a handed-in body is refused; the files are
// written either way.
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
	dir := filepath.Dir(o.ManifestPath)
	var mapBody string
	if o.Design {
		mapBody = tickets.LoadEpicTicketMD(filepath.Dir(dir)).Body
	}
	if err := ticketspec.ApplyCodeAreas(&plan, mapBody); err != nil {
		return err
	}
	if o.Design {
		if err := plan.CheckSplit(); err != nil {
			return err
		}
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
	if o.Design {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	// Held from the first body read: a hand-in must not see half a re-render.
	unlock, err := ticketspec.LockProgress(o.ManifestPath)
	if err != nil {
		return err
	}
	defer unlock()
	rows := make([]ticketspec.ManifestRow, 0, len(plan.Tickets))
	bodies := map[string]string{}
	skeletons := map[string]string{}
	for _, t := range plan.Tickets {
		var parts ticketspec.WriterParts
		if old, err := os.ReadFile(filepath.Join(dir, t.BodyFileName())); err == nil {
			parts = ticketspec.ParseWriterParts(string(old))
		}
		bodies[t.BodyFileName()] = ticketspec.RenderDraftBody(t, plan.Scenario, parts)
		skeletons[t.BodyFileName()] = ticketspec.RenderDraftBody(t, plan.Scenario, ticketspec.WriterParts{})
		rows = append(rows, ticketspec.ManifestRow{Slug: t.Slug, Type: t.Type, BlockedBy: t.BlockedBy, Window: t.Window, Body: t.BodyFileName()})
	}
	// Only the generated text is linted: writer text may name things it plans.
	misses = append(claimMisses(&plan, root, skeletons), misses...)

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
	fmt.Fprintf(w, "manifest: %s\n", o.ManifestPath)
	fmt.Fprintf(w, "estimate: %s\n", ticketspec.EstimatePlanSize(plan.Tickets))
	for _, t := range plan.Tickets {
		writer := "main session"
		if t.Writer > 0 {
			writer = fmt.Sprintf("writer %d", t.Writer)
		}
		fmt.Fprintf(w, "%s (%s): %s\n", t.Slug, writer, filepath.Join(dir, t.BodyFileName()))
	}
	for _, m := range misses {
		fmt.Fprintf(w, "miss: %s\n", m)
	}
	if note := finder.goplsNote(); note != "" {
		fmt.Fprintf(w, "note: %s\n", note)
	}
	refused, err := d.recordDraft(o, plan.Tickets, w)
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "draft took %s\n", time.Since(start).Round(time.Millisecond))
	if len(misses) > 0 || refused {
		return &cmdbase.ExitError{Code: 1}
	}
	return nil
}
