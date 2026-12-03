// Package cleancache is `gx brief go-clean-cache`.
package cleancache

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/gocachegate"
)

// Run waits for the cache gate (no registered build, no `go` process), then
// runs `go clean -cache` in dir. It is not a brief.Tool: it keeps no test log.
// It needs only the state dir, so it works with the server stopped.
func Run(dir, stateDir string, env []string, gate gocachegate.Deps, out io.Writer) int {
	exe, err := brief.LookPath(env, "go")
	if err != nil {
		fmt.Fprintf(out, "brief: cannot run go: %v\n", err)
		return brief.ExitCantRun
	}
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		fmt.Fprintf(out, "brief: cannot make the state dir: %v\n", err)
		return brief.ExitCantRun
	}
	release, _, err := gate.WaitExclusive(context.Background(), stateDir)
	if err != nil {
		fmt.Fprintf(out, "brief: cache gate: %v\n", err)
		return brief.ExitCantRun
	}
	defer release()
	cmd := exec.Command(exe, "clean", "-cache")
	cmd.Dir = dir
	// A nil Cmd.Env would inherit the process's environment.
	cmd.Env = append([]string{}, env...)
	if b, err := cmd.CombinedOutput(); err != nil {
		fmt.Fprintf(out, "brief: go clean -cache failed: %v\n%s", err, b)
		return brief.ExitFail
	}
	fmt.Fprintln(out, "go clean -cache: done")
	return brief.ExitPass
}
