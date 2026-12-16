package tickets

import (
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/elentok/gx/cmd/agentsession"
	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/tickets/schema"

	"github.com/spf13/cobra"
)

const redFirstForms = "`yes: <the failing assertion line>`, `no: <reason>` or `n/a: <reason>`"

var redFirstValue = regexp.MustCompile(`^(yes|no|n/a): \S.*$`)

// notRedPhrases are what runners print when no assertion ran. They are whole
// phrases, so an assertion that merely mentions a timeout is still accepted.
var notRedPhrases = []string{
	"build failed", "setup failed", "undefined:", "compile error", "no non-test Go files",
	"test timed out after", "Test timed out in", "Test timeout of",
	"Cannot find module", "Failed to resolve import",
}

// checkRedFirstRule is the one Red-first rule, shared by `summary add` and the
// finish guard: the value check, then the case check.
func checkRedFirstRule(v, body string) error {
	if err := checkRedFirstValue(v); err != nil {
		return err
	}
	return checkRedFirstCase(v, body)
}

func checkRedFirstValue(v string) error {
	if !redFirstValue.MatchString(v) {
		return fmt.Errorf("want %s", redFirstForms)
	}
	if !strings.HasPrefix(v, "yes:") {
		return nil
	}
	lower := strings.ToLower(v)
	for _, p := range notRedPhrases {
		if strings.Contains(lower, strings.ToLower(p)) {
			return fmt.Errorf("%q shows a build failure or a timeout, which is not red; want %s", p, redFirstForms)
		}
	}
	return nil
}

// redFirstNoCases are the only openings a `no:` Red-first reason may have on a
// ticket with Test seams. gx does not check that the claim is true.
var redFirstNoCases = []string{"premise rejected", "interrupted", "test-only"}

// checkRedFirstCase refuses a `no:` Red-first value whose reason opens with no
// allowed case, when the ticket body has real Test seams. Shared by
// `summary add` and the finish guard.
func checkRedFirstCase(v, body string) error {
	reason, ok := strings.CutPrefix(v, "no: ")
	if !ok {
		return nil
	}
	seams := strings.ToLower(strings.TrimSpace(schema.Section(body, "Test seams")))
	if seams == "" || strings.HasPrefix(seams, "none") {
		return nil
	}
	reason = strings.ToLower(strings.TrimSpace(reason))
	for _, c := range redFirstNoCases {
		if strings.HasPrefix(reason, c) {
			return nil
		}
	}
	return fmt.Errorf("this ticket has Test seams, so a `no:` reason must start with `premise rejected`, `interrupted` or `test-only`; otherwise do the red run first (load the gx-tdd skill)")
}

// checkOverrunValue is the one rule for an Overrun value, shared by
// `summary add` and the finish guard: it must not open by denying a cause.
func checkOverrunValue(v string) error {
	words := strings.Fields(v)
	if len(words) > 0 {
		switch strings.ToLower(strings.TrimFunc(words[0], unicode.IsPunct)) {
		case "nothing", "none", "n/a":
		default:
			return nil
		}
	}
	return errors.New("--overrun must name what cost the extra tokens")
}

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
			// Here, not in runTicketsSummaryAdd: only the flag set tells a blank
			// value from an absent one.
			if c.Flags().Changed("overrun") {
				s.Overrun = strings.TrimSpace(s.Overrun)
				if err := checkOverrunValue(s.Overrun); err != nil {
					return fmt.Errorf("invalid --overrun %q: %w", s.Overrun, err)
				}
			}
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
		{"red-first", &s.RedFirst, "yes: <the failing assertion line>, no: <reason> or n/a: <reason>"},
	} {
		cmd.Flags().StringVar(f.value, f.name, "", f.usage)
		_ = cmd.MarkFlagRequired(f.name)
	}
	cmd.Flags().StringVar(&s.Overrun, "overrun", "", "what cost the extra tokens; required to finish above 2x the context budget")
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
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := checkRedFirstRule(s.RedFirst, schema.ParseBody(string(raw))); err != nil {
		return fmt.Errorf("invalid --red-first %q: %w", s.RedFirst, err)
	}
	now := time.Now
	if d.Now != nil {
		now = d.Now
	}
	s.Label = "agent"
	err = schema.UpdateTicketWithBody(path, func(_ *schema.Ticket, body *string) {
		s.Time = now()
		*body = schema.AppendIterationSummary(*body, s)
	})
	if err != nil {
		return err
	}
	return PingAndPrintTicketRef(d.Env, path, false, w)
}
