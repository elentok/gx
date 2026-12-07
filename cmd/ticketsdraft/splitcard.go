package ticketsdraft

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketspec"
)

func newConfirmSplitCmd(d Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "confirm-split <project:epic>",
		Short: "record the drafted split as the one the Person confirmed",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			cwd, err := d.Getwd()
			if err != nil {
				return err
			}
			projectDir, project, name, err := tickets.ResolveEpicTarget(d.Dirs(), cwd, args[0])
			if err != nil {
				return err
			}
			base, manifest := ticketspec.DesignDrafts(projectDir, name)
			if manifest == "" {
				return fmt.Errorf("%s:%s belongs to no Design: there is no split to confirm", project, base)
			}
			if err := confirmSplitOf(c.OutOrStdout(), manifest); err != nil {
				return err
			}
			ticketref.PingServer(d.Env, manifest)
			return nil
		},
	}
}

func confirmSplitOf(w io.Writer, manifest string) error {
	// Before the lock, which would create a file.
	if _, err := os.Stat(manifest); err != nil {
		return fmt.Errorf("no draft manifest: %w", err)
	}
	unlock, err := ticketspec.LockProgress(manifest)
	if err != nil {
		return err
	}
	defer unlock()
	m, err := ticketspec.LoadManifest(manifest)
	if err != nil {
		return err
	}
	progress, err := ticketspec.ReadProgress(manifest)
	if err != nil {
		return err
	}
	progress.ConfirmedSplit = ticketspec.SplitOf(m)
	if err := ticketspec.WriteProgress(manifest, progress); err != nil {
		return err
	}
	for i, s := range progress.ConfirmedSplit {
		var parts []string
		if s.Title != "" {
			parts = append(parts, s.Title)
		}
		if len(s.Stories) > 0 {
			parts = append(parts, "stories "+strings.Join(s.Stories, ", "))
		}
		if s.Refactor {
			parts = append(parts, "pure refactor")
		}
		if s.OverLimit {
			parts = append(parts, "over the limit")
		}
		if len(parts) == 0 {
			parts = []string{"the whole plan"}
		}
		fmt.Fprintf(w, "slice %d: %s\n", i+1, strings.Join(parts, ": "))
	}
	return nil
}

// printSplitState writes the lines a Design Agent reads after the manifest line:
// whether to show the split card, and where the copy of the plan is.
func printSplitState(w io.Writer, manifest string) error {
	m, err := ticketspec.LoadManifest(manifest)
	if err != nil {
		return err
	}
	progress, err := ticketspec.ReadProgress(manifest)
	if err != nil {
		return err
	}
	card := "not needed"
	if ticketspec.SplitCardNeeded(progress.ConfirmedSplit, ticketspec.SplitOf(m)) {
		card = "needed"
	}
	fmt.Fprintf(w, "split card: %s\n", card)
	planCopy := filepath.Join(filepath.Dir(manifest), ticketspec.DraftPlanName)
	if _, err := os.Stat(planCopy); err == nil {
		fmt.Fprintf(w, "plan: %s\n", planCopy)
	}
	return nil
}
