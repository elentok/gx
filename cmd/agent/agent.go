package agent

import (
	"errors"
	"fmt"
	"io"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/cmd/agentsession"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner/holder"
	ralphagent "github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/sessionlookup"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketspec"
	"github.com/elentok/gx/transcript"
	"github.com/elentok/gx/ui/nav"
	"github.com/spf13/cobra"
)

// Deps is the runtime context of every command in this package.
type Deps struct {
	cmdbase.Env
	// OpenTab opens the TUI on a tab; root passes its own runner so this
	// package does not import the TUI.
	OpenTab             func(nav.TabID) error
	ReadClaudeOccupancy func(cwd, sessionID string) (occupancy int, ok bool, err error)
	VerifyCodexSession  func(cwd, sessionID string) (ok bool, err error)
	ReadCodexContext    func(cwd, sessionID string) (tokens int, ok bool, err error)
	// ReadFirstContext reads the context of the session's first model call.
	ReadFirstContext func(agent, cwd, sessionID string) (tokens int, ok bool, err error)
	// ReadAutoAdvance reads a gx session's auto-advance switch from the server.
	ReadAutoAdvance func(sessionID string) (bool, error)
	// ReadSessionHarness reads a gx session's harness name from the server.
	ReadSessionHarness func(sessionID string) (string, error)
}

// DefaultDeps wires the production hooks. Env and OpenTab are the caller's.
func DefaultDeps(dirs config.Dirs, roots sessionlookup.Roots) Deps {
	return Deps{
		ReadClaudeOccupancy: func(cwd, sessionID string) (int, bool, error) {
			return transcript.LastAssistantOccupancyIn(roots.Home, cwd, sessionID)
		},
		VerifyCodexSession: func(cwd, sessionID string) (bool, error) {
			return codexsession.VerifyIdentityIn(roots.CodexHome, cwd, sessionID, codexsession.OrAnyFolder())
		},
		ReadCodexContext: func(cwd, sessionID string) (int, bool, error) {
			return codexsession.LastContextTokensIn(roots.CodexHome, cwd, sessionID, codexsession.OrAnyFolder())
		},
		ReadFirstContext: func(agent, cwd, sessionID string) (int, bool, error) {
			if agent == agentsession.Claude {
				return transcript.FirstCallOccupancyIn(roots.Home, cwd, sessionID)
			}
			stats, ok, err := codexsession.ReadStatsIn(roots.CodexHome, cwd, sessionID, codexsession.OrAnyFolder())
			return stats.FirstContext, ok && stats.FirstContext > 0, err
		},
		ReadAutoAdvance:    func(sessionID string) (bool, error) { return readServerAutoAdvance(dirs, sessionID) },
		ReadSessionHarness: func(sessionID string) (string, error) { return agentsession.ServerHarness(dirs, sessionID) },
	}
}

// New builds `gx agent`.
func New(d Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "agent",
		Short: "agent-neutral inspection of the running coding-agent session",
	}
	cmd.AddCommand(newAgentContextWindowCmd(d), newAgentActionableCmd(d), newAgentLinkCmd(d), newAgentTranscriptCmd(d), newAgentStepCmd(d), newAgentProgressCmd(d), newAgentSessionStartCmd(d, sessionStartTimeout), newAgentGuardBashCmd(), newAgentGuardQuestionCmd(), newAgentPermissionRequestCmd(), newAgentAskQuestionCmd(d), newAgentModelCmd(d), newAgentContextNoteCmd(d))
	return cmd
}

// NewHolder builds the hidden `gx agent-holder`.
func NewHolder() *cobra.Command {
	var dir, kind string
	var opts holder.HolderOptions
	cmd := &cobra.Command{
		Use:   "agent-holder --session-id <uuid> [--harness <name>] [--gx-session <id>] [--cols N --rows N] [--trust] --dir <agent-dir> -- <cmd...>",
		Short: "run a pty agent and record its output (started by the pty runner and the server)",
		// Internal helper; the pty runner launches it under setsid.
		Hidden: true,
		Args:   cobra.MinimumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return holder.RunHarnessHolder(dir, agentrunner.Kind(kind), opts, args)
		},
	}
	cmd.Flags().IntVar(&opts.Cols, "cols", 0, "the pty's width (default the loop's)")
	cmd.Flags().IntVar(&opts.Rows, "rows", 0, "the pty's height (default the loop's)")
	// The id also sits in the holder's cmdline, which the liveness check requires.
	cmd.Flags().StringVar(&opts.SessionID, "session-id", "", "the agent's session id")
	cmd.Flags().StringVar(&kind, "harness", string(harness.Claude), "the harness that watches the agent")
	cmd.Flags().StringVar(&opts.GXSession, "gx-session", "", "the gx session id, set as "+holder.AgentSessionEnv+" in the agent's env")
	cmd.Flags().StringVar(&dir, "dir", "", "the agent directory")
	cmd.Flags().BoolVar(&opts.Trust, "trust", false, "answer the harness's trust dialog")
	cmd.Flags().IntVar(&opts.ProcCap, "proc-cap", 0, "cap the agent's process tree at this many processes of the uid (default none)")
	cmd.Flags().BoolVar(&opts.HoldInput, "hold-input", false, "gx owns the input from launch until its first batch ends")
	cmd.Flags().BoolVar(&opts.CodexAppServer, "codex-app-server", false, "host a private Codex App Server for the terminal")
	_ = cmd.MarkFlagRequired("session-id")
	_ = cmd.MarkFlagRequired("dir")
	return cmd
}

func newAgentContextWindowCmd(d Deps) *cobra.Command {
	var agent, session, cwd, fits string

	cmd := &cobra.Command{
		Use:   "context-window",
		Short: "print the active Claude or Codex session's total, prefix and work context tokens, and whether to fork",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if fits != "" {
				return runAgentFits(d, c.OutOrStdout(), agent, session, cwd, fits)
			}
			target, total, err := runAgentContextWindow(d, agent, session, cwd)
			if err != nil {
				return err
			}
			printContextWindow(d, c.OutOrStdout(), target, total)
			return nil
		},
	}
	cmd.Flags().StringVar(&agent, "agent", "", `override auto-detection: "claude" or "codex"`)
	cmd.Flags().StringVar(&session, "session", "", "override the session id (requires --agent; skips env-var detection)")
	cmd.Flags().StringVar(&cwd, "cwd", "", "override the working directory used for identity matching")
	cmd.Flags().StringVar(&fits, "fits", "", "design step to chain into (or spec-redraft or claim-check): exit 0 and print fits if the context has room for it, exit 1 and print stop if not")
	return cmd
}

// resolveSession picks the session to read: the --agent/--session override, or
// the one the env names.
func resolveSession(d Deps, agent, session string) (agentsession.Session, error) {
	none := agentsession.Session{}
	if agent != "" {
		if agent != agentsession.Claude && agent != agentsession.Codex {
			return none, fmt.Errorf(`invalid --agent %q: want "claude" or "codex"`, agent)
		}
		id := session
		if id == "" {
			id = d.Getenv(agentsession.EnvVar(agent))
		}
		if id == "" {
			return none, fmt.Errorf("no session id for --agent %s: pass --session or set %s", agent, agentsession.EnvVar(agent))
		}
		return agentsession.Session{Agent: agent, ID: id}, nil
	}

	if session != "" {
		return none, fmt.Errorf("--session requires --agent")
	}

	s, err := agentsession.Detect(agentsession.Source{Getenv: d.Getenv, ReadSessionHarness: d.ReadSessionHarness})
	switch {
	case errors.Is(err, agentsession.ErrNone):
		return none, fmt.Errorf("%w, or pass --agent/--session", err)
	case errors.Is(err, agentsession.ErrAmbiguous):
		return none, fmt.Errorf("%w; pass --agent to disambiguate", err)
	}
	return s, err
}

// contextTarget is the session a context reading is about.
type contextTarget struct {
	cwd     string
	session agentsession.Session
}

// runAgentContextWindow resolves the active agent session (auto-detected via
// env vars, or pinned via the --agent/--session/--cwd overrides), verifies
// it belongs to cwd, and returns its current context-occupancy token count.
func runAgentContextWindow(d Deps, agent, session, cwdOverride string) (contextTarget, int, error) {
	none := contextTarget{}
	cwd := cwdOverride
	if cwd == "" {
		var err error
		cwd, err = d.Getwd()
		if err != nil {
			return none, 0, err
		}
	}

	s, err := resolveSession(d, agent, session)
	if err != nil {
		return none, 0, err
	}
	read := readCodexContextWindow
	if s.Agent == agentsession.Claude {
		read = readClaudeContextWindow
	}
	total, err := read(d, cwd, s.ID)
	return contextTarget{cwd: cwd, session: s}, total, err
}

// printContextWindow splits total into the session's prefix and its own work.
// A first call that cannot be read must not hide the total, which drives the
// fork limit, so it takes the fallback prefix and a "~" instead of an error.
func printContextWindow(d Deps, out io.Writer, target contextTarget, total int) {
	first, ok, err := d.ReadFirstContext(target.session.Agent, target.cwd, target.session.ID)
	if err != nil || !ok {
		first = 0
	}
	work, approximate := ticketspec.Work(tickets.Ticket{ActualContextWindow: total, PrefixTokens: first})
	prefix, mark := first, ""
	if approximate {
		prefix, mark = ticketspec.FallbackPrefixTokens, "~"
	}
	fork := "no"
	if total >= ralphagent.ForkPoint {
		fork = "yes"
	}
	fmt.Fprintf(out, "total=%d prefix=%s%d work=%s%d fork=%s\n", total, mark, prefix, mark, work, fork)
}

// errCodexNoUsage marks a verified Codex session with no token_count yet;
// only --fits maps it to 0 used tokens.
var errCodexNoUsage = errors.New("no context usage yet")

func readClaudeContextWindow(d Deps, cwd, sessionID string) (int, error) {
	occupancy, ok, err := d.ReadClaudeOccupancy(cwd, sessionID)
	if err != nil {
		return 0, fmt.Errorf("reading claude session %s: %w", sessionID, err)
	}
	if !ok {
		return 0, fmt.Errorf("no claude transcript found for session %s in %s", sessionID, cwd)
	}
	return occupancy, nil
}

func readCodexContextWindow(d Deps, cwd, sessionID string) (int, error) {
	verified, err := d.VerifyCodexSession(cwd, sessionID)
	if err != nil {
		return 0, fmt.Errorf("verifying codex session %s: %w", sessionID, err)
	}
	if !verified {
		return 0, fmt.Errorf("no codex session %s found for %s", sessionID, cwd)
	}
	tokens, ok, err := d.ReadCodexContext(cwd, sessionID)
	if err != nil {
		return 0, fmt.Errorf("reading codex session %s: %w", sessionID, err)
	}
	if !ok {
		return 0, fmt.Errorf("codex session %s has no context usage yet: %w", sessionID, errCodexNoUsage)
	}
	return tokens, nil
}
