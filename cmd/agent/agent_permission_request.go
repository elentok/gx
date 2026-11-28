package agent

import (
	"io"

	"github.com/spf13/cobra"
)

// newAgentPermissionRequestCmd is kept for Codex sessions that started with a
// PermissionRequest hook naming it. Printing nothing leaves the approval to
// Codex.
func newAgentPermissionRequestCmd() *cobra.Command {
	return &cobra.Command{
		Use:           "permission-request",
		Short:         "Retired PermissionRequest hook: leaves the approval to Codex",
		Hidden:        true,
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(c *cobra.Command, _ []string) error {
			// Codex writes the payload; leaving it unread could break its pipe.
			_, err := io.Copy(io.Discard, c.InOrStdin())
			return err
		},
	}
}
