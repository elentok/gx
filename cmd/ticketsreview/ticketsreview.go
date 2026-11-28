// Package ticketsreview builds `gx tickets review-bundle`.
package ticketsreview

import (
	"os"

	"github.com/elentok/gx/cmd/cmdbase"

	"github.com/spf13/cobra"
)

// Deps is `gx tickets review-bundle`'s dependencies: just the shared env.
type Deps struct {
	cmdbase.Env
}

// New builds `gx tickets review-bundle`.
func New(d Deps) *cobra.Command {
	var outDir string
	cmd := &cobra.Command{
		Use:   "review-bundle <project:epic>",
		Short: "write the code-review inputs (per-area diffs, ticket digests, index, spec deviations) into a directory",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			cwd, err := d.Getwd()
			if err != nil {
				return err
			}
			if outDir == "" {
				if outDir, err = os.MkdirTemp("", "review-bundle-"); err != nil {
					return err
				}
			}
			return runTicketsReviewBundle(d, cwd, args[0], outDir, c.OutOrStdout())
		},
	}
	cmd.Flags().StringVar(&outDir, "out", "", "directory to write the bundle into (default: a new temp directory)")
	return cmd
}
