// Package judgeverbs holds `gx server judges`, the CLI of a Judge's reads.
package judgeverbs

import (
	"context"
	"fmt"
	"io"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/serverapi/apicall"
	"github.com/elentok/gx/server/wire/judges"
)

// NewCmd builds `gx server judges` and its children.
func NewCmd(d cmdbase.Env) *cobra.Command {
	c := &cobra.Command{Use: "judges", Short: "Read what a Judge reads: its assignment and the tickets it lists"}
	c.AddCommand(newAssignment(d), newTicket(d))
	return c
}

func newAssignment(d cmdbase.Env) *cobra.Command {
	var jsonOut bool
	c := &cobra.Command{
		Use:   "assignment <judge> <part>",
		Short: "Print one part of a Judge's assignment and record it as read",
		Args:  cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			part, err := strconv.Atoi(args[1])
			if err != nil {
				return fmt.Errorf("part %q is not a number", args[1])
			}
			return run(d, c, jsonOut, func(ctx context.Context, cl *apiclient.Client) (judges.Assignment, error) {
				return cl.Judges.Assignment(ctx, judges.AssignmentRequest{Judge: args[0], Part: part})
			}, func(w io.Writer, res judges.Assignment) error {
				_, err := io.WriteString(w, res.Text)
				return err
			})
		},
	}
	c.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result as JSON")
	return c
}

func newTicket(d cmdbase.Env) *cobra.Command {
	var jsonOut bool
	c := &cobra.Command{
		Use:   "ticket <judge> <address>",
		Short: "Print a ticket the Judge's assignment lists",
		Args:  cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			return run(d, c, jsonOut, func(ctx context.Context, cl *apiclient.Client) (judges.LinkedTicket, error) {
				return cl.Judges.OpenTicket(ctx, args[0], args[1])
			}, func(w io.Writer, res judges.LinkedTicket) error {
				_, err := io.WriteString(w, res.Text)
				return err
			})
		},
	}
	c.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result as JSON")
	return c
}

func run[T apicall.Refusable[T]](d cmdbase.Env, c *cobra.Command, jsonOut bool,
	call func(context.Context, *apiclient.Client) (T, error), print func(io.Writer, T) error,
) error {
	cl, ctx, err := apicall.WebClient(d, c)
	if err != nil {
		return err
	}
	return apicall.RunWebCall(ctx, func(ctx context.Context) (T, error) { return call(ctx, cl) },
		"server read failed", jsonOut, c.OutOrStdout(), func(res T) error { return print(c.OutOrStdout(), res) })
}
