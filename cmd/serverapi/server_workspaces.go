package serverapi

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/serverapi/apicall"
	"github.com/elentok/gx/server/wire"
)

// newServerWorkspacesCmd lists the workspaces and holds the verbs that change them.
func newServerWorkspacesCmd(d Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "workspaces",
		Short: "list the workspaces, or create, rename or delete one through the gx server",
		Args:  cobra.NoArgs,
	}
	var listJSON bool
	list := &cobra.Command{
		Use:   "list",
		Short: "list the workspaces in order",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return cmdbase.ServerRead(d.Dial(), c.Context(), listJSON, c.OutOrStdout(),
				func(ctx context.Context, cl *apiclient.Client) (wire.WorkspaceList, error) {
					return cl.Reads.Workspaces(ctx)
				}, printWorkspaces)
		},
	}
	list.Flags().BoolVar(&listJSON, "json", false, "emit structured JSON instead of human-readable text")
	cmd.AddCommand(list)

	write := func(use, short string, args cobra.PositionalArgs, do func(context.Context, *apiclient.Client, []string) (wire.WorkspaceResult, error)) {
		var jsonOut bool
		v := &cobra.Command{
			Use:   use,
			Short: short,
			Args:  args,
			RunE: func(c *cobra.Command, args []string) error {
				ctx := c.Context()
				if ctx == nil {
					ctx = context.Background()
				}
				cl, err := d.Dial()()
				if err != nil {
					return err
				}
				return runWorkspaceWrite(ctx, c.OutOrStdout(), jsonOut, func(w io.Writer, l []wire.Workspace) error {
					return printWorkspaces(w, wire.WorkspaceList{Workspaces: l})
				}, func() (wire.WorkspaceResult, error) { return do(ctx, cl, args) })
			},
		}
		v.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
		cmd.AddCommand(v)
	}
	cmd.AddCommand(newWorkspaceViewCmd(d))
	write("create <name>", "add a workspace last", cobra.ExactArgs(1),
		func(ctx context.Context, cl *apiclient.Client, a []string) (wire.WorkspaceResult, error) {
			return cl.Admin.CreateWorkspace(ctx, a[0])
		})
	write("rename <name> <new-name>", "rename a workspace; its members follow", cobra.ExactArgs(2),
		func(ctx context.Context, cl *apiclient.Client, a []string) (wire.WorkspaceResult, error) {
			return cl.Admin.RenameWorkspace(ctx, a[0], a[1])
		})
	write("delete <name>", "delete a workspace; its members move to the Default workspace", cobra.ExactArgs(1),
		func(ctx context.Context, cl *apiclient.Client, a []string) (wire.WorkspaceResult, error) {
			return cl.Admin.DeleteWorkspace(ctx, a[0])
		})
	write("reorder <name>...", "set the workspace order; list every workspace once", cobra.MinimumNArgs(1),
		func(ctx context.Context, cl *apiclient.Client, a []string) (wire.WorkspaceResult, error) {
			return cl.Admin.ReorderWorkspaces(ctx, a)
		})
	cmd.AddCommand(newWorkspaceMoveCmd(d))
	write("remove <key>", "send a Design, epic or chat back to the Default workspace", cobra.ExactArgs(1),
		func(ctx context.Context, cl *apiclient.Client, a []string) (wire.WorkspaceResult, error) {
			return cl.Admin.RemoveFromWorkspace(ctx, a[0])
		})
	return cmd
}

// newWorkspaceMoveCmd puts many Designs, epics or chats in one workspace, each on its own.
func newWorkspaceMoveCmd(d Deps) *cobra.Command {
	var jsonOut bool
	v := &cobra.Command{
		Use:   "move <key>... <workspace>",
		Short: "put Designs, epics (project:epic) or chat sessions in a workspace (the workspace is last)",
		Args:  cobra.MinimumNArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			keys, workspace := args[:len(args)-1], args[len(args)-1]
			return apicall.RunTargets(c, d.Env, jsonOut, keys, func(ctx context.Context, cl *apiclient.Client) (wire.TargetsResult, error) {
				return cl.Admin.MoveToWorkspace(ctx, workspace, keys...)
			}, func(w io.Writer, r wire.TargetResult) error {
				_, err := fmt.Fprintf(w, "done %s\n", r.Target)
				return err
			})
		},
	}
	v.Flags().BoolVar(&jsonOut, "json", false, "emit the structured results as JSON")
	return v
}

// newWorkspaceViewCmd reads a workspace's view, or sets the parts given by flags.
func newWorkspaceViewCmd(d Deps) *cobra.Command {
	var jsonOut, needsYou, starred bool
	var group, sortBy string
	v := &cobra.Command{
		Use:   "view <workspace>",
		Short: "show a workspace's sidebar view, or change it with flags",
		Long: "Shows the on-top switches, the group (" + strings.Join(wire.WorkspaceGroups, ", ") + ") and the sort (" +
			strings.Join(wire.Sorts, ", ") + "). Flags change only the parts you pass.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			ctx := c.Context()
			if ctx == nil {
				ctx = context.Background()
			}
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			name := args[0]
			find := func(l []wire.Workspace) (wire.Workspace, error) {
				for _, ws := range l {
					if strings.EqualFold(ws.Name, name) {
						return ws, nil
					}
				}
				return wire.Workspace{}, fmt.Errorf("refused (%s): no workspace named %q", wire.ReasonWorkspaceUnknown, name)
			}
			show := func(w io.Writer, l []wire.Workspace) error {
				ws, err := find(l)
				if err != nil {
					return err
				}
				_, err = fmt.Fprintln(w, viewLine(ws.View))
				return err
			}
			l, err := cl.Reads.Workspaces(ctx)
			if apiclient.IsNotRunning(err) {
				return fmt.Errorf("no server is running; start it with `gx server start`")
			}
			if err != nil {
				return fmt.Errorf("server read failed: %w", err)
			}
			f := c.Flags()
			if !f.Changed("needs-you") && !f.Changed("starred") && !f.Changed("group") && !f.Changed("sort") {
				return show(c.OutOrStdout(), l.Workspaces)
			}
			ws, err := find(l.Workspaces)
			if err != nil {
				return err
			}
			view := ws.View
			if f.Changed("needs-you") {
				view.NeedsYouOnTop = needsYou
			}
			if f.Changed("starred") {
				view.StarredOnTop = starred
			}
			if f.Changed("group") {
				view.Group = group
			}
			if f.Changed("sort") {
				view.Sort = sortBy
			}
			return runWorkspaceWrite(ctx, c.OutOrStdout(), jsonOut, show, func() (wire.WorkspaceResult, error) {
				return cl.Admin.SetWorkspaceView(ctx, name, view)
			})
		},
	}
	v.Flags().BoolVar(&needsYou, "needs-you", false, "put Needs-you rows on top")
	v.Flags().BoolVar(&starred, "starred", false, "put Starred rows on top")
	v.Flags().StringVar(&group, "group", "", "group by "+strings.Join(wire.WorkspaceGroups, ", "))
	v.Flags().StringVar(&sortBy, "sort", "", "sort by "+strings.Join(wire.Sorts, " or "))
	v.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON when setting")
	return v
}

// viewLine reads a view as "needs-you=on starred=off group=none sort=name".
func viewLine(v wire.WorkspaceView) string {
	onOff := func(b bool) string {
		if b {
			return "on"
		}
		return "off"
	}
	return fmt.Sprintf("needs-you=%s starred=%s group=%s sort=%s", onOff(v.NeedsYouOnTop), onOff(v.StarredOnTop), v.Group, v.Sort)
}

// runWorkspaceWrite prints the result of one workspace write through show. With --json the
// result or refusal is the output; otherwise a refusal is an error.
func runWorkspaceWrite(_ context.Context, w io.Writer, jsonOut bool, show func(io.Writer, []wire.Workspace) error, do func() (wire.WorkspaceResult, error)) error {
	res, err := do()
	switch {
	case apiclient.IsNotRunning(err):
		res = wire.WorkspaceResult{Refused: true, Reason: wire.ReasonServerNotRunning, Message: "no server is running; start it with `gx server start`"}
	case err != nil:
		return fmt.Errorf("server write failed: %w", err)
	}
	if jsonOut {
		return cmdbase.EncodeProvenanceRefusal(w, res, res.Refused)
	}
	if res.Refused {
		return fmt.Errorf("refused (%s): %s", res.Reason, res.Message)
	}
	return show(w, res.Workspaces)
}

func printWorkspaces(w io.Writer, l wire.WorkspaceList) error {
	for _, ws := range l.Workspaces {
		def := ""
		if ws.Default {
			def = "\tdefault"
		}
		if _, err := fmt.Fprintf(w, "%s\t%d\t%d needs you%s\n", ws.Name, ws.Members, ws.NeedsYou, def); err != nil {
			return err
		}
	}
	return nil
}
