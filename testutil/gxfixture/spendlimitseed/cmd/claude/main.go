// Command claude is the scripted claude of the spend-limit scenario: it answers
// `claude -p /usage` as readfake does and behaves as the normal fake claude for
// every other call, so a queued ticket can run.
package main

import (
	"os"

	"github.com/elentok/gx/testutil/agentfake/tuiclaude"
	"github.com/elentok/gx/testutil/claudefake"
	"github.com/elentok/gx/testutil/readfake"
)

func main() {
	if args := os.Args[1:]; len(args) >= 2 && args[0] == "-p" && args[1] == "/usage" {
		os.Exit(readfake.RunClaude())
	}
	if code, handled := claudefake.RunClaude(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); handled {
		os.Exit(code)
	}
	tuiclaude.TUIClaude()
}
