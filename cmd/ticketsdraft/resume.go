package ticketsdraft

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/tickets/ticketspec"
)

// newResumeCmds returns the verbs for a failed writer and for a resume. All
// their state is the manifest and its progress file.
func newResumeCmds(d Deps) []*cobra.Command {
	var resumeManifest string
	resume := &cobra.Command{
		Use:   "resume <project:epic> [--manifest <manifest.yaml>]",
		Short: "print which tickets still go to a writer and which to the Main agent",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			cwd, err := d.Getwd()
			if err != nil {
				return err
			}
			manifest, _, design, err := d.draftManifest(cwd, args[0], resumeManifest)
			if err != nil {
				return err
			}
			return printResume(c.OutOrStdout(), args[0], resumeManifest, manifest, design != "")
		},
	}
	resume.Flags().StringVar(&resumeManifest, "manifest", "", manifestUsage)
	return []*cobra.Command{
		resume,
		newRowCmd(d, "retry", "record a writer retry, before the retry writer starts", (*ticketspec.TicketProgress).Retry),
		newRowCmd(d, "takeover", "move tickets whose retry is spent to the Main agent, before it writes them", (*ticketspec.TicketProgress).TakeOver),
	}
}

const manifestUsage = "the manifest `draft` wrote; only for an epic with no Design"

func (d Deps) verbManifest(epicArg, flag string) (string, error) {
	cwd, err := d.Getwd()
	if err != nil {
		return "", err
	}
	manifest, _, _, err := d.draftManifest(cwd, epicArg, flag)
	return manifest, err
}

// newRowCmd returns a verb that applies change to the progress rows of slugs.
func newRowCmd(d Deps, name, short string, change func(*ticketspec.TicketProgress) error) *cobra.Command {
	var manifestFlag string
	c := &cobra.Command{
		Use:   name + " <project:epic> <slug>... [--manifest <manifest.yaml>]",
		Short: short,
		Args:  cobra.MinimumNArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			manifest, err := d.verbManifest(args[0], manifestFlag)
			if err != nil {
				return err
			}
			if err := changeRows(manifest, args[1:], change); err != nil {
				return err
			}
			ticketref.PingServer(d.Env, manifest)
			fmt.Fprintf(c.OutOrStdout(), "%s recorded: %s\n", name, strings.Join(args[1:], " "))
			return nil
		},
	}
	c.Flags().StringVar(&manifestFlag, "manifest", "", manifestUsage)
	return c
}

// changeRows writes nothing unless change accepts every slug.
func changeRows(manifest string, slugs []string, change func(*ticketspec.TicketProgress) error) error {
	if _, err := os.Stat(manifest); err != nil {
		return fmt.Errorf("no draft manifest: %w", err)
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
	for _, slug := range slugs {
		row := progress.Ticket(slug)
		if row == nil {
			return fmt.Errorf("%q is not a drafted ticket of %s", slug, manifest)
		}
		if err := change(row); err != nil {
			return fmt.Errorf("%s: %w", slug, err)
		}
	}
	return ticketspec.WriteProgress(manifest, progress)
}

// printResume records nothing: an ended agent is not a writer failure.
func printResume(w io.Writer, epicArg, manifestFlag, manifest string, design bool) error {
	progress, err := ticketspec.ReadProgress(manifest)
	if err != nil {
		return err
	}
	// With no rows, draft stopped before anything could be handed in.
	if _, err := os.Stat(manifest); os.IsNotExist(err) || len(progress.Tickets) == 0 {
		fmt.Fprintln(w, "no draft manifest: plan from the start")
		return nil
	}
	entries, err := ticketspec.LoadBodies(manifest)
	if err != nil {
		return err
	}
	bodies := map[string]string{}
	for _, e := range entries {
		bodies[e.Slug] = filepath.Join(filepath.Dir(manifest), e.BodyFile)
	}

	fmt.Fprintf(w, "manifest: %s\n", manifest)
	if design {
		if err := printSplitState(w, manifest); err != nil {
			return err
		}
	}
	var unrecorded []string
	left := 0
	for _, row := range progress.Tickets {
		body, listed := bodies[row.Slug]
		if !listed || row.State == ticketspec.ProgressWritten {
			continue
		}
		left++
		who := fmt.Sprintf("writer %d", row.Writer)
		if row.Writer == 0 || row.Retried() {
			who = "Main agent"
			if row.Writer != 0 {
				unrecorded = append(unrecorded, row.Slug)
			}
		}
		fmt.Fprintf(w, "%s: %s %s\n", who, row.Slug, body)
	}
	if left == 0 {
		fmt.Fprintln(w, "every ticket is handed in")
	}
	if len(unrecorded) > 0 {
		var flag string
		if manifestFlag != "" {
			flag = " --manifest " + manifestFlag
		}
		fmt.Fprintf(w, "record the move first: gx tickets draft takeover %s %s%s\n", epicArg, strings.Join(unrecorded, " "), flag)
	}
	return nil
}
