package ticketsdraft

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/cmd/claimlint"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/mockapprovals"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/renderdata"
	"github.com/elentok/gx/tickets/slicelookup"
	"github.com/elentok/gx/tickets/ticketspec"
)

func newSubmitCmd(d Deps) *cobra.Command {
	var manifestFlag string
	c := &cobra.Command{
		Use:   "submit <project:epic> <slug> [--manifest <manifest.yaml>]",
		Short: "check one written ticket body and record it in the progress file",
		Args:  cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			cwd, err := d.Getwd()
			if err != nil {
				return err
			}
			manifest, _, _, err := d.draftManifest(cwd, args[0], manifestFlag)
			if err != nil {
				return err
			}
			err = d.runSubmit(cwd, args[0], manifest, args[1], c.OutOrStdout())
			// The store watcher ignores the progress file, so tell the server.
			ticketref.PingServer(d.Env, manifest)
			return err
		},
	}
	c.Flags().StringVar(&manifestFlag, "manifest", "", "the manifest `draft` wrote; only for an epic with no Design")
	return c
}

// runSubmit hands in the body of slug: it is counted as written, or refused
// with its problems and a non-zero exit.
func (d Deps) runSubmit(cwd, epicArg, manifest, slug string, w io.Writer) error {
	if _, err := os.Stat(manifest); err != nil {
		return fmt.Errorf("no draft manifest; run `gx tickets draft` first: %w", err)
	}
	unlock, err := ticketspec.LockProgress(manifest)
	if err != nil {
		return err
	}
	defer unlock()

	progress, err := ticketspec.ReadProgress(manifest)
	if err != nil {
		return err
	}
	row := progress.Ticket(slug)
	if row == nil {
		return fmt.Errorf("%q is not a drafted ticket of %s; run `gx tickets draft` first", slug, manifest)
	}
	file, err := ticketspec.LoadWriterFile(manifest, slug)
	if err != nil {
		return err
	}
	mockStates, err := mergeParts(manifest, slug, file)
	if err != nil {
		return err
	}
	rewritten, err := expandBodyFile(cwd, manifest, slug)
	if err != nil {
		return err
	}
	commands := d.commandChecker(cwd)
	defer commands.Close()
	checker, err := d.bodyChecker(cwd, epicArg, manifest, commands)
	if err != nil {
		return err
	}
	report, err := handIn(checker, manifest, row, file.Dropped(mockStates))
	if err != nil {
		return err
	}
	row.HandedInAt = time.Now().UTC()
	if row.State == ticketspec.ProgressRefused && progress.Refusals != nil {
		*progress.Refusals++
	}
	if err := ticketspec.WriteProgress(manifest, progress); err != nil {
		return err
	}
	for _, path := range rewritten {
		fmt.Fprintf(w, "rewrote %s to skills/%s\n", path, path)
	}
	for _, warning := range report.Warnings {
		fmt.Fprintf(w, "warning: %s\n", warning)
	}
	if skip := checker.Env.SizeSkip; skip != "" {
		fmt.Fprintf(w, "skipped: %s\n", skip)
	}
	if judgedBy := commands.JudgedBy(); judgedBy != "" {
		fmt.Fprintln(w, judgedBy)
	}
	if row.State == ticketspec.ProgressWritten {
		fmt.Fprintf(w, "%s: written\n", slug)
		return nil
	}
	printRefused(w, *row)
	if report.Marker && !file.Exists {
		fmt.Fprintf(w, "expected the writer file: %s\n", file.Path)
	}
	return &cmdbase.ExitError{Code: 1}
}

// mergeParts renders the body of slug again with the parts of its writer file,
// and reports whether the ticket has mock states. With no writer file it does
// nothing.
func mergeParts(manifest, slug string, file ticketspec.WriterFile) (mockStates bool, err error) {
	if !file.Exists {
		return false, nil
	}
	data, err := renderdata.Read(manifest)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	t, ok := data.Ticket(slug)
	if !ok {
		return false, fmt.Errorf("%s: no saved render data for this draft; run `gx tickets draft` again", slug)
	}
	body := ticketspec.RenderDraftBody(t, data.Scenario, ticketspec.ParseWriterFileParts(file.Content))
	return len(t.MockStates) > 0, os.WriteFile(filepath.Join(filepath.Dir(manifest), t.BodyFileName()), []byte(body), 0o644)
}

// expandBodyFile writes the body of slug with its short skill paths expanded,
// and returns those paths. A missing body is left for handIn to report.
func expandBodyFile(cwd, manifest, slug string) ([]string, error) {
	co, err := claimlint.CheckoutAt(cwd)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(filepath.Dir(manifest), ticketspec.DraftBodyPrefix+slug+".md")
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	body, rewritten := ticketspec.ExpandSkillPaths(co.Root, string(data))
	if len(rewritten) == 0 {
		return nil, nil
	}
	return rewritten, os.WriteFile(path, []byte(body), 0o644)
}

// bodyChecker reads the manifest's bodies and what they are checked against.
func (d Deps) bodyChecker(cwd, epicArg, manifest string, commands *claimlint.Commands) (ticketspec.BodyChecker, error) {
	var none ticketspec.BodyChecker
	checker, epicDir, err := d.mockChecker(cwd, epicArg)
	if err != nil {
		return none, err
	}
	co, err := claimlint.CheckoutAt(cwd)
	if err != nil {
		return none, err
	}
	entries, err := ticketspec.LoadBodies(manifest)
	if err != nil {
		return none, err
	}
	checker.Entries = entries
	checker.Env = ticketspec.NewLintEnv(co.Root, commands.Check).WithArchive(checker.ProjectDir)
	checker.Canon = func(addr string) string {
		if a, _, err := ticketref.FindWriteTicket(d.Dirs(), cwd, addr); err == nil {
			return a.String()
		}
		return addr
	}
	for _, t := range tickets.LoadEpicAt(epicDir).Tickets {
		checker.Existing = append(checker.Existing, ticketspec.LintEntry{Name: t.DisplayNumber(), Type: t.Type, Body: t.Body, BlockedBy: t.BlockedBy})
	}
	return checker, nil
}

// mockChecker is the part of a BodyChecker that judges mock files, which draft
// and hand-in must build alike. epicDir holds the already published tickets.
func (d Deps) mockChecker(cwd, epicArg string) (c ticketspec.BodyChecker, epicDir string, err error) {
	projectDir, _, name, err := tickets.ResolveEpicTarget(d.Dirs(), cwd, epicArg)
	if err != nil {
		return c, "", err
	}
	// A Design's tickets are published into its first Slice, whichever of the
	// Design or Slice addresses was passed.
	mapName, designPath := ticketspec.DesignDrafts(projectDir, name)
	existing := name
	if designPath != "" {
		first, ok, err := slicelookup.FirstOf(projectDir, mapName)
		if err != nil {
			return c, "", err
		}
		if ok {
			existing = first
		}
	}
	epicDir = filepath.Join(projectDir, existing)
	c.ProjectDir = filepath.Clean(projectDir)
	c.MapName = mapName
	c.Removed = mockapprovals.RemovedIn(epicDir)
	return c, epicDir, nil
}

// handIn checks the body of row and records the verdict in it. Text its writer
// file would lose refuses it too, so a re-check cannot accept that loss.
func handIn(c ticketspec.BodyChecker, manifest string, row *ticketspec.TicketProgress, dropped []string) (ticketspec.BodyReport, error) {
	for _, e := range c.Entries {
		if e.Slug != row.Slug {
			continue
		}
		if _, err := os.Stat(filepath.Join(filepath.Dir(manifest), e.BodyFile)); err != nil {
			return ticketspec.BodyReport{}, fmt.Errorf("%s: %w", row.Slug, err)
		}
		report := c.Check(e)
		row.Problems = append(dropped, report.Problems()...)
		row.State = ticketspec.ProgressWritten
		if len(row.Problems) > 0 {
			row.State = ticketspec.ProgressRefused
			row.LastProblems = slices.Clone(row.Problems)
		}
		return report, nil
	}
	return ticketspec.BodyReport{}, fmt.Errorf("%q is not in %s", row.Slug, manifest)
}

func printRefused(w io.Writer, row ticketspec.TicketProgress) {
	fmt.Fprintf(w, "%s: refused, %d problem(s)\n", row.Slug, len(row.Problems))
	for _, p := range row.Problems {
		fmt.Fprintf(w, "- %s\n", p)
	}
}
