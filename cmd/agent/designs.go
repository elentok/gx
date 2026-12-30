package agent

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/server/wire/prompttext"
	"github.com/spf13/cobra"
)

// NewDesigns is `gx designs`: the Designs, the sessions that run gx-design
// on a map epic.
func NewDesigns(d Deps) *cobra.Command {
	cmd := &cobra.Command{Use: "designs", Short: "map epics' design sessions owned by the server", Args: cobra.NoArgs}
	cmd.AddCommand(newDesignsOpenCmd(d), newDesignsDeleteCmd(d), newDesignsPromoteCmd(d), newDesignsRetryPromoteCmd(d), newDesignsWorktreeCmd(d), newDesignsDraftsCmd(d), newDesignsImagesCmd(d))
	return cmd
}

// runDesignsWorktree never starts the server: a dead socket is a refusal. The
// caller's own gx session, when set, is left out of the rebase's live check.
func runDesignsWorktree(ctx context.Context, cl *apiclient.Client, w io.Writer, jsonOut bool, req wire.DesignWorktreeRequest) error {
	res, err := cl.Sessions.DesignWorktree(ctxOrBackground(ctx), req)
	switch {
	case apiclient.IsNotRunning(err):
		res = wire.DesignWorktreeResult{Refused: true, Reason: wire.ReasonServerNotRunning, Message: notRunningMessage}
	case err != nil:
		return fmt.Errorf("server write failed: %w", err)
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
	if _, err := fmt.Fprintln(w, res.Path); err != nil {
		return err
	}
	if res.Note == "" {
		return nil
	}
	_, err = fmt.Fprintln(w, res.Note)
	return err
}

func newDesignsWorktreeCmd(d Deps) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "worktree <project:epic>",
		Short: "print the map's design worktree, made and rebased onto trunk if needed (the trunk checkout after Branch)",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			req := wire.DesignWorktreeRequest{Epic: args[0], ExcludeSession: os.Getenv(holder.AgentSessionEnv)}
			return runDesignsWorktree(c.Context(), cl, c.OutOrStdout(), jsonOut, req)
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}

// runDesignsDelete never starts the server: a dead socket is a refusal.
func runDesignsDelete(ctx context.Context, cl *apiclient.Client, w io.Writer, jsonOut bool, epic string) error {
	res, err := cl.Sessions.DeleteDesign(ctxOrBackground(ctx), wire.DesignDeleteRequest{Epic: epic})
	return printSessionResult(w, jsonOut, res, err)
}

func newDesignsDeleteCmd(d Deps) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "delete <project:epic>",
		Short: "delete an uncharted design: a map with no Destination, no tickets and no live session",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			return runDesignsDelete(c.Context(), cl, c.OutOrStdout(), jsonOut, args[0])
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}

// runDesignsPromote never starts the server: a dead socket is a refusal.
func runDesignsPromote(ctx context.Context, cl *apiclient.Client, w io.Writer, jsonOut bool, req ops.DesignPromoteRequest) error {
	res, err := cl.Sessions.PromoteDesign(ctxOrBackground(ctx), req)
	return printPromoteResult(w, jsonOut, req.Epic, res, err)
}

// printPromoteResult prints the answer of a promote of epic. A Design deleted
// without an Initiative is no refusal, yet fails in both modes. An Initiative
// whose session did not start fails in text mode only, as in runDesignsOpen.
func printPromoteResult(w io.Writer, jsonOut bool, epic string, res wire.SessionResult, err error) error {
	deleted := err == nil && res.Reason == ops.ReasonPromoteDesignDeleted
	if deleted && !jsonOut {
		return fmt.Errorf("%s: %s", res.Reason, res.Message)
	}
	if err == nil && !jsonOut && res.EpicCreated {
		if res.StartError != "" {
			if _, werr := fmt.Fprintln(w, epic); werr != nil {
				return werr
			}
			return fmt.Errorf("%s is now an Initiative but its session did not start: %s", epic, res.StartError)
		}
		if _, werr := fmt.Fprintf(w, "%s is now an Initiative\n", epic); werr != nil {
			return werr
		}
	}
	if perr := printSessionResult(w, jsonOut, res, err); perr != nil {
		return perr
	}
	if deleted {
		return cmdbase.JSONRefusalExit(true)
	}
	return nil
}

func newDesignsPromoteCmd(d Deps) *cobra.Command {
	var jsonOut bool
	var findings string
	cmd := &cobra.Command{
		Use:   "promote <project:epic> --findings <text|->",
		Short: "turn an uncharted design into an Initiative",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			text, err := cmdbase.ReadBodyArg(c.InOrStdin(), findings)
			if err != nil {
				return fmt.Errorf("read findings from stdin: %w", err)
			}
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			return runDesignsPromote(c.Context(), cl, c.OutOrStdout(), jsonOut, ops.DesignPromoteRequest{Epic: args[0], Findings: text})
		},
	}
	cmd.Flags().StringVar(&findings, "findings", "", "what the design found, or - to read it from stdin")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}

// runDesignsRetryPromote never starts the server: a dead socket is a refusal.
func runDesignsRetryPromote(ctx context.Context, cl *apiclient.Client, w io.Writer, jsonOut bool, req ops.DesignRetryPromoteRequest) error {
	res, err := cl.Sessions.RetryPromoteDesign(ctxOrBackground(ctx), req)
	return printPromoteResult(w, jsonOut, req.Epic, res, err)
}

func newDesignsRetryPromoteCmd(d Deps) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "retry-promote <project:epic>",
		Short: "finish a promote that deleted its Design and created no Initiative",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			return runDesignsRetryPromote(c.Context(), cl, c.OutOrStdout(), jsonOut, ops.DesignRetryPromoteRequest{Epic: args[0]})
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}

// runDesignsOpen never starts the server: a dead socket is a refusal.
func runDesignsOpen(ctx context.Context, cl *apiclient.Client, w io.Writer, jsonOut bool, req wire.DesignOpenRequest) error {
	res, err := cl.Sessions.OpenDesign(ctxOrBackground(ctx), req)
	// A New Design whose map was written but whose session did not start is a
	// failure in text mode; --json carries epic_created and start_error at exit 0.
	if err == nil && !jsonOut && !res.Refused && res.EpicCreated && res.StartError != "" {
		if _, werr := fmt.Fprintf(w, "%s:%s\n", req.Project, req.Epic); werr != nil {
			return werr
		}
		return fmt.Errorf("design %s:%s was created but its session did not start: %s", req.Project, req.Epic, res.StartError)
	}
	return printSessionResult(w, jsonOut, res, err)
}

// readIdea resolves --idea: "-" reads stdin, capped one byte past the prompt
// limit so the server refuses an oversized idea instead of the CLI buffering it.
func readIdea(idea string, stdin io.Reader) (string, error) {
	if idea != "-" {
		return idea, nil
	}
	b, err := io.ReadAll(io.LimitReader(stdin, prompttext.MaxSessionPromptBytes+1))
	if err != nil {
		return "", fmt.Errorf("read idea from stdin: %w", err)
	}
	return string(b), nil
}

// designOpenRequest builds the request for `gx designs open`. --idea and
// --project start a New Design, where the argument is the slug the map will
// take; they go together and exclude --new. Only a New Design takes images,
// made absolute here because the server's cwd differs.
func designOpenRequest(arg, idea, project string, images []string, fresh bool) (wire.DesignOpenRequest, error) {
	req := wire.DesignOpenRequest{Epic: arg, New: fresh}
	if idea == "" && project == "" {
		if len(images) > 0 {
			return req, fmt.Errorf("--image needs --idea and --project")
		}
		return req, nil
	}
	switch {
	case idea == "":
		return req, fmt.Errorf("--project needs --idea")
	case project == "":
		return req, fmt.Errorf("--idea needs --project")
	case fresh:
		return req, fmt.Errorf("--new cannot be combined with --idea and --project")
	}
	req.NewDesign, req.Idea, req.Project = true, idea, project
	req.FromSession = os.Getenv(holder.AgentSessionEnv)
	for _, p := range images {
		abs, err := filepath.Abs(p)
		if err != nil {
			return req, fmt.Errorf("--image %s: %w", p, err)
		}
		req.ImagePaths = append(req.ImagePaths, abs)
	}
	return req, nil
}

func newDesignsOpenCmd(d Deps) *cobra.Command {
	var jsonOut, fresh bool
	var idea, project string
	var images []string
	cmd := &cobra.Command{
		Use:   "open <project:epic[/NN]> [--new] | open <slug> --idea <text> --project <project> [--image <path>]...",
		Short: "print the Design's live session, starting one if there is none",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			text, err := readIdea(idea, c.InOrStdin())
			if err != nil {
				return err
			}
			req, err := designOpenRequest(args[0], text, project, images, fresh)
			if err != nil {
				return err
			}
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			return runDesignsOpen(c.Context(), cl, c.OutOrStdout(), jsonOut, req)
		},
	}
	cmd.Flags().BoolVar(&fresh, "new", false, "stop the live session and start a fresh one")
	cmd.Flags().StringVar(&idea, "idea", "", "start a New Design for this idea, or - to read it from stdin (the argument is the map's slug)")
	cmd.Flags().StringVar(&project, "project", "", "project the New Design's map will live in")
	cmd.Flags().StringArrayVar(&images, "image", nil, "image or other file to copy into the New Design's map (repeatable)")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}
