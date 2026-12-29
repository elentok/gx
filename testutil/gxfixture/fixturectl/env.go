package fixturectl

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/testutil/gxfixture/browsersession"
	"github.com/elentok/gx/testutil/gxfixture/output"
)

// Env is the `env` subcommand: it prints the export lines of a running fixture
// and never starts one.
func Env(target string, showSecrets bool) error {
	worktree, roots, err := lookupScope()
	if err != nil {
		return err
	}
	return printEnv(os.Stdout, target, showSecrets, worktree, roots, openTimeout, func() { <-time.After(openPoll) })
}

// ParseEnvArgs reads what follows `env`: one target and an optional
// --show-secrets.
func ParseEnvArgs(args []string) (target string, showSecrets bool, err error) {
	usage := errors.New("usage: gxfixture env <scenario|pid> [--show-secrets]")
	for _, arg := range args {
		switch {
		case arg == "--show-secrets":
			showSecrets = true
		case target == "" && !strings.HasPrefix(arg, "-"):
			target = arg
		default:
			return "", false, usage
		}
	}
	if target == "" {
		return "", false, usage
	}
	return target, showSecrets, nil
}

func printEnv(w io.Writer, target string, showSecrets bool, worktree string, roots []string, timeout time.Duration, pause func()) error {
	info, err := findFixture("env", target, worktree, roots, timeout, pause)
	if err != nil {
		return err
	}
	if err := adoptCallerBrowser(&info); err != nil {
		return err
	}
	out := info.ShellEnv()
	if showSecrets {
		out += info.SecretShellEnv()
	}
	_, err = fmt.Fprint(w, out)
	return err
}

// adoptCallerBrowser replaces the browser session name and list folder of the
// fixture's start with the caller's: another session may have started it.
func adoptCallerBrowser(info *output.Output) error {
	name, dir, err := browsersession.Current(info.Worktree)
	if err != nil {
		return err
	}
	if info.Worktree != "" {
		info.BrowserSession = name
	}
	info.Env = append(slices.DeleteFunc(info.Env, func(kv string) bool {
		return strings.HasPrefix(kv, browsersession.DirEnv+"=")
	}), browsersession.DirEnv+"="+dir)
	return nil
}
