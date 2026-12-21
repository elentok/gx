package fixturectl

import (
	"errors"
	"fmt"
	"io"
	"os"
	"time"
)

// Env is the `env` subcommand: it prints the export lines of a running fixture
// and never starts one.
func Env(target string) error {
	worktree, roots, err := lookupScope()
	if err != nil {
		return err
	}
	return printEnv(os.Stdout, target, worktree, roots, openTimeout, func() { <-time.After(openPoll) })
}

// ParseEnvArgs reads what follows `env`: exactly one target.
func ParseEnvArgs(args []string) (string, error) {
	if len(args) != 1 {
		return "", errors.New("usage: gxfixture env <scenario|pid>")
	}
	return args[0], nil
}

func printEnv(w io.Writer, target, worktree string, roots []string, timeout time.Duration, pause func()) error {
	info, err := findFixture("env", target, worktree, roots, timeout, pause)
	if err != nil {
		return err
	}
	_, err = fmt.Fprint(w, info.ShellEnv())
	return err
}
