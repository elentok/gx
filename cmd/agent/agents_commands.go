package agent

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
)

func newAgentsCommandsCmd(d Deps) *cobra.Command {
	var jsonOut bool
	var kind, project, dir, harness string
	cmd := &cobra.Command{
		Use:   "commands [<session>] [--kind '$'] | --project <p> --dir <d> [--harness <h>]",
		Short: "list the slash commands (or $ skills) a session or project dir offers",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			id := ""
			if len(args) == 1 {
				id = args[0]
			}
			if (id == "") == (project == "") {
				return fmt.Errorf("give either a session or --project with --dir")
			}
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			return runAgentsCommands(c.Context(), cl, c.OutOrStdout(), jsonOut, id, project, dir, harness, kind)
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit structured JSON instead of human-readable text")
	cmd.Flags().StringVar(&kind, "kind", "/", "which list: / for commands, $ for skills")
	cmd.Flags().StringVar(&project, "project", "", "list for a project dir (with --dir)")
	cmd.Flags().StringVar(&dir, "dir", "", "the project root or one of its worktrees")
	cmd.Flags().StringVar(&harness, "harness", "", "the harness to list for a project dir (default claude)")
	return cmd
}

func runAgentsCommands(ctx context.Context, cl *apiclient.Client, w io.Writer, jsonOut bool, id, project, dir, harness, kind string) error {
	res, err := cl.Sessions.Commands(ctxOrBackground(ctx), id, project, dir, harness, kind)
	if err != nil {
		return fmt.Errorf("server read failed (is `gx server` running?): %w", err)
	}
	if jsonOut {
		return cmdbase.EncodeProvenance(w, res, cmdbase.ViaServer, cmdbase.CallerActor(os.Getwd))
	}
	for _, e := range res.Entries {
		if _, err := fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", e.Name, e.ArgHint, e.Source, e.Description); err != nil {
			return err
		}
	}
	if res.Degraded {
		_, err := fmt.Fprintln(w, "(degraded: the harness did not answer, built-ins only)")
		return err
	}
	return nil
}
