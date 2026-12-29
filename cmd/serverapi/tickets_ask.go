package serverapi

import (
	"context"
	"fmt"
	"os"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets/ticketlog"
)

// NewAskCmd is `gx tickets ask`: an agent's question, sent to the server
// as a "## Question" + "## Handoff" body. It never starts the server.
func NewAskCmd(d Deps) *cobra.Command {
	var body string
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "ask <project:epic/NN>",
		Short: "record a question on a ticket and pause it as asking",
		Long: fmt.Sprintf(`Record a question on a ticket and pause it as asking.

The body needs two sections: "## Question" (a one-line plain-text summary, at
most %d characters, then optional detail) and "## Handoff" (non-empty).

A gx-question block may carry one key about a mock check: difference:
"<state> | <part> | <property>" names a difference of the recorded mock fail
the Person may approve; unit: "<state>" or "<state> | <part>" names a unit of
the ticket's ## Mock check the Person may remove. It is a top-level key of the
block, not an option's, and there is one per question: one question approves one
difference or removes one unit. It goes only on "type: yes-no", or on "type:
options" with an option whose id is "approve". A key that names nothing, or one
the Person already answered no, is refused.

A unit: "<state> | <part>" key stores the state's mock and build pictures with
the question, shown on the web. A part that can have no pictures asks without
them: its recorded result is "unchecked" or "pass", its mock is a terminal one,
or the project has no gx fixture. Any other part without stored pictures is
refused: run "gx tickets mock check" first.

A difference: key of a web mock is refused: differences wait for the mock
review, so leave the fail recorded and finish. Terminal mocks and projects
without the gx fixture may still ask.`, ticketlog.MaxQuestionSummary),
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			text, err := cmdbase.ReadBodyArg(d.Stdin, body)
			if err != nil {
				return err
			}
			if err := refuseLongSummary(args[0], text); err != nil {
				return err
			}
			addr, err := ticketref.FullAddress(d.Env, args[0])
			if err != nil {
				return err
			}
			var res wire.QueueResult
			err = cmdbase.ServerQueueWrite(d.Dial(), c, jsonOut, func(ctx context.Context, cl *apiclient.Client) (wire.QueueResult, error) {
				var err error
				res, err = cl.Tickets.Ask(ctx, addr, text)
				return res, err
			})
			if err != nil || jsonOut {
				return err
			}
			// A server older than this CLI replies without the event.
			number := ""
			if res.Question != nil {
				number = fmt.Sprintf(" (question %d)", res.Question.Seq)
			}
			// The server refuses a body that does not parse, so a success parses here too.
			q, _ := ticketlog.ParseQuestionStrict(text)
			_, err = fmt.Fprintf(c.OutOrStdout(), "asked %s%s: %s\n", addr, number, q.Summary)
			return err
		},
	}
	cmd.Flags().StringVar(&body, "body", "-", "## Question and ## Handoff sections, or - to read them from stdin")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}

// refuseLongSummary stops an over-long summary before the server call. A refusal
// loses the body, so it is saved to a file the caller can resend after fixing line one.
func refuseLongSummary(addr, text string) error {
	q := ticketlog.ParseQuestionLenient(text)
	if !q.SummaryTooLong() {
		return nil
	}
	f, err := os.CreateTemp("", "gx-ask-*.md")
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.WriteString(text); err != nil {
		return err
	}
	return fmt.Errorf("question summary is %d characters, max %d; body saved to %s\nshorten its first line, then run: gx tickets ask %s --body - < %s",
		utf8.RuneCountInString(q.Summary), ticketlog.MaxQuestionSummary, f.Name(), addr, f.Name())
}

// NewBlockCmd is `gx tickets block`: an agent's report that a sibling ticket
// blocks the one it claimed. It never starts the server.
func NewBlockCmd(d Deps) *cobra.Command {
	var on string
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "block <project:epic/NN>",
		Short: "report that another ticket blocks a claimed one",
		Long: `Report that another ticket of the same epic blocks a claimed ticket.

Only a live iteration with no commit and a clean worktree can report it. After
a success the agent must end its turn.`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			addr, err := ticketref.FullAddress(d.Env, args[0])
			if err != nil {
				return err
			}
			err = cmdbase.ServerQueueWrite(d.Dial(), c, jsonOut, func(ctx context.Context, cl *apiclient.Client) (wire.QueueResult, error) {
				return cl.Tickets.Block(ctx, addr, on)
			})
			if err != nil || jsonOut {
				return err
			}
			_, err = fmt.Fprintf(c.OutOrStdout(), "recorded: %s is blocked on %s; end your turn now\n", addr, on)
			return err
		},
	}
	cmd.Flags().StringVar(&on, "on", "", "the address of the blocking ticket")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}

// NewAnswerCmd is `gx tickets answer`: a person's reply to a paused
// agent's question. The server mirror (serverTree) also takes the state token
// of the question being answered. It never starts the server. Root and
// serverapi both register it.
func NewAnswerCmd(d Deps, serverTree bool) *cobra.Command {
	env, withState := d.Env, serverTree
	var req wire.QueueRequest
	var body string
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "answer <project:epic/NN>",
		Short: "answer the question a paused ticket's live agent is waiting on",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			addr, err := ticketref.FullAddress(env, args[0])
			if err != nil {
				return err
			}
			req.Address, req.Source = addr, "cli"
			if body != "" {
				text, err := cmdbase.ReadBodyArg(env.Stdin, body)
				if err != nil {
					return err
				}
				req.Text = text
			}
			return cmdbase.ServerQueueWrite(env.Dial(), c, jsonOut, func(ctx context.Context, cl *apiclient.Client) (wire.QueueResult, error) {
				res, err := cl.Tickets.Answer(ctx, req)
				if err == nil && res.Refused && res.Reason == wire.ReasonStale && !jsonOut {
					res.Message = staleMessage(res)
				}
				return res, err
			})
		},
	}
	cmd.Flags().StringVar(&req.Choice, "choice", "", "an option id, or yes or no")
	cmd.Flags().StringVar(&req.Note, "note", "", "a note sent with the choice")
	cmd.Flags().StringVar(&body, "body", "", "the free-text answer, or - to read it from stdin")
	if withState {
		cmd.Flags().StringVar(&req.State, "state", "", "the state token of the question being answered")
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}

// staleMessage adds the current question to a stale refusal, so the caller can
// answer it.
func staleMessage(res wire.QueueResult) string {
	if res.Question == nil {
		return res.Message
	}
	return fmt.Sprintf("%s\nquestion %d: %s\nstate: %s", res.Message, res.Question.Seq, res.Question.Summary, res.State)
}
