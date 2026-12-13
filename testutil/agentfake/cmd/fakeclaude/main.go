// Command fakeclaude is the one fake claude binary e2e fixtures install as
// "claude" on PATH. It runs the interactive TUI fake; in a worktree carrying
// agentfake.WorkerConfigFile it also does a ticket's work for each skill
// prompt. Design-chat mode joins it here. The login commands (`auth status`,
// `auth login`) are answered by claudefake, before any TUI.
package main

import (
	"fmt"
	"os"

	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/agentfake/tuiclaude"
	"github.com/elentok/gx/testutil/claudefake"
)

func main() {
	if code, handled := claudefake.RunClaude(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); handled {
		os.Exit(code)
	}
	if agentfake.IsHeadlessClaude(os.Args[1:]) {
		if err := agentfake.LogEnvLaunch("claude", os.Args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		agentfake.Claude()
	}
	tuiclaude.TUIClaude()
}
