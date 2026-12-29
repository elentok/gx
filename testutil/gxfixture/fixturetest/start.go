package fixturetest

import (
	"os/exec"
	"time"
)

// FixtureCommand runs the fixture binary for a verb that returns by itself. A
// detached fixture that kept a pipe of the caller fails Wait after a delay
// instead of hanging it.
func FixtureCommand(env []string, args ...string) *exec.Cmd {
	cmd := exec.Command(FixtureBin, args...)
	cmd.Env = env
	cmd.WaitDelay = 5 * time.Second
	return cmd
}

// ProgramCommand runs a program a test made: a helper process under a name of
// its own, which the owner rule of `start` reads.
func ProgramCommand(env []string, path string, args ...string) *exec.Cmd {
	cmd := exec.Command(path, args...)
	cmd.Env = env
	return cmd
}
