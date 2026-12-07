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
	"github.com/elentok/gx/tickets"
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
	commands := d.commandChecker(cwd)
	defer commands.Close()
	checker, err := d.bodyChecker(cwd, epicArg, manifest, commands)
	if err != nil {
		return err
	}
	report, err := handIn(checker, manifest, row)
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
	return &cmdbase.ExitError{Code: 1}
}

// bodyChecker reads the manifest's bodies and what they are checked against.
func (d Deps) bodyChecker(cwd, epicArg, manifest string, commands *claimlint.Commands) (ticketspec.BodyChecker, error) {
	var none ticketspec.BodyChecker
	projectDir, _, name, err := tickets.ResolveEpicTarget(d.Dirs(), cwd, epicArg)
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
	// A Design's tickets are published into its first Slice, whichever of the
	// Design or Slice addresses was passed.
	mapName, designPath := ticketspec.DesignDrafts(projectDir, name)
	existing := name
	if designPath != "" {
		first, ok, err := slicelookup.FirstOf(projectDir, mapName)
		if err != nil {
			return none, err
		}
		if ok {
			existing = first
		}
	}
	checker := ticketspec.BodyChecker{
		Entries:    entries,
		Env:        ticketspec.NewLintEnv(co.Root, commands.Check),
		ProjectDir: filepath.Clean(projectDir),
		MapName:    mapName,
		Canon: func(addr string) string {
			if a, _, err := ticketref.FindWriteTicket(d.Dirs(), cwd, addr); err == nil {
				return a.String()
			}
			return addr
		},
	}
	for _, t := range tickets.LoadEpicAt(filepath.Join(projectDir, existing)).Tickets {
		checker.Existing = append(checker.Existing, ticketspec.LintEntry{Name: t.DisplayNumber(), Type: t.Type, Body: t.Body, BlockedBy: t.BlockedBy})
	}
	return checker, nil
}

// handIn checks the body of row and records the verdict in it.
func handIn(c ticketspec.BodyChecker, manifest string, row *ticketspec.TicketProgress) (ticketspec.BodyReport, error) {
	for _, e := range c.Entries {
		if e.Slug != row.Slug {
			continue
		}
		if _, err := os.Stat(filepath.Join(filepath.Dir(manifest), e.BodyFile)); err != nil {
			return ticketspec.BodyReport{}, fmt.Errorf("%s: %w", row.Slug, err)
		}
		report := c.Check(e)
		row.Problems = report.Problems()
		row.State = ticketspec.ProgressWritten
		if len(row.Problems) > 0 {
			row.State = ticketspec.ProgressRefused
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
