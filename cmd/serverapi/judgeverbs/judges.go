// Package judgeverbs holds `gx server judges`: the CLI of a Judge's calls, and
// the retry of a failed one.
package judgeverbs

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/serverapi/apicall"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/followuplist"
	"github.com/elentok/gx/server/wire/judges"
)

// NewCmd builds `gx server judges` and its children.
func NewCmd(d cmdbase.Env) *cobra.Command {
	c := &cobra.Command{Use: "judges", Short: "Make a Judge's calls, or retry a failed Judge"}
	c.AddCommand(newAssignment(d), newTicket(d), newHistory(d), newTools(d), newReady(d), newSubmit(d), newRetry(d), newAnswer(d), newReopen(d), newClose(d), newKept(d), newReadyClose(d), newReadyMove(d), newBacklogs(d), newUrgent(d))
	return c
}

func newClose(d cmdbase.Env) *cobra.Command {
	return newCloseVerb(d,
		"close <follow-up> --reason not-worth-it|fixed|obsolete|duplicate",
		"Close an open follow-up, whatever its Judge is doing",
		(*apiclient.Judges).CloseFollowUp)
}

func newReadyClose(d cmdbase.Env) *cobra.Command {
	return newCloseVerb(d,
		"ready-close <follow-up> --reason not-worth-it|fixed|obsolete|duplicate",
		"Close a promoted follow-up and take it out of the open Ready epic",
		(*apiclient.Judges).ReadyCloseFollowUp)
}

func newCloseVerb(d cmdbase.Env, use, short string,
	call func(j *apiclient.Judges, ctx context.Context, address, reason, kept, note string) (wire.QueueResult, error),
) *cobra.Command {
	var jsonOut bool
	var reason, kept, note string
	c := &cobra.Command{
		Use:   use,
		Short: short,
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return cmdbase.ServerQueueWrite(d.Dial(), c, jsonOut, func(ctx context.Context, cl *apiclient.Client) (wire.QueueResult, error) {
				return call(cl.Judges, ctx, args[0], reason, kept, note)
			})
		},
	}
	c.Flags().StringVar(&reason, "reason", "", "not-worth-it, fixed, obsolete or duplicate")
	c.Flags().StringVar(&kept, "kept", "", "for a duplicate, the address of the ticket kept (see `kept`)")
	c.Flags().StringVar(&note, "note", "", "an optional note")
	c.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return c
}

func newReadyMove(d cmdbase.Env) *cobra.Command {
	var jsonOut bool
	var backlog, note string
	c := &cobra.Command{
		Use:   "ready-move <follow-up>",
		Short: "Move a promoted follow-up out of the open Ready epic to a Backlog",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return cmdbase.ServerQueueWrite(d.Dial(), c, jsonOut, func(ctx context.Context, cl *apiclient.Client) (wire.QueueResult, error) {
				return cl.Judges.ReadyMoveFollowUp(ctx, args[0], backlog, note)
			})
		},
	}
	c.Flags().StringVar(&backlog, "backlog", "", "the Backlog to move to (see `backlogs`; default: the first)")
	c.Flags().StringVar(&note, "note", "", "an optional note")
	c.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return c
}

func newBacklogs(d cmdbase.Env) *cobra.Command {
	var jsonOut bool
	c := &cobra.Command{
		Use:   "backlogs <follow-up>",
		Short: "List the Backlogs a follow-up can move to",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return run(d, c, jsonOut, func(ctx context.Context, cl *apiclient.Client) (followuplist.BacklogChoices, error) {
				return cl.Judges.BacklogChoices(ctx, args[0])
			}, func(w io.Writer, res followuplist.BacklogChoices) error {
				_, err := fmt.Fprintln(w, strings.Join(res.Backlogs, "\n"))
				return err
			})
		},
	}
	c.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result as JSON")
	return c
}

func newKept(d cmdbase.Env) *cobra.Command {
	var jsonOut bool
	c := &cobra.Command{
		Use:   "kept <follow-up>",
		Short: "List the tickets a Duplicate close of a follow-up can keep",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return run(d, c, jsonOut, func(ctx context.Context, cl *apiclient.Client) (followuplist.KeptTickets, error) {
				return cl.Judges.KeptTickets(ctx, args[0])
			}, func(w io.Writer, res followuplist.KeptTickets) error {
				for _, t := range res.Tickets {
					if _, err := fmt.Fprintf(w, "%s: %s\n", t.Address, t.Title); err != nil {
						return err
					}
				}
				return nil
			})
		},
	}
	c.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result as JSON")
	return c
}

func newReopen(d cmdbase.Env) *cobra.Command {
	var jsonOut bool
	var note string
	c := &cobra.Command{
		Use:   "reopen <follow-up>",
		Short: "Reopen a follow-up closed as fixed, duplicate or obsolete, with a new Judge",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return cmdbase.ServerQueueWrite(d.Dial(), c, jsonOut, func(ctx context.Context, cl *apiclient.Client) (wire.QueueResult, error) {
				return cl.Judges.ReopenFollowUp(ctx, args[0], note)
			})
		},
	}
	c.Flags().StringVar(&note, "note", "", "a note for the new Judge")
	c.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return c
}

func newAnswer(d cmdbase.Env) *cobra.Command {
	var jsonOut bool
	var note string
	c := &cobra.Command{
		Use:   "answer <follow-up> <option>",
		Short: "Answer the question of an asking follow-up",
		Args:  cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			return cmdbase.ServerQueueWrite(d.Dial(), c, jsonOut, func(ctx context.Context, cl *apiclient.Client) (wire.QueueResult, error) {
				return cl.Judges.AnswerFollowUp(ctx, args[0], args[1], note)
			})
		},
	}
	c.Flags().StringVar(&note, "note", "", "a note for the new Judge")
	c.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return c
}

func newUrgent(d cmdbase.Env) *cobra.Command {
	var jsonOut, off bool
	c := &cobra.Command{
		Use:   "urgent <follow-up>",
		Short: "Mark a follow-up urgent as the Person, or turn the mark off",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return cmdbase.ServerQueueWrite(d.Dial(), c, jsonOut, func(ctx context.Context, cl *apiclient.Client) (wire.QueueResult, error) {
				return cl.Judges.SetFollowUpUrgent(ctx, args[0], !off)
			})
		},
	}
	c.Flags().BoolVar(&off, "off", false, "turn the urgent mark off")
	c.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return c
}

func newRetry(d cmdbase.Env) *cobra.Command {
	var jsonOut bool
	c := &cobra.Command{
		Use:   "retry <follow-up>",
		Short: "Replace the failed Judge of a follow-up with a new one",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return cmdbase.ServerQueueWrite(d.Dial(), c, jsonOut, func(ctx context.Context, cl *apiclient.Client) (wire.QueueResult, error) {
				return cl.Judges.RetryFollowUp(ctx, args[0])
			})
		},
	}
	c.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return c
}

func newTools(d cmdbase.Env) *cobra.Command {
	var jsonOut bool
	c := &cobra.Command{
		Use:   "tools <judge>",
		Short: "List the gx tools a Judge gets",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return run(d, c, jsonOut, func(ctx context.Context, cl *apiclient.Client) (judges.Tools, error) {
				return cl.Judges.Tools(ctx, args[0])
			}, func(w io.Writer, res judges.Tools) error {
				_, err := fmt.Fprintln(w, strings.Join(res.Tools, "\n"))
				return err
			})
		},
	}
	c.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result as JSON")
	return c
}

func newReady(d cmdbase.Env) *cobra.Command {
	var jsonOut bool
	c := &cobra.Command{
		Use:   "ready <judge>",
		Short: "Record that a Judge's gx tools are up",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return run(d, c, jsonOut, func(ctx context.Context, cl *apiclient.Client) (judges.Ready, error) {
				return cl.Judges.Ready(ctx, args[0])
			}, func(io.Writer, judges.Ready) error { return nil })
		},
	}
	c.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result as JSON")
	return c
}

func newSubmit(d cmdbase.Env) *cobra.Command {
	var jsonOut bool
	c := &cobra.Command{
		Use:   "submit <judge> <follow-up>",
		Short: "Hand in the result, as JSON on stdin, of the follow-up a Judge is bound to",
		Args:  cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			req := judges.SubmitRequest{Judge: args[0], FollowUp: args[1]}
			if err := json.NewDecoder(c.InOrStdin()).Decode(&req.Result); err != nil {
				return fmt.Errorf("reading the result from stdin: %w", err)
			}
			return run(d, c, jsonOut, func(ctx context.Context, cl *apiclient.Client) (judges.Submit, error) {
				return cl.Judges.Submit(ctx, req)
			}, func(io.Writer, judges.Submit) error { return nil })
		},
	}
	c.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result as JSON")
	return c
}

func newHistory(d cmdbase.Env) *cobra.Command {
	var jsonOut bool
	var req judges.HistoryRequest
	c := &cobra.Command{
		Use:   "history <judge> [path...]",
		Short: "Print the git history behind the commit a Judge's follow-up stores",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			req.Judge, req.Paths = args[0], args[1:]
			return run(d, c, jsonOut, func(ctx context.Context, cl *apiclient.Client) (judges.History, error) {
				return cl.Judges.History(ctx, req)
			}, func(w io.Writer, res judges.History) error {
				_, err := io.WriteString(w, res.Text)
				return err
			})
		},
	}
	c.Flags().StringVar(&req.Commit, "commit", "", "show this commit instead of the list")
	c.Flags().BoolVar(&req.Patch, "patch", false, "with --commit, show the patch too")
	c.Flags().IntVar(&req.Limit, "limit", 0, "how many commits to list (default 20, at most 50)")
	c.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result as JSON")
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
