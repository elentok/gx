package agent

import (
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/elentok/gx/cmd/agentsession"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmdrules"
	"github.com/spf13/cobra"
)

// guardBashExitCode is the exit code a Claude Code PreToolUse hook uses to
// block the tool call and feed stderr back to the agent.
const guardBashExitCode = 2

var (
	sedInPlace   = regexp.MustCompile(`\bsed\b[^|;&\n]*\s(-i|-[a-zA-Z]*i[a-zA-Z]*|--in-place)(\s|=|$)`)
	heredoc      = regexp.MustCompile(`<<-?\s*['"]?[A-Za-z_]`)
	fileRedirect = regexp.MustCompile(`(^|[^<>&0-9])>>?\s*[^\s>&]`)
	devNull      = regexp.MustCompile(`>>?\s*/dev/null`)
	scriptHeredc = regexp.MustCompile(`\b(python[0-9.]*|perl|ruby|node)\b[^\n]*<<`)
)

// hasScriptHeredocBody reports whether an interpreter heredoc (python <<EOF)
// feeds a script that has content. An empty or whitespace-only body runs
// nothing, so it is allowed.
func hasScriptHeredocBody(command string) bool {
	delim := ""
	inScript := false
	for line := range strings.SplitSeq(command, "\n") {
		if delim != "" {
			if strings.TrimSpace(line) == delim {
				delim = ""
				continue
			}
			if inScript && strings.TrimSpace(line) != "" {
				return true
			}
			continue
		}
		if m := cmdrules.HeredocStart.FindStringSubmatch(line); m != nil {
			delim = m[1]
			inScript = scriptHeredc.MatchString(line)
		}
	}
	return false
}

// guardBashCommand returns why command must not run, or "" when it may.
// It blocks the ways agents edit files that bypass Edit's staleness check
// (sed -i, heredocs redirected into a file, interpreter heredoc scripts),
// commands that waste a run (a piped gx brief, the pnpm e2e script, an rm that
// stops for a permission prompt, rg -h, a git push without a remote and branch, killall or pkill without -P), a full
// environment dump and a read of the gx config file.
func guardBashCommand(command string) string {
	return guardBashReason(command, "the Edit or Write tool")
}

// guardBashReason is guardBashCommand with the harness's edit tool named in the hint.
func guardBashReason(command, editTool string) string {
	hint := "Use " + editTool + " instead: it fails loudly on a stale read, a shell edit does not."
	switch {
	case cmdrules.PipedBrief(command):
		// Claude Code shows a hook's stderr only on a blocking exit, so the
		// warning is a refusal; the unpiped command passes.
		return "gx brief and gx check already print the result and the log path, so no extra pipe is needed. A pipe into tail, head or cut hides the exit code and the log path. Run the command again without the pipe."
	case cmdrules.PnpmE2E(cmdrules.WithoutHeredocBodies(command)):
		return "pnpm can drop the file and -g filter of the e2e script, and then every flow runs. Run `gx brief -C <web dir> playwright <file> <flow numbers>` instead (or `--all` for the whole suite)."
	case cmdrules.PushWithoutRefspec(command):
		return "A `git push` without a remote and a branch can publish every branch that has a remote twin, main included (push.default=matching). Write `git push origin <branch>`."
	case rmOnVariablePath(command):
		return "An rm target that starts with a bare variable stops for a permission prompt that no one answers: an empty variable points it at /. Write it as `rm \"${VAR:?}\"/...`, which fails when the variable is empty."
	case rgShortH(command):
		return "In ripgrep `-h` prints the help text and searches nothing. Use `-I` (`--no-filename`) to hide file names. Use `rg --help` if you want the help text."
	case rgWithoutPath(command):
		return "`rg` with no path reads stdin, which never closes in an agent shell, so it hangs until the tool times out. Give it a path, as in `rg PATTERN .`."
	case killsByName(command):
		return "A kill by name (killall, pkill without -P) can end the person's own processes. Save the PID when you start the process and run `kill <pid>` on it in the same call or write it to a file to read later (a shell variable does not outlive one Bash call), stop the background task, or use `pkill -P <parent pid>` for a parent's children."
	case dumpsEnvironment(command):
		return "A full environment dump can print secrets into the transcript. Read one value with `printenv NAME`."
	// Before the sed rule, whose hint would send the agent to edit this file.
	case readsGxConfig(command):
		return "The gx config file holds secrets, so do not read it. Run `gx config show` (secrets are redacted), `gx config get <key>` or `gx agent model <tier>` instead."
	case sedInPlace.MatchString(command):
		return "sed -i edits files behind Edit's back. " + hint
	case scriptHeredc.MatchString(command) && hasScriptHeredocBody(command):
		return "Every interpreter heredoc script is refused, read-only ones too: a hanging one is invisible. Write the script to a scratch file with " + editTool + ", then run it (`python3 <file>`). Do not rewrite files from a script: change files with " + editTool + "."
	case heredoc.MatchString(command) && fileRedirect.MatchString(cmdrules.WithoutQuotedText(devNull.ReplaceAllString(cmdrules.WithoutHeredocBodies(command), ""))):
		return "A heredoc written into a file skips imports and indentation checks. " + hint
	}
	return ""
}

func newAgentGuardBashCmd() *cobra.Command {
	var harnessName string
	cmd := &cobra.Command{
		Use:   "guard-bash",
		Short: "PreToolUse hook: reject shell file edits (sed -i, heredoc writes), rg -h, rg with no path, git push without a remote and branch, killall and pkill without -P, environment dumps and gx config file reads in ralph-loop agent and Design sessions",
		Args:  cobra.NoArgs,
		// Quiet so a rejection prints only the reason the agent should read.
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(c *cobra.Command, _ []string) error {
			editTool := "the Edit or Write tool"
			if harnessName == agentsession.Codex {
				editTool = "apply_patch"
			}
			raw, err := io.ReadAll(c.InOrStdin())
			if err != nil {
				return err
			}
			var in struct {
				ToolInput struct {
					Command string `json:"command"`
				} `json:"tool_input"`
			}
			// A payload we can't read must not block the agent.
			if json.Unmarshal(raw, &in) != nil {
				return nil
			}
			reason := guardBashReason(strings.TrimSpace(in.ToolInput.Command), editTool)
			if reason == "" {
				return nil
			}
			fmt.Fprintln(c.ErrOrStderr(), reason)
			return &cmdbase.ExitError{Code: guardBashExitCode}
		},
	}
	cmd.Flags().StringVar(&harnessName, "harness", agentsession.Claude, `the harness running the hook: "claude" or "codex"`)
	return cmd
}

// newAgentGuardQuestionCmd is the Codex PreToolUse hook for request_user_input.
// A hook cannot tell Plan mode from any other, so it always blocks.
func newAgentGuardQuestionCmd() *cobra.Command {
	return &cobra.Command{
		Use:           "guard-question",
		Short:         "PreToolUse hook: reject Codex's request_user_input in favour of gx tickets ask",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(c *cobra.Command, _ []string) error {
			fmt.Fprintln(c.ErrOrStderr(), "Do not use request_user_input. To ask a person, run `gx tickets ask <addr> --body -` (a `## Question` and a `## Handoff` section on stdin), then end your turn.")
			return &cmdbase.ExitError{Code: guardBashExitCode}
		},
	}
}
