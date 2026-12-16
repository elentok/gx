// Package ticketsslices builds `gx tickets slices`.
package ticketsslices

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/slicelookup"

	"github.com/spf13/cobra"
)

// Deps is `gx tickets slices`'s dependencies: just the shared env.
type Deps struct {
	cmdbase.Env
}

// New builds `gx tickets slices`.
func New(d Deps) *cobra.Command {
	cmd := &cobra.Command{Use: "slices", Short: "read a Design's Slices, or set their order"}
	var jsonOut bool
	order := &cobra.Command{
		Use:   "order <project:design> <epic>...",
		Short: "set a new order of a Design's Slices (the server writes it)",
		Args:  cobra.MinimumNArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			if _, _, ok := tickets.ParseEpicAddress(args[0]); !ok {
				return fmt.Errorf("%s is not an epic address (want project:epic)", args[0])
			}
			return cmdbase.ServerQueueWrite(d.Dial(), c, jsonOut, func(ctx context.Context, cl *apiclient.Client) (wire.QueueResult, error) {
				return cl.Tickets.SlicesOrder(ctx, args[0], args[1:])
			})
		},
	}
	order.Flags().BoolVar(&jsonOut, "json", false, "print the result as JSON")
	cmd.AddCommand(order)
	cmd.AddCommand(&cobra.Command{
		Use:   "show <project:epic>",
		Short: "print the Design and stories a Slice covers",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return show(d, args[0], c.OutOrStdout())
		},
	})
	return cmd
}

func show(d Deps, arg string, out io.Writer) error {
	cwd, err := d.Getwd()
	if err != nil {
		return err
	}
	projectDir, project, epic, err := tickets.ResolveEpicTarget(d.Dirs(), cwd, arg)
	if err != nil {
		return err
	}
	design, entry, ok, err := slicelookup.EntryOf(projectDir, epic)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%s:%s is not a Slice of any Design", project, epic)
	}
	fmt.Fprintf(out, "design: %s:%s\n", project, design)
	if entry.Title != "" {
		fmt.Fprintf(out, "title: %s\n", entry.Title)
	}
	switch {
	case entry.WholeSpec():
		fmt.Fprintln(out, "stories: all (whole spec)")
	case entry.Refactor:
		fmt.Fprintln(out, "stories: none (pure refactor)")
	case len(entry.Stories) > 0:
		fmt.Fprintf(out, "stories: %s\n", strings.Join(entry.Stories, ", "))
	}
	if entry.Delivers != "" {
		fmt.Fprintf(out, "delivers: %s\n", entry.Delivers)
	}
	return nil
}
