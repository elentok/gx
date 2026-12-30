package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/server/wire/subagent"
	"github.com/elentok/gx/tickets/schema"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/ui/nav"
	"github.com/spf13/cobra"
)

// NewAgents is `gx agents`: the server's interactive sessions. With no
// subcommand it opens the TUI on the Agents tab.
func NewAgents(d Deps) *cobra.Command {
	cmd := &cobra.Command{Use: "agents", Short: "interactive agent sessions owned by the server", Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error { return d.OpenTab(nav.TabAgents) }}
	cmd.AddCommand(newAgentsCreateCmd(d.Dial()), newAgentsListCmd(d), newAgentsChatCmd(d), newAgentsScreenCmd(d), newAgentsCommandsCmd(d), newAgentsModelsCmd(d), newAgentsPermissionCmd(d), newAgentsKeysCmd(d), newAgentsAnswerCmd(d),
		newAgentsStopCmd(d),
		newAgentsSessionCmd(d, "interrupt", "end a Working session's current turn (the session stays)", (*apiclient.Sessions).Interrupt),
		newAgentsRemoveCmd(d), newAgentsRemoveProgressCmd(d),
		newAgentsSessionCmd(d, "mark-read", "clear a session's Unread", (*apiclient.Sessions).MarkRead),
		newAgentsSessionCmd(d, "dismiss", "clear a delivery-failure card", (*apiclient.Sessions).Dismiss),
		newAgentsSessionCmd(d, "resume", "resume an Exited session's conversation", (*apiclient.Sessions).Resume),
		newAgentsSessionCmd(d, "run-action", "send an Idle session's Action prompts, one per turn", (*apiclient.Sessions).RunAction),
		newAgentsSessionCmd(d, "focus", "show a session in the most recently focused TUI", (*apiclient.Sessions).Focus),
		newAgentsDismissNoticeCmd(d), newAgentsNextPromptCmd(d), newAgentsReportFocusCmd(d), newAgentsPromptCmd(d), newAgentsRenameCmd(d), newAgentsLinkWorktreeCmd(d), newAgentsStarLinkCmd(d), newAgentsUnstarLinkCmd(d), newAgentsSwitchCmd(d), newAgentsImageCmd(d), newAgentsAutoAdvanceCmd(d), newAgentsAutoQueueCmd(d), newAgentsFixCmd(d), newAgentsStartDesignCmd(d), newAgentsStartInitiativeCmd(d), newAgentsFinishMoveCmd(d), newAgentsDraftsCmd(d),
		newAgentsSessionCmd(d, "auto-advance-cancel", "stop a design session's running auto-advance countdown", (*apiclient.Sessions).CancelAutoAdvance),
		newAgentsSessionCmd(d, "auto-queue-cancel", "stop a design session's running auto-queue countdown", (*apiclient.Sessions).CancelAutoQueue))
	return cmd
}

// idAndOnOffArgs checks only the second argument: cobra.OnlyValidArgs would
// check the session id against ValidArgs too and refuse every real id.
func idAndOnOffArgs(_ *cobra.Command, args []string) error {
	if err := cobra.ExactArgs(2)(nil, args); err != nil {
		return err
	}
	if args[1] != "on" && args[1] != "off" {
		return fmt.Errorf("invalid argument %q: want on or off", args[1])
	}
	return nil
}

func newAgentsAutoAdvanceCmd(d Deps) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "auto-advance <id> <on|off>",
		Short: "turn a design session's auto-advance on or off",
		Args:  idAndOnOffArgs,
		RunE: func(c *cobra.Command, args []string) error {
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			return runAgentsAutoAdvance(c.Context(), cl, c.OutOrStdout(), jsonOut, args[0], args[1] == "on")
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}

func runAgentsAutoAdvance(ctx context.Context, cl *apiclient.Client, w io.Writer, jsonOut bool, id string, on bool) error {
	return runAgentsSessionCall(ctx, w, jsonOut, func(ctx context.Context) (wire.SessionResult, error) {
		return cl.Sessions.SetAutoAdvance(ctx, id, on)
	})
}

func newAgentsAutoQueueCmd(d Deps) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "auto-queue <id> <on|off>",
		Short: "turn a design session's auto-queue on or off",
		Args:  idAndOnOffArgs,
		RunE: func(c *cobra.Command, args []string) error {
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			return runAgentsAutoQueue(c.Context(), cl, c.OutOrStdout(), jsonOut, args[0], args[1] == "on")
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}

func runAgentsAutoQueue(ctx context.Context, cl *apiclient.Client, w io.Writer, jsonOut bool, id string, on bool) error {
	return runAgentsSessionCall(ctx, w, jsonOut, func(ctx context.Context) (wire.SessionResult, error) {
		return cl.Sessions.SetAutoQueue(ctx, id, on)
	})
}

// runAgentsSessionCall runs a session write and prints its outcome. It is the
// one place a nil command context becomes Background.
func runAgentsSessionCall(ctx context.Context, w io.Writer, jsonOut bool, call func(context.Context) (wire.SessionResult, error)) error {
	res, err := call(ctxOrBackground(ctx))
	return printSessionResult(w, jsonOut, res, err)
}

// runAgentsPrompt never starts the server: a dead socket is a refusal.
func runAgentsPrompt(ctx context.Context, cl *apiclient.Client, w io.Writer, jsonOut bool, req wire.SessionPromptRequest) error {
	return runAgentsSessionCall(ctx, w, jsonOut, func(ctx context.Context) (wire.SessionResult, error) {
		return cl.Sessions.Prompt(ctx, req)
	})
}

func newAgentsPromptCmd(d Deps) *cobra.Command {
	var jsonOut bool
	var req wire.SessionPromptRequest
	cmd := &cobra.Command{
		Use:   "prompt <id> <text>",
		Short: "type text into an Idle Claude session",
		Args:  cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			req.ID, req.Text = args[0], args[1]
			return runAgentsPrompt(c.Context(), cl, c.OutOrStdout(), jsonOut, req)
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}

// newAgentsRenameCmd is `gx agents rename`: it sets a plain chat's gx name and
// types nothing into the agent.
func newAgentsRenameCmd(d Deps) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "rename <id> <name>",
		Short: "set the gx name of a plain chat",
		Args:  cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			return runAgentsSessionCall(c.Context(), c.OutOrStdout(), jsonOut, func(ctx context.Context) (wire.SessionResult, error) {
				return cl.Sessions.Rename(ctx, wire.SessionRenameRequest{ID: args[0], Name: args[1]})
			})
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}

func newAgentsNextPromptCmd(d Deps) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "next-prompt <id> <edit|cancel|send-now>",
		Short: "edit, cancel or send now the Next prompt of a session",
		Args:  cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			return runAgentsSessionCall(c.Context(), c.OutOrStdout(), jsonOut, func(ctx context.Context) (wire.SessionResult, error) {
				return cl.Sessions.NextPrompt(ctx, ops.NextPromptRequest{ID: args[0], Op: args[1]})
			})
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}

func newAgentsDismissNoticeCmd(d Deps) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "dismiss-notice <id> <kind>",
		Short: "take one terminal notice off a session",
		Args:  cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			return runAgentsSessionCall(c.Context(), c.OutOrStdout(), jsonOut, func(ctx context.Context) (wire.SessionResult, error) {
				return cl.Sessions.DismissNotice(ctx, wire.SessionNoticeRequest{ID: args[0], Kind: args[1]})
			})
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}

// newAgentsSwitchCmd is `gx agents switch`: it relaunches an Idle session's
// conversation with a new model and effort. The harness checks both.
func newAgentsSwitchCmd(d Deps) *cobra.Command {
	var jsonOut bool
	var effort string
	cmd := &cobra.Command{
		Use:   "switch <id> <model>",
		Short: "relaunch an Idle session's conversation with a new model (and effort)",
		Args:  cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			return runAgentsSessionCall(c.Context(), c.OutOrStdout(), jsonOut, func(ctx context.Context) (wire.SessionResult, error) {
				return cl.Sessions.Switch(ctx, wire.SessionSwitchRequest{ID: args[0], Model: args[1], Effort: effort})
			})
		},
	}
	cmd.Flags().StringVar(&effort, "effort", "", "the effort to run with")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}

// newAgentActionableCmd is `gx agent actionable`: the calling agent marks its
// own session Actionable.
func newAgentActionableCmd(d Deps) *cobra.Command {
	var jsonOut bool
	var action []string
	cmd := &cobra.Command{
		Use:   "actionable <reason> [--send <prompt>]...",
		Short: "mark this gx session Actionable until the person's next input; outside one, do nothing",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			req := wire.MarkActionableRequest{ID: os.Getenv(holder.AgentSessionEnv), Reason: args[0], Action: action}
			ctx := ctxOrBackground(c.Context())
			return runAgentActionable(ctx, d.Dial(), c.OutOrStdout(), jsonOut, req)
		},
	}
	cmd.Flags().StringArrayVar(&action, "send", nil, "a prompt the Action sends; repeat for more, in order")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}

// runAgentActionable sends req, or, with no session id or no server, prints a
// note and succeeds, so skills can call it unconditionally.
func runAgentActionable(ctx context.Context, client func() (*apiclient.Client, error), w io.Writer, jsonOut bool, req wire.MarkActionableRequest) error {
	return runAgentSelfWrite(ctx, client, w, jsonOut, req.ID, "marked", func(cl *apiclient.Client) (wire.SessionResult, error) {
		return cl.Sessions.MarkActionable(ctx, req)
	})
}

// newAgentLinkCmd is `gx agent link`: the calling agent sets its own
// session's Session ticket.
func newAgentLinkCmd(d Deps) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "link <ticket-address>",
		Short: "set this gx session's ticket (a map epic's marks it a design session); outside one, do nothing",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			ctx := ctxOrBackground(c.Context())
			id := os.Getenv(holder.AgentSessionEnv)
			return runAgentLink(ctx, d.Dial(), c.OutOrStdout(), jsonOut, wire.LinkSessionRequest{ID: id, Ticket: args[0]})
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}

// runAgentLink sends req, or, with no session id or no server, prints a note
// and succeeds, so skills can call it unconditionally.
func runAgentLink(ctx context.Context, client func() (*apiclient.Client, error), w io.Writer, jsonOut bool, req wire.LinkSessionRequest) error {
	return runAgentSelfWrite(ctx, client, w, jsonOut, req.ID, "linked", func(cl *apiclient.Client) (wire.SessionResult, error) {
		return cl.Sessions.Link(ctx, req)
	})
}

// newAgentTranscriptCmd is `gx agent transcript`: the path of the calling
// session's conversation file.
func newAgentTranscriptCmd(d Deps) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "transcript",
		Short: "print the conversation file of this gx session; exits 1 outside one or with no file",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			ctx := ctxOrBackground(c.Context())
			return runAgentTranscript(ctx, d.Dial(), c.OutOrStdout(), jsonOut, os.Getenv(holder.AgentSessionEnv))
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "always exit 0 and emit harness, conversation_id, path and found")
	return cmd
}

// runAgentTranscript reports the conversation file of session id. Text mode
// fails with the reason on stderr (the returned error) and nothing on stdout;
// --json reports found=false instead.
func runAgentTranscript(ctx context.Context, client func() (*apiclient.Client, error), w io.Writer, jsonOut bool, id string) error {
	res, lookupErr := lookupTranscript(ctx, client, id)
	if jsonOut {
		return writeJSON(w, res)
	}
	if lookupErr != nil {
		return lookupErr
	}
	_, err := fmt.Fprintln(w, res.Path)
	return err
}

// lookupTranscript fetches session id's transcript; the error says why there
// is no file, and res is whatever the server returned alongside it.
func lookupTranscript(ctx context.Context, client func() (*apiclient.Client, error), id string) (wire.SessionTranscriptResponse, error) {
	if id == "" {
		return wire.SessionTranscriptResponse{}, fmt.Errorf("not in a gx session (%s unset)", holder.AgentSessionEnv)
	}
	cl, err := client()
	if err != nil {
		return wire.SessionTranscriptResponse{}, err
	}
	res, err := cl.Sessions.Transcript(ctx, id)
	if err != nil {
		return res, fmt.Errorf("read transcript: %w", err)
	}
	if !res.Found {
		return res, fmt.Errorf("no transcript file found for session %s", id)
	}
	return res, nil
}

// newAgentStepCmd is `gx agent step`: the calling agent reports the Design
// step it is running.
func newAgentStepCmd(d Deps) *cobra.Command {
	var jsonOut bool
	var title string
	cmd := &cobra.Command{
		Use:   "step <step> [--title <ticket title>]",
		Short: "report the Design step this gx session is running; outside one, do nothing",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			req := wire.ReportStepRequest{ID: os.Getenv(holder.AgentSessionEnv), Step: args[0], Title: title}
			ctx := ctxOrBackground(c.Context())
			return runAgentStep(ctx, d.Dial(), c.OutOrStdout(), jsonOut, req)
		},
	}
	cmd.Flags().StringVar(&title, "title", "", "the ticket's title, during Resolve tickets")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}

// runAgentStep sends req, or, with no session id or no server, prints a note
// and succeeds, so skills can call it unconditionally.
func runAgentStep(ctx context.Context, client func() (*apiclient.Client, error), w io.Writer, jsonOut bool, req wire.ReportStepRequest) error {
	// Checked first, so a typo is caught even outside a session or server.
	if err := schema.CheckDesignStep(req.Step); err != nil {
		return err
	}
	return runAgentSelfWrite(ctx, client, w, jsonOut, req.ID, "reported", func(cl *apiclient.Client) (wire.SessionResult, error) {
		return cl.Sessions.ReportStep(ctx, req)
	})
}

// runAgentSelfWrite is a write an agent makes on its own session id; with no
// id or no server it prints "nothing <done>" and succeeds.
func runAgentSelfWrite(ctx context.Context, client func() (*apiclient.Client, error), w io.Writer, jsonOut bool, id, done string, write func(*apiclient.Client) (wire.SessionResult, error)) error {
	if id == "" {
		_, err := fmt.Fprintf(w, "not in a gx session (%s unset); nothing %s\n", holder.AgentSessionEnv, done)
		return err
	}
	cl, err := client()
	if err != nil {
		return err
	}
	res, err := write(cl)
	if apiclient.IsNotRunning(err) {
		_, err := fmt.Fprintf(w, "gx server not running; nothing %s\n", done)
		return err
	}
	return printSessionResult(w, jsonOut, res, err)
}

func newAgentsReportFocusCmd(d Deps) *cobra.Command {
	var jsonOut bool
	var req wire.FocusReport
	cmd := &cobra.Command{
		Use:   "report-focus --client <id> [--focused] [--session <id>]",
		Short: "report a TUI's terminal focus and the session on screen (counts while the client's event stream is open)",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			ctx := ctxOrBackground(c.Context())
			res, err := cl.Sessions.ReportFocus(ctx, req)
			return printSessionResult(c.OutOrStdout(), jsonOut, res, err)
		},
	}
	cmd.Flags().StringVar(&req.Client, "client", "", "the client id of the TUI's event stream")
	cmd.Flags().BoolVar(&req.Focused, "focused", false, "the TUI's terminal has focus")
	cmd.Flags().StringVar(&req.Session, "session", "", "the session on screen")
	cmd.Flags().StringVar(&req.TermProgram, "term-program", os.Getenv("TERM_PROGRAM"), "the TUI's terminal app")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	_ = cmd.MarkFlagRequired("client")
	return cmd
}

func newAgentsCreateCmd(client func() (*apiclient.Client, error)) *cobra.Command {
	var jsonOut bool
	var tier string
	var req wire.CreateSessionRequest
	cmd := &cobra.Command{
		Use:   "create --project <name> [--dir <dir> | --worktree <name>] [--prompt <text>]",
		Short: "start an interactive session (prints its id)",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			// The route refuses a dir and a worktree together, so only a
			// dir-run session defaults to the current dir.
			if req.Worktree == "" {
				if req.Dir == "" {
					req.Dir = "."
				}
				dir, err := filepath.Abs(req.Dir)
				if err != nil {
					return err
				}
				req.Dir = dir
			}
			req.Tier = agent.Tier(tier)
			cl, err := client()
			if err != nil {
				return err
			}
			return runAgentsCreate(c.Context(), cl, c.OutOrStdout(), jsonOut, req)
		},
	}
	cmd.Flags().StringVar(&req.Project, "project", "", "the project the session belongs to")
	cmd.Flags().StringVar(&req.Dir, "dir", "", "the dir the agent runs in (default the current dir)")
	cmd.Flags().StringVar(&req.Worktree, "worktree", "", "make a new worktree from trunk with this name and run there")
	cmd.Flags().StringVar(&req.Prompt, "prompt", "", "the first prompt, typed at the session's first Idle")
	cmd.MarkFlagsMutuallyExclusive("dir", "worktree")
	cmd.Flags().StringVar(&req.Name, "name", "", "the session's name")
	cmd.Flags().StringVar(&req.Ticket, "ticket", "", "the Session ticket's address")
	cmd.Flags().StringVar(&req.Harness, "harness", "", "the harness for this session (default: the configured Default harness)")
	cmd.Flags().StringVar(&tier, "tier", string(agent.TierWorker), "the model tier: light, worker or strongest")
	cmd.Flags().IntVar(&req.Cols, "cols", 0, "the terminal's width (default the loop's)")
	cmd.Flags().IntVar(&req.Rows, "rows", 0, "the terminal's height (default the loop's)")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	_ = cmd.MarkFlagRequired("project")
	return cmd
}

type sessionWriteFunc func(*apiclient.Sessions, context.Context, string) (wire.SessionResult, error)

// newAgentsSessionCmd is a session write that takes only the session's id.
func newAgentsSessionCmd(d Deps, verb, short string, write sessionWriteFunc) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   verb + " <id>",
		Short: short,
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			return runAgentsSessionWrite(c.Context(), cl, c.OutOrStdout(), jsonOut, write, args[0])
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}

// newAgentsStopCmd is `gx agents stop <id>...`.
func newAgentsStopCmd(d Deps) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "stop <id>...",
		Short: "end each live session's agent (it stays, Exited)",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			return runAgentsTargets(c.Context(), c.OutOrStdout(), jsonOut, args, func(ctx context.Context) (wire.TargetsResult, error) {
				return cl.Sessions.StopMany(ctx, args)
			})
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured results as JSON")
	return cmd
}

// runAgentsTargets prints the per-session results of a stop or remove.
func runAgentsTargets(ctx context.Context, w io.Writer, jsonOut bool, ids []string, call func(context.Context) (wire.TargetsResult, error)) error {
	return cmdbase.RunTargets(ctx, w, jsonOut, ids, notRunningMessage, call, mapServerErr, func(w io.Writer, r wire.TargetResult) error {
		_, err := fmt.Fprintln(w, r.Target)
		return err
	})
}

// newAgentsRemoveCmd is `gx agents remove <id>...` or `--exited`, which sweeps
// every Exited session in one server call.
func newAgentsRemoveCmd(d Deps) *cobra.Command {
	var jsonOut, exited, dryRun, yes bool
	cmd := &cobra.Command{
		Use:   "remove <id>... [--yes] | --exited [--dry-run]",
		Short: "delete sessions (--yes stops live ones first), or every Exited session with --exited",
		RunE: func(c *cobra.Command, args []string) error {
			switch {
			case exited && len(args) > 0:
				return fmt.Errorf("--exited takes no session id")
			case !exited && len(args) == 0:
				return fmt.Errorf("give a session id or --exited")
			case dryRun && !exited:
				return fmt.Errorf("--dry-run needs --exited")
			}
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			if exited {
				return runAgentsRemoveExited(c.Context(), cl, c.OutOrStdout(), jsonOut, dryRun)
			}
			return runAgentsTargets(c.Context(), c.OutOrStdout(), jsonOut, args, func(ctx context.Context) (wire.TargetsResult, error) {
				return cl.Sessions.RemoveMany(ctx, args, yes)
			})
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "confirm stopping live sessions before removing them")
	cmd.Flags().BoolVar(&exited, "exited", false, "remove every Exited session, printing the ids removed")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "with --exited, list the ids without removing them")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}

func runAgentsRemoveExited(ctx context.Context, cl *apiclient.Client, w io.Writer, jsonOut, dryRun bool) error {
	res, err := cl.Sessions.RemoveExited(ctxOrBackground(ctx), dryRun)
	if err != nil {
		return mapServerErr(err)
	}
	if jsonOut {
		return cmdbase.EncodeProvenance(w, res, cmdbase.ViaServer, cmdbase.CallerActor(os.Getwd))
	}
	for _, id := range res.Removed {
		if _, err := fmt.Fprintln(w, id); err != nil {
			return err
		}
	}
	return nil
}

func runAgentsSessionWrite(ctx context.Context, cl *apiclient.Client, w io.Writer, jsonOut bool, write sessionWriteFunc, id string) error {
	return runAgentsSessionCall(ctx, w, jsonOut, func(ctx context.Context) (wire.SessionResult, error) {
		return write(cl.Sessions, ctx, id)
	})
}

// runAgentsCreate never starts the server: a dead socket is a refusal.
func runAgentsCreate(ctx context.Context, cl *apiclient.Client, w io.Writer, jsonOut bool, req wire.CreateSessionRequest) error {
	return runAgentsSessionCall(ctx, w, jsonOut, func(ctx context.Context) (wire.SessionResult, error) {
		return cl.Sessions.Create(ctx, req)
	})
}

// mapServerErr turns a failed server write into the error a command returns.
func mapServerErr(err error) error {
	if apiclient.IsNotRunning(err) {
		return fmt.Errorf("%s", notRunningMessage)
	}
	return fmt.Errorf("server write failed: %w", err)
}

// printSessionResult prints a session write's outcome, its session's id when
// human.
func printSessionResult(w io.Writer, jsonOut bool, res wire.SessionResult, err error) error {
	switch {
	case apiclient.IsNotRunning(err):
		res = wire.SessionResult{Refused: true, Reason: wire.ReasonServerNotRunning, Message: notRunningMessage}
	case err != nil:
		return mapServerErr(err)
	}
	if jsonOut {
		stamped, err := cmdbase.StampProvenance(res, cmdbase.ViaServer, cmdbase.CallerActor(os.Getwd))
		if err != nil {
			return err
		}
		if err := writeJSON(w, stamped); err != nil {
			return err
		}
		return cmdbase.JSONRefusalExit(res.Refused)
	}
	if res.Refused {
		return fmt.Errorf("refused (%s): %s", res.Reason, res.Message)
	}
	if res.Session == nil {
		return nil
	}
	if _, err = fmt.Fprintln(w, res.Session.ID); err != nil {
		return err
	}
	if res.Session.RebaseNote == "" {
		return nil
	}
	_, err = fmt.Fprintln(w, res.Session.RebaseNote)
	return err
}

func newAgentsChatCmd(d Deps) *cobra.Command {
	var jsonOut, archive, closed bool
	var callID string
	cmd := &cobra.Command{
		Use:   "chat <session>",
		Short: "show a session's chat: the visible messages of its newest conversation, or a closed chat's whole transcript",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			if closed {
				res, err := cl.Sessions.ClosedTranscript(ctxOrBackground(c.Context()), args[0])
				return writeChat(c.OutOrStdout(), res, err, jsonOut, "")
			}
			return runAgentsChat(c.Context(), cl, c.OutOrStdout(), jsonOut, archive, callID, args[0])
		},
	}
	cmd.Flags().BoolVar(&closed, "closed", false, "print every message of a stopped or removed chat; the argument is its chat id (agents list --closed)")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit structured JSON instead of human-readable text")
	cmd.Flags().BoolVar(&archive, "archive", false, "decode the session's archived Codex rollout (.jsonl.zst)")
	cmd.Flags().StringVar(&callID, "subagent", "", "show one subagent's page, by its call id")
	cmd.MarkFlagsMutuallyExclusive("closed", "archive")
	cmd.MarkFlagsMutuallyExclusive("closed", "subagent")
	return cmd
}

func runAgentsChat(ctx context.Context, cl *apiclient.Client, w io.Writer, jsonOut, archive bool, callID, id string) error {
	ctx = ctxOrBackground(ctx)
	read := cl.Sessions.Chat
	if archive {
		read = cl.Sessions.ChatArchive
	}
	if callID != "" {
		read = func(ctx context.Context, id string) (wire.SessionChatResponse, error) {
			return cl.Sessions.ChatSubagent(ctx, id, callID)
		}
	}
	chat, err := read(ctx, id)
	return writeChat(w, chat, err, jsonOut, callID)
}

// writeChat prints what a chat read answered; callID is set for a subagent page.
func writeChat(w io.Writer, chat wire.SessionChatResponse, err error, jsonOut bool, callID string) error {
	if err != nil {
		var se *apiclient.StatusError
		if errors.As(err, &se) && se.Code == http.StatusNotFound {
			return errors.New(se.Body)
		}
		return cmdbase.ReadError(err)
	}
	if jsonOut {
		return cmdbase.EncodeProvenance(w, chat, cmdbase.ViaServer, cmdbase.CallerActor(os.Getwd))
	}
	if callID != "" {
		return writeSubagentChat(w, chat)
	}
	for _, m := range chat.Messages {
		if _, err := fmt.Fprintln(w, chatLine(m)); err != nil {
			return err
		}
	}
	return nil
}

// writeSubagentChat prints a subagent page as text: the header line, the
// prompt, one line per message, then the result or why there is none.
func writeSubagentChat(w io.Writer, chat wire.SessionChatResponse) error {
	var lines []string
	if h := chat.Subagent; h != nil {
		var parts []string
		add := func(s string) {
			if s != "" {
				parts = append(parts, s)
			}
		}
		add(h.Title)
		add(h.Type)
		add(h.Status)
		add(h.Model)
		switch {
		case h.StartedAt != "" && h.EndedAt != "":
			add(h.StartedAt + " – " + h.EndedAt)
		default:
			add(h.StartedAt)
		}
		if h.Tokens > 0 {
			add(fmt.Sprintf("%d tokens", h.Tokens))
		}
		if h.ToolCalls > 0 {
			add(fmt.Sprintf("%d tool calls", h.ToolCalls))
		}
		if len(parts) > 0 {
			lines = append(lines, strings.Join(parts, " · "))
		}
		if h.Prompt != "" {
			lines = append(lines, h.Prompt)
		}
	}
	for _, m := range chat.Messages {
		lines = append(lines, chatLine(m))
	}
	if h := chat.Subagent; h != nil {
		switch {
		case h.Unavailable == subagent.SubagentUnavailableStarting:
			lines = append(lines, "Starting…")
		case h.Unavailable != "":
			lines = append(lines, "Transcript no longer available")
			switch {
			case chat.Archived:
				lines = append(lines, "The parent session is archived: decode it from the chat page")
			case h.Unavailable == subagent.SubagentUnavailableCompressed:
				lines = append(lines, "The transcript file is compressed")
			}
		case chat.Archived:
			lines = append(lines, "The parent session is archived: decode it from the chat page")
		case h.Result != "":
			lines = append(lines, h.Result)
		}
	}
	for _, l := range lines {
		if _, err := fmt.Fprintln(w, l); err != nil {
			return err
		}
	}
	return nil
}

// chatLine is one message as a tab-separated line; a message with images or
// files ends in a short mark of how many, so one with no text still shows.
func chatLine(m wire.SessionChatMessage) string {
	text := markCount(markCount(m.Text, len(m.Images), "image"), len(m.Files), "file")
	return m.Role + "\t" + m.Kind + "\t" + text
}

func markCount(text string, n int, noun string) string {
	switch n {
	case 0:
		return text
	case 1:
		return strings.TrimSpace(text + " [1 " + noun + "]")
	default:
		return strings.TrimSpace(fmt.Sprintf("%s [%d %ss]", text, n, noun))
	}
}

func newAgentsScreenCmd(d Deps) *cobra.Command {
	var jsonOut bool
	var filter screenFilter
	cmd := &cobra.Command{
		Use:   "screen <session>",
		Short: "show a session's screen as plain text rows",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if filter.tail < 0 {
				return fmt.Errorf("--tail must be 0 or more, got %d", filter.tail)
			}
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			return runAgentsSessionScreen(c.Context(), cl, c.OutOrStdout(), jsonOut, filter, args[0])
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit structured JSON instead of human-readable text")
	cmd.Flags().BoolVar(&filter.trim, "trim", false, "drop blank rows")
	cmd.Flags().IntVar(&filter.tail, "tail", 0, "keep the last N rows, counted after --trim (0 keeps all)")
	return cmd
}

// screenFilter narrows the rows `agents screen` prints.
type screenFilter struct {
	trim bool
	tail int
}

func (f screenFilter) apply(rows []string) []string {
	if f.trim {
		rows = slices.DeleteFunc(rows, func(row string) bool { return strings.TrimSpace(row) == "" })
	}
	if f.tail > 0 && len(rows) > f.tail {
		rows = rows[len(rows)-f.tail:]
	}
	return rows
}

func runAgentsSessionScreen(ctx context.Context, cl *apiclient.Client, w io.Writer, jsonOut bool, filter screenFilter, id string) error {
	screen, err := cl.Sessions.Screen(ctxOrBackground(ctx), id)
	if err != nil {
		return cmdbase.ReadError(err)
	}
	screen.Rows = filter.apply(screen.Rows)
	if jsonOut {
		return cmdbase.EncodeProvenance(w, screen, cmdbase.ViaServer, cmdbase.CallerActor(os.Getwd))
	}
	for _, row := range screen.Rows {
		if _, err := fmt.Fprintln(w, row); err != nil {
			return err
		}
	}
	return nil
}

func newAgentsListCmd(d Deps) *cobra.Command {
	var jsonOut, closed bool
	var search string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "list interactive sessions",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if search != "" && !closed {
				return errors.New("--search needs --closed")
			}
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			if closed {
				return runAgentsListClosed(c.Context(), cl, c.OutOrStdout(), search, jsonOut)
			}
			return runAgentsList(c.Context(), cl, c.OutOrStdout(), jsonOut)
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit structured JSON instead of human-readable text")
	cmd.Flags().BoolVar(&closed, "closed", false, "list the stopped and removed chats, newest closed first")
	cmd.Flags().StringVar(&search, "search", "", "with --closed, only the chats whose title or messages contain this text")
	return cmd
}

func runAgentsListClosed(ctx context.Context, cl *apiclient.Client, w io.Writer, search string, jsonOut bool) error {
	list, err := cl.Sessions.Closed(ctxOrBackground(ctx), search)
	if err != nil {
		return cmdbase.ReadError(err)
	}
	if jsonOut {
		return cmdbase.EncodeProvenance(w, list, cmdbase.ViaServer, cmdbase.CallerActor(os.Getwd))
	}
	for _, c := range list {
		cols := []string{c.ID, string(c.State), c.Project, c.Harness, c.Title,
			c.ClosedAt.Format(time.RFC3339), strings.Join(c.Conversations, ","), c.Reason}
		if c.Match != "" {
			cols = append(cols, c.Match)
		}
		if _, err := fmt.Fprintln(w, strings.Join(cols, "\t")); err != nil {
			return err
		}
	}
	return nil
}

func runAgentsList(ctx context.Context, cl *apiclient.Client, w io.Writer, jsonOut bool) error {
	list, err := cl.Sessions.List(ctxOrBackground(ctx))
	if err != nil {
		return cmdbase.ReadError(err)
	}
	if jsonOut {
		return cmdbase.EncodeProvenance(w, list, cmdbase.ViaServer, cmdbase.CallerActor(os.Getwd))
	}
	for _, s := range list {
		if _, err := fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", s.ID, s.Status.State, s.Project, s.Name, s.Dir); err != nil {
			return err
		}
	}
	return nil
}
