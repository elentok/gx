package fixturectl

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/elentok/gx/testutil/gxfixture/serverenv"
)

// execer replaces this process with a command; it returns only on failure.
type execer func(dir, path string, argv, env []string) error

// execInDir hands stdin, the output, signals and the exit code to the command.
func execInDir(dir, path string, argv, env []string) error {
	if err := os.Chdir(dir); err != nil {
		return err
	}
	return syscall.Exec(path, argv, env)
}

// ParseGxArgs reads what follows `gx`: a target, then gx's own arguments as they are.
func ParseGxArgs(args []string) (target string, gxArgs []string, err error) {
	if len(args) < 2 {
		return "", nil, errors.New("usage: gxfixture gx <scenario|pid> <gx arguments>")
	}
	return args[0], args[1:], nil
}

// Gx is the `gx` subcommand: it runs the fixture's gx as the fixture's server
// would, in the demo repo. On success it does not return.
func Gx(target string, args []string) error {
	worktree, roots, err := lookupScope()
	if err != nil {
		return err
	}
	return runGxVerb(execInDir, target, args, worktree, roots, openTimeout, func() { <-time.After(openPoll) })
}

func runGxVerb(run execer, target string, args []string, worktree string, roots []string, timeout time.Duration, pause func()) error {
	if changesLaunchd(args) {
		return errors.New("refusing `server install` and `server uninstall`: the launchd job is the real server's")
	}
	root, info, err := findFixtureRoot("run gx against", target, worktree, roots, timeout, pause)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(serverenv.Path(root))
	if err != nil {
		return err
	}
	var env []string
	if err := json.Unmarshal(data, &env); err != nil {
		return fmt.Errorf("%s: %w", serverenv.Path(root), err)
	}
	// The server got this list through exec.Cmd, where the last of two
	// same-named variables wins; Environ applies the same rule.
	env = (&exec.Cmd{Env: append(env, "PWD="+info.Repo)}).Environ()
	return run(info.Repo, info.Gx, append([]string{info.Gx}, args...), env)
}

// changesLaunchd reports whether args could run `server install` or
// `server uninstall`. It ignores how flags and their values are placed, so it
// refuses more than cobra would run rather than less.
func changesLaunchd(args []string) bool {
	server := slices.Index(args, "server")
	return server >= 0 && slices.ContainsFunc(args[server+1:], func(a string) bool {
		return !strings.HasPrefix(a, "-") && (a == "install" || a == "uninstall")
	})
}
