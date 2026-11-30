package tickets

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/elentok/gx/cmd/agentsession"
	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/tickets/schema"

	"github.com/spf13/cobra"
)

var redFirstValue = regexp.MustCompile(`^(yes|(no|n/a): \S.*)$`)

func newTicketsSummaryCmd(d Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "summary",
		Short: "write a ticket's iteration summaries",
	}
	cmd.AddCommand(newTicketsSummaryAddCmd(d))
	return cmd
}

func newTicketsSummaryAddCmd(d Deps) *cobra.Command {
	var s schema.IterationSummary
	var sessionID string
	cmd := &cobra.Command{
		Use:   "add <addr|path>",
		Short: "append your entry to the ticket's ## Iteration summaries",
		Long: "Appends one entry, with the session id and the current time, to ## Iteration summaries.\n" +
			"Earlier entries are not changed. The session id comes from the agent's env; --session-id overrides.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			path, err := ticketref.ResolveWriteRef(d.dirs(), d.Getwd, args[0])
			if err != nil {
				return err
			}
			if !c.Flags().Changed("session-id") {
				if sessionID, err = detectSessionID(d); err != nil {
					return err
				}
			}
			s.SessionID = sessionID
			return runTicketsSummaryAdd(d, path, s, c.OutOrStdout())
		},
	}
	for _, f := range []struct {
		name  string
		value *string
		usage string
	}{
		{"did", &s.Did, "what this iteration did"},
		{"went-wrong", &s.WentWrong, `what went wrong, or "Nothing"`},
		{"decisions", &s.Decisions, "decisions taken"},
		{"left", &s.Left, "what is left"},
		{"red-first", &s.RedFirst, "yes, no: <reason> or n/a: <reason>"},
	} {
		cmd.Flags().StringVar(f.value, f.name, "", f.usage)
		_ = cmd.MarkFlagRequired(f.name)
	}
	cmd.Flags().StringVar(&sessionID, "session-id", "", "the session id (default: detected from the agent's env)")
	return cmd
}

func detectSessionID(d Deps) (string, error) {
	s, err := agentsession.Detect(agentsession.Source{Getenv: d.Getenv, ReadSessionHarness: d.ReadSessionHarness})
	if errors.Is(err, agentsession.ErrNone) || errors.Is(err, agentsession.ErrAmbiguous) {
		return "", fmt.Errorf("%w; or pass --session-id", err)
	}
	return s.ID, err
}

// runTicketsSummaryAdd appends s to path's ticket as an agent entry, under the
// per-ticket lock, and prints the ticket's address.
func runTicketsSummaryAdd(d Deps, path string, s schema.IterationSummary, w io.Writer) error {
	for _, f := range []struct{ flag, value string }{
		{"session-id", s.SessionID},
		{"did", s.Did},
		{"went-wrong", s.WentWrong},
		{"decisions", s.Decisions},
		{"left", s.Left},
		{"red-first", s.RedFirst},
	} {
		if strings.TrimSpace(f.value) == "" {
			return fmt.Errorf("--%s is blank", f.flag)
		}
	}
	s.RedFirst = strings.TrimSpace(s.RedFirst)
	if !redFirstValue.MatchString(s.RedFirst) {
		return fmt.Errorf("invalid --red-first %q: want `yes`, `no: <reason>` or `n/a: <reason>`", s.RedFirst)
	}
	now := time.Now
	if d.Now != nil {
		now = d.Now
	}
	s.Label = "agent"
	err := schema.UpdateTicketWithBody(path, func(_ *schema.Ticket, body *string) {
		s.Time = now()
		*body = schema.AppendIterationSummary(*body, s)
	})
	if err != nil {
		return err
	}
	ticketref.PingServer(d.Env, path)
	return PrintTicketRef(path, false, w)
}
