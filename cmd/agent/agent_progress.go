package agent

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/agentsession"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/server/wire"
	wireprogress "github.com/elentok/gx/server/wire/progress"
	"github.com/spf13/cobra"
)

// newAgentProgressCmd is `gx agent progress`: the calling chat's step list.
func newAgentProgressCmd(d Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "progress",
		Short: "declare this gx chat's step list and report the current step",
	}
	cmd.AddCommand(newAgentProgressStartCmd(d), newAgentProgressStepCmd(d),
		newAgentProgressSkipCmd(d), newAgentProgressStopCmd(d), newAgentProgressFinishCmd(d))
	return cmd
}

func newAgentProgressSkipCmd(d Deps) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "skip <step>",
		Short: "say that this gx chat passes over a step of its list; outside a chat, do nothing",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			req := wireprogress.ProgressSkipRequest{ID: d.Getenv(holder.AgentSessionEnv), Step: args[0]}
			ctx := ctxOrBackground(c.Context())
			return runAgentProgress(ctx, d.Dial(), c.OutOrStdout(), jsonOut, req.ID, func(cl *apiclient.Client) (wire.SessionResult, error) {
				return cl.Sessions.SkipProgress(ctx, req)
			})
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}

func newAgentProgressStopCmd(d Deps) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "stop <reason>",
		Short: "say why this gx chat stopped before the end of its list; outside a chat, do nothing",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if err := wireprogress.CheckReason(args[0]); err != nil {
				return err
			}
			req := wireprogress.ProgressStopRequest{ID: d.Getenv(holder.AgentSessionEnv), Reason: args[0]}
			ctx := ctxOrBackground(c.Context())
			return runAgentProgress(ctx, d.Dial(), c.OutOrStdout(), jsonOut, req.ID, func(cl *apiclient.Client) (wire.SessionResult, error) {
				return cl.Sessions.StopProgress(ctx, req)
			})
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}

func newAgentProgressFinishCmd(d Deps) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "finish",
		Short: "say that this gx chat finished its step list; outside a chat, do nothing",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			id := d.Getenv(holder.AgentSessionEnv)
			ctx := ctxOrBackground(c.Context())
			return runAgentProgress(ctx, d.Dial(), c.OutOrStdout(), jsonOut, id, func(cl *apiclient.Client) (wire.SessionResult, error) {
				return cl.Sessions.FinishProgress(ctx, id)
			})
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}

// newAgentsRemoveProgressCmd is `gx agents remove-progress`, which names any
// session, unlike the calling chat's own `agent progress` verbs.
func newAgentsRemoveProgressCmd(d Deps) *cobra.Command {
	return newAgentsSessionCmd(d, "remove-progress", "remove a chat's step list", (*apiclient.Sessions).RemoveProgress)
}

func newAgentProgressStartCmd(d Deps) *cobra.Command {
	var jsonOut bool
	var req wireprogress.ProgressStartRequest
	cmd := &cobra.Command{
		Use:   "start <step>... [--replace]",
		Short: "declare this gx chat's step list; outside a chat, do nothing",
		Args:  cobra.ArbitraryArgs,
		RunE: func(c *cobra.Command, args []string) error {
			// Checked first, so a broken limit is named even outside a session or server.
			if err := wireprogress.CheckNames(args); err != nil {
				return err
			}
			// Changed, so that an empty value is refused too.
			if c.Flags().Changed("small-task") {
				if err := wireprogress.CheckSmallTask(req.SmallTask); err != nil {
					return err
				}
			}
			req.ID, req.Steps = d.Getenv(holder.AgentSessionEnv), args
			// With no single conversation the list is declared without one.
			if s, err := agentsession.Detect(agentsession.Source{Getenv: d.Getenv, ReadSessionHarness: d.ReadSessionHarness}); err == nil {
				req.ConversationID = s.ID
			}
			ctx := ctxOrBackground(c.Context())
			return runAgentProgress(ctx, d.Dial(), c.OutOrStdout(), jsonOut, req.ID, func(cl *apiclient.Client) (wire.SessionResult, error) {
				return cl.Sessions.StartProgress(ctx, req)
			})
		},
	}
	cmd.Flags().BoolVar(&req.Replace, "replace", false, "replace a list that is still running")
	cmd.Flags().StringVar(&req.SmallTask, "small-task", "", "record the list as a Small task run that ends in a merge or a pr")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}

func newAgentProgressStepCmd(d Deps) *cobra.Command {
	var jsonOut bool
	var req wireprogress.ProgressStepRequest
	cmd := &cobra.Command{
		Use:   "step <step> [--detail <text>]",
		Short: "say which step of the list this gx chat starts; outside a chat, do nothing",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if err := wireprogress.CheckDetail(req.Detail); err != nil {
				return err
			}
			req.ID, req.Step = d.Getenv(holder.AgentSessionEnv), args[0]
			ctx := ctxOrBackground(c.Context())
			return runAgentProgress(ctx, d.Dial(), c.OutOrStdout(), jsonOut, req.ID, func(cl *apiclient.Client) (wire.SessionResult, error) {
				return cl.Sessions.StepProgress(ctx, req)
			})
		},
	}
	cmd.Flags().StringVar(&req.Detail, "detail", "", "one line about the step")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}

// progressNote is a refusal that is no error: the caller has no list to write.
type progressNote string

func (n progressNote) Error() string { return string(n) }

// runAgentProgress is runAgentSelfWrite that also turns "not a chat" and "no
// list" into a note, so skills can call it unconditionally.
func runAgentProgress(ctx context.Context, client func() (*apiclient.Client, error), w io.Writer, jsonOut bool, id string, write func(*apiclient.Client) (wire.SessionResult, error)) error {
	const done = "reported"
	err := runAgentSelfWrite(ctx, client, w, jsonOut, id, done, func(cl *apiclient.Client) (wire.SessionResult, error) {
		res, err := write(cl)
		if err != nil {
			return res, err
		}
		switch res.Reason {
		case wire.ReasonSessionQueue, wire.ReasonSessionNotPlain:
			return res, progressNote("not a Chat session")
		case wireprogress.ReasonProgressNone:
			return res, progressNote("no step list")
		case wireprogress.ReasonProgressFinished:
			return res, progressNote("the step list is finished")
		}
		return res, nil
	})
	if note, ok := errors.AsType[progressNote](err); ok {
		_, err = fmt.Fprintf(w, "%s; nothing %s\n", note, done)
	}
	return err
}
