// Package ticketsdraft holds `gx tickets draft`, which writes a publish
// manifest and body skeletons from a draft plan. Root hands it to tickets.New
// as an extra command. `draft submit` records each handed-in body in the
// progress file beside the manifest, which publish gates on.
package ticketsdraft

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/cmd/claimlint"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/selfbuild"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicname"
	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/renderdata"
	designslices "github.com/elentok/gx/tickets/slices"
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
	var noLSP bool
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
			manifest, project, design, err := d.draftManifest(cwd, args[0], manifestPath)
			if err != nil {
				return err
			}
			err = d.runDraft(draftOptions{
				Cwd: cwd, Env: d.Env.Env, EpicArg: args[0], PlanPath: planPath, ManifestPath: manifest,
				Project: project, Design: design, NoLSP: noLSP,
			}, c.OutOrStdout())
			ticketref.PingServer(d.Env, manifest)
			return err
		},
	}
	c.AddCommand(newSubmitCmd(d), newConfirmSplitCmd(d), newContextCmd(d))
	c.AddCommand(newResumeCmds(d)...)
	c.Flags().StringVar(&planPath, "plan", "", "the draft plan (YAML)")
	c.Flags().StringVar(&manifestPath, "manifest", "", "publish manifest to write or extend, body files go next to it; only for an epic with no Design")
	c.Flags().BoolVar(&noLSP, "no-lsp", false, "find callers and usages with rg only, never a language server")
	return c
}

// draftManifest places the draft files of epicArg. A Design keeps them in the
// drafts folder of its map; any other epic names its manifest itself. design is
// the Design's name, empty for an epic with none.
func (d Deps) draftManifest(cwd, epicArg, flag string) (manifest, project, design string, err error) {
	projectDir, project, name, err := tickets.ResolveEpicTarget(d.Dirs(), cwd, epicArg)
	if err != nil {
		return "", "", "", err
	}
	base, manifest := ticketspec.DesignDrafts(projectDir, name)
	switch {
	case manifest == "" && flag == "":
		return "", "", "", fmt.Errorf("%s:%s belongs to no Design: name the manifest with --manifest <manifest.yaml>", project, name)
	case manifest == "":
		return flag, project, "", nil
	case flag != "":
		return "", "", "", fmt.Errorf("%s:%s is a Design, so gx keeps its draft files in %s: drop --manifest", project, base, filepath.Dir(manifest))
	}
	return manifest, project, base, nil
}

// ownSlices is the Design's list, extended by the Slices of the manifest's
// publish that exist but a stopped run did not list.
func ownSlices(listed []designslices.Entry, manifest, projectDir, project string) ([]designslices.Entry, error) {
	// A first draft has no manifest, and AppendDraftManifest reports a bad one.
	m, err := ticketspec.LoadManifest(manifest)
	if err != nil {
		return listed, nil
	}
	record, err := ticketspec.ReadPublished(manifest)
	if err != nil {
		return nil, err
	}
	// Created Slices that are not listed stay untitled, after the listed ones.
	out := slices.Clone(listed)
	for _, s := range m.Slices {
		if slices.ContainsFunc(listed, func(e designslices.Entry) bool { return e.Epic == s.Epic }) {
			continue
		}
		if !record.SliceCreated(project+":"+s.Epic, filepath.Join(projectDir, s.Epic)) {
			break
		}
		out = append(out, designslices.Entry{Epic: s.Epic})
	}
	return out, nil
}

// namedSplit is the plan's split with the epic name of every Slice. mapDir is
// the Design's folder; a plan with no `slices` is one Slice.
func namedSplit(plan ticketspec.DraftPlan, manifest, mapDir, project, design string) (ticketspec.ManifestSplit, error) {
	split := plan.Split()
	if len(split.Slices) == 0 {
		split.Slices = []ticketspec.SliceRecord{{}}
	}
	entry := tickets.LoadEpicTicketMD(mapDir)
	projectDir := filepath.Dir(mapDir)
	listed, err := ownSlices(entry.Slices, manifest, projectDir, project)
	if err != nil {
		return split, err
	}
	titles := make([]string, len(split.Slices))
	for i, s := range split.Slices {
		titles[i] = s.Title
	}
	names, err := epicname.SliceNames(projectDir, project, epicname.Design{
		Name: design, Branch: cmp.Or(entry.BranchName, design), Listed: listed,
	}, titles)
	if err != nil {
		return split, err
	}
	for i, name := range names {
		split.Slices[i].Epic = name
	}
	for i, s := range plan.Slices {
		needs := []string{}
		for j, earlier := range plan.Slices[:i] {
			if slices.Contains(s.Needs, earlier.Title) {
				needs = append(needs, names[j])
			}
		}
		split.Slices[i].Needs = &needs
	}
	return split, nil
}

// printSlices writes one line per Slice of a Design's draft.
func printSlices(w io.Writer, plan ticketspec.DraftPlan, split ticketspec.ManifestSplit) {
	for i, s := range split.Slices {
		name, own := s.Epic, plan.Tickets
		if plan.Slices != nil {
			name, own = s.Epic+": "+s.Title, plan.SliceTickets(i)
		}
		size := ticketspec.EstimatePlanSize(own)
		needs := ""
		if s.Needs != nil && len(*s.Needs) > 0 {
			needs = ", needs " + strings.Join(*s.Needs, ", ")
		}
		fmt.Fprintf(w, "slice %d: %s: %d tickets, %d code files, %d changed lines%s\n", i+1, name, len(own), size.Files, size.Lines, needs)
	}
}

// checkSplit refuses a split that does not hold, and a Design plan that needs
// one. root is the checkout the spec is read from.
func checkSplit(plan ticketspec.DraftPlan, design, root string) error {
	switch {
	case plan.Slices == nil && design == "":
		return nil
	case plan.Slices == nil:
		return plan.CheckSplit()
	case design == "":
		return errors.Join(errors.New("slices: only a Design's spec splits, and this epic has no Design"), plan.CheckSlices(nil))
	}
	stories, err := ticketspec.SpecStories(root, design)
	return errors.Join(err, plan.CheckSlices(stories))
}

// draftOptions is everything one draft run needs besides its output writer.
type draftOptions struct {
	Cwd          string
	Env          []string
	EpicArg      string
	PlanPath     string
	ManifestPath string
	Project      string
	// Design is set when ManifestPath sits in the drafts folder of its map: gx
	// creates that folder and reads the map's code areas.
	Design string
	NoLSP  bool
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
	if o.Design != "" {
		mapBody = tickets.LoadEpicTicketMD(filepath.Dir(dir)).Body
	}
	if err := ticketspec.ApplyCodeAreas(&plan, mapBody); err != nil {
		return err
	}
	co, err := claimlint.CheckoutAt(o.Cwd)
	if err != nil {
		return err
	}
	root := co.Root
	if err := checkSplit(plan, o.Design, root); err != nil {
		return err
	}
	mocks, _, err := d.mockChecker(o.Cwd, o.EpicArg)
	if err != nil {
		return err
	}
	// A held name refuses here, before any file is written.
	split := plan.Split()
	if o.Design != "" {
		if split, err = namedSplit(plan, o.ManifestPath, filepath.Dir(dir), o.Project, o.Design); err != nil {
			return err
		}
	}
	finder := newCallerFinder(root, co.Commit, o.Env, o.NoLSP)
	finder.epic = logEpic(o.Project, o.Design, o.EpicArg)
	defer finder.close()
	misses, callers := draftMisses(&plan, root, finder)
	for i := range plan.Tickets {
		plan.Tickets[i].Callers = callers
	}
	if o.Design != "" {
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
	sliceOf := plan.SliceOf()
	for _, t := range plan.Tickets {
		var parts ticketspec.WriterParts
		// The writer file, when there is one, is the only source of the parts.
		for _, name := range []string{ticketspec.PartsFileName(t.Slug), t.BodyFileName()} {
			if old, err := os.ReadFile(filepath.Join(dir, name)); err == nil {
				parts = ticketspec.ParseWriterParts(string(old))
				break
			}
		}
		bodies[t.BodyFileName()], _ = ticketspec.ExpandSkillPaths(root, ticketspec.RenderDraftBody(t, plan.Scenario, parts))
		skeletons[t.BodyFileName()] = ticketspec.RenderDraftBody(t, plan.Scenario, ticketspec.WriterParts{})
		rows = append(rows, ticketspec.ManifestRow{Slug: t.Slug, Type: t.Type, BlockedBy: t.BlockedBy, Slice: sliceOf[t.Slug], Window: t.Window, Body: t.BodyFileName()})
	}
	// Only the generated text is linted: writer text may name things it plans.
	misses = append(claimMisses(&plan, root, skeletons), misses...)
	// gx renders "## Mock check" from the plan, so no writer can fix such a miss.
	for _, t := range plan.Tickets {
		for _, m := range mockmisses.Misses(mocks.ProjectDir, mocks.MapName, skeletons[t.BodyFileName()], mocks.Removed) {
			misses = append(misses, t.Slug+": "+m)
		}
	}

	existing, err := os.ReadFile(o.ManifestPath)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	out, removed, rerun, err := ticketspec.AppendDraftManifest(existing, split, rows)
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
	if err := renderdata.Write(o.ManifestPath, renderdata.Data{Scenario: plan.Scenario, Tickets: plan.Tickets}); err != nil {
		return err
	}
	if o.Design != "" {
		if err := os.WriteFile(filepath.Join(dir, ticketspec.DraftPlanName), data, 0o644); err != nil {
			return err
		}
	}
	for _, name := range removed {
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !os.IsNotExist(err) {
			return err
		}
		if slug, ok := strings.CutPrefix(strings.TrimSuffix(name, ".md"), ticketspec.DraftBodyPrefix); ok {
			if err := os.Remove(filepath.Join(dir, ticketspec.PartsFileName(slug))); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	fmt.Fprintf(w, "manifest: %s\n", o.ManifestPath)
	for _, epic := range rerun {
		fmt.Fprintf(w, "dropped the verify entries of Slice %s:%s, which the plan changed: run verify-plan again for it\n", o.Project, cmp.Or(epic, o.Design))
	}
	if o.Design != "" {
		if err := printSplitState(w, o.ManifestPath); err != nil {
			return err
		}
	}
	fmt.Fprintf(w, "estimate: %s\n", ticketspec.EstimatePlanSize(plan.Tickets))
	if o.Design != "" {
		printSlices(w, plan, split)
	}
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

// logEpic is the address language-server calls are logged under: the Design
// (the map epic) when the draft belongs to one, else the epic argument with
// its project.
func logEpic(project, design, epicArg string) string {
	if design != "" {
		return project + ":" + design
	}
	if _, name, ok := tickets.ParseEpicAddress(epicArg); ok {
		return project + ":" + name
	}
	return project + ":" + epicArg
}
