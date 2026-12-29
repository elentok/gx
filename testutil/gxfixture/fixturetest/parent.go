package fixturetest

import (
	"bufio"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
)

// launchUnderShell starts a fixture as the child of a shell, for a test that
// kills the fixture's parent. Unlike launchProc it waits for no output line, so
// the parent can die while the fixture is still starting.
func launchUnderShell(env []string, args ...string) (parent *exec.Cmd, fixture int, err error) {
	parent = exec.Command("sh", append([]string{"-c", `"$@" >/dev/null 2>&1 & echo $!; wait`, "sh", FixtureBin}, args...)...)
	parent.Env = env
	out, err := parent.StdoutPipe()
	if err != nil {
		return nil, 0, err
	}
	if err := parent.Start(); err != nil {
		return nil, 0, err
	}
	line, err := bufio.NewReader(out).ReadString('\n')
	if err == nil {
		fixture, err = strconv.Atoi(strings.TrimSpace(line))
	}
	if err != nil {
		_ = parent.Process.Kill()
		_ = parent.Wait()
		return nil, 0, err
	}
	return parent, fixture, nil
}

// runStop runs `stop` for the fixture with pid and returns what it printed.
func runStop(env []string, pid int) (string, error) {
	cmd := exec.Command(FixtureBin, "stop", strconv.Itoa(pid))
	// A test run inside Codex inherits the variable, and `stop` refuses it.
	cmd.Env = append(slices.Clone(env), "CODEX_SANDBOX=")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// processesUnder lists the pids of the processes that name a path under root.
func processesUnder(root string) string {
	cmd := exec.Command("pgrep", "-f", root+"/")
	cmd.Env = []string{}
	out, _ := cmd.Output() // exit 1: none
	return strings.TrimSpace(string(out))
}

// runWithBrokenOutput runs a fixture to its end with stdout and stderr on a pipe
// nobody reads. The state is nil when the fixture did not start.
func runWithBrokenOutput(env []string, args ...string) (*os.ProcessState, error) {
	read, write, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	_ = read.Close()
	defer write.Close()
	cmd := exec.Command(FixtureBin, args...)
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = write, write
	err = cmd.Run()
	return cmd.ProcessState, err
}
