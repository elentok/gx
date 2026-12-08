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
)

// Runner runs one playwright-cli command in dir.
type Runner func(dir string, args ...string) (stdout, stderr []byte, err error)

func playwrightCLI(env []string, dir string, args ...string) ([]byte, []byte, error) {
	cmd := exec.Command("playwright-cli", args...)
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

// RunCode runs code in the session and decodes what it returned into result.
func (b Browser) RunCode(code string, result any) error {
	run := b.Run
	if run == nil {
		run = func(dir string, args ...string) ([]byte, []byte, error) {
			return playwrightCLI(b.Env, dir, args...)
		}
	}
	args := []string{"--json"}
	if b.Session != "" {
		args = append(args, "-s="+b.Session)
	}
	stdout, stderr, runErr := run(b.Dir, append(args, "run-code", code)...)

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
