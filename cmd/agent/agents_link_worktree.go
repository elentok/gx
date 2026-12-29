package agent

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/server/wire"
	"github.com/spf13/cobra"
)

// newAgentsLinkWorktreeCmd is `gx agents link-worktree`: it links a chat to a
// worktree of its project, which the chat's Worktree diff then shows.
func newAgentsLinkWorktreeCmd(d Deps) *cobra.Command {
	var jsonOut, clearLink bool
	var session string
	cmd := &cobra.Command{
		Use:   "link-worktree [path]",
		Short: "link the chat to a worktree, or --clear the link",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			hasPath := len(args) == 1
			if (clearLink && hasPath) || (!clearLink && !hasPath) {
				return errors.New("give a path, or --clear")
			}
			if session == "" {
				session = d.Getenv(holder.AgentSessionEnv)
			}
			if session == "" {
				return fmt.Errorf("no chat: pass --session or run inside a chat (%s is not set)", holder.AgentSessionEnv)
			}
			req := wire.SessionLinkWorktreeRequest{ID: session, Clear: clearLink}
			if !clearLink {
				abs, err := filepath.Abs(args[0])
				if err != nil {
					return err
				}
				req.Path = abs
			}
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			return runAgentsSessionCall(c.Context(), c.OutOrStdout(), jsonOut, func(ctx context.Context) (wire.SessionResult, error) {
				return cl.Sessions.LinkWorktree(ctx, req)
			})
		},
	}
	cmd.Flags().BoolVar(&clearLink, "clear", false, "remove the link")
	cmd.Flags().StringVar(&session, "session", "", "the chat's session id (default: $"+holder.AgentSessionEnv+")")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}
