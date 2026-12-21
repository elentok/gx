// Package worktreeadd is `gx worktrees add`: a thin client of the server route
// that makes one worktree and a same-name branch from the project's trunk.
package worktreeadd

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/serverapi/apicall"
	"github.com/elentok/gx/server/wire/ops"
)

// New builds `gx worktrees add <name> --project <p> [--json]`. The project is
// never guessed from the working directory: without --project it fails and
// makes nothing.
func New(d cmdbase.Env) *cobra.Command {
	var project string
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "add <name> --project <project>",
		Short: "make a worktree and a branch of the same name from trunk (asks the server)",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if project == "" {
				return fmt.Errorf("--project is required: gx does not guess the project from the folder")
			}
			cl, ctx, err := apicall.WebClient(d, c)
			if err != nil {
				return err
			}
			return apicall.RunWebCall(ctx, func(ctx context.Context) (ops.WorktreeAddResult, error) {
				return cl.AddWorktree(ctx, ops.WorktreeAddRequest{Project: project, Name: args[0]})
			}, "add worktree", jsonOut, c.OutOrStdout(), func(res ops.WorktreeAddResult) error {
				_, err := fmt.Fprintln(c.OutOrStdout(), res.Path)
				return err
			})
		},
	}
	cmd.Flags().StringVar(&project, "project", "", "the project to add the worktree to (required)")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}
