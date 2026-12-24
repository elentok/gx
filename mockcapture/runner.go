// Package mockcapture saves, reads and screenshots stored mocks through playwright-cli.
package mockcapture

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/elentok/gx/brief/pathenv"
)

// Runner runs one playwright-cli command in dir.
type Runner func(dir string, args ...string) (stdout, stderr []byte, err error)

// lookTool finds name on env's PATH, not on this process's: exec.Command would
// resolve it on ours whatever cmd.Env says.
func lookTool(env []string, name string) (string, error) {
	path, err := pathenv.LookPath(env, name)
	if err != nil {
		return "", fmt.Errorf("%s not found on PATH: add a PATH row to agents.env, "+
			"or run `gx server install` from a shell that has %s: %w", name, name, err)
	}
	return path, nil
}

// envOrOwn is env, or this process's when env is nil.
func envOrOwn(env []string) []string {
	if env == nil {
		return os.Environ()
	}
	return env
}

// playwrightCLI runs playwright-cli in env; a nil env is this process's.
func playwrightCLI(env []string, dir string, args ...string) ([]byte, []byte, error) {
	env = envOrOwn(env)
	path, err := lookTool(env, "playwright-cli")
	if err != nil {
		return nil, nil, err
	}
	cmd := exec.Command(path, args...)
	cmd.Dir, cmd.Env = dir, env
	// The browser daemon may keep the output pipe open.
	cmd.WaitDelay = 5 * time.Second
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil
	}
	return out, stderr.Bytes(), err
}

// Browser is one open playwright-cli session.
type Browser struct {
	// Run is nil for the real playwright-cli.
	Run Runner
	// Env is the environment of the real playwright-cli.
	Env []string
	// Dir is the caller's folder: a session belongs to its directory.
	Dir string
	// Session is empty for the default session.
	Session string
}

// RunCodeFile is RunCode for code too long for the command line.
func (b Browser) RunCodeFile(code string, result any) error {
	file, err := tempFile("gx-mock-*.js", code)
	if err != nil {
		return err
	}
	defer os.Remove(file)
	return b.RunCode("--filename="+file, result)
}

// command runs one playwright-cli command, such as open or close, in the session.
func (b Browser) command(args ...string) error {
	stdout, stderr, err := b.run(args...)
	if err != nil {
		return fmt.Errorf("playwright-cli %s: %w: %s%s", args[0], err, stdout, stderr)
	}
	return nil
}

func (b Browser) run(args ...string) ([]byte, []byte, error) {
	if b.Session != "" {
		args = append([]string{"-s=" + b.Session}, args...)
	}
	if b.Run != nil {
		return b.Run(b.Dir, args...)
	}
	return playwrightCLI(b.Env, b.Dir, args...)
}

// RunCode runs code in the session and decodes what it returned into result.
func (b Browser) RunCode(code string, result any) error {
	stdout, stderr, runErr := b.run("--json", "run-code", code)
	if errors.Is(runErr, exec.ErrNotFound) {
		return runErr
	}

	var reply struct {
		IsError bool   `json:"isError"`
		Error   string `json:"error"`
		Result  string `json:"result"`
	}
	// A session that is not open answers in plain text, so decode before
	// looking at the exit status.
	decodeErr := json.Unmarshal(stdout, &reply)
	switch {
	case decodeErr == nil && reply.IsError:
		return fmt.Errorf("playwright-cli: %s", reply.Error)
	case decodeErr != nil || runErr != nil:
		printed := strings.TrimSpace(string(stdout) + "\n" + string(stderr))
		return fmt.Errorf("playwright-cli: %w: %s", errors.Join(runErr, decodeErr), printed)
	}
	if err := json.Unmarshal([]byte(reply.Result), result); err != nil {
		return fmt.Errorf("playwright-cli result: %w: %s", err, reply.Result)
	}
	return nil
}
