package mockcapture

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/server/procgroup"
)

// fixtureStopGrace is how long a fixture has to remove its files after SIGTERM.
const fixtureStopGrace = 30 * time.Second

// Fixture is a running project fixture, as much of its JSON line as save needs.
type Fixture struct {
	WebURL     string            `json:"web_url"`
	CookieName string            `json:"cookie_name"`
	Cookie     string            `json:"cookie"`
	Pages      map[string]string `json:"pages"`
	// Stop ends the fixture and returns once it is gone.
	Stop func() error `json:"-"`
}

// FixtureStarter starts a fresh fixture of scenario from the worktree that
// holds dir.
type FixtureStarter func(ctx context.Context, dir string, env []string, scenario string) (Fixture, error)

// StartGxFixture runs the worktree's own testutil/gxfixture. It waits while
// another run holds the stable root, which the fixture says on stderr.
func StartGxFixture(ctx context.Context, dir string, env []string, scenario string) (Fixture, error) {
	var fixture Fixture
	root, err := git.Toplevel(dir)
	if err != nil {
		return fixture, err
	}
	path, err := lookTool(envOrOwn(env), "go")
	if err != nil {
		return fixture, err
	}
	// Our own pipe, not StdoutPipe: stop reads it to the end before Wait.
	out, in, err := os.Pipe()
	if err != nil {
		return fixture, err
	}
	cmd := exec.Command(path, "run", "./testutil/gxfixture", "--stable-root", scenario)
	stderr := &tail{}
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = root, envOrOwn(env), in, io.MultiWriter(os.Stderr, stderr)
	// A process the fixture leaves behind may hold stderr, and must not hold Wait.
	cmd.WaitDelay = time.Second
	procgroup.Configure(cmd)
	err = cmd.Start()
	_ = in.Close() // the child has its own copy
	if err != nil {
		_ = out.Close()
		return fixture, err
	}
	reader := bufio.NewReader(out)
	// The fixture holds stdout after `go run` dies, so its end of file says that
	// the fixture is gone, with its root removed.
	stop := func() error {
		defer out.Close()
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
		kill := time.AfterFunc(fixtureStopGrace, func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) })
		_, err := io.Copy(io.Discard, reader)
		if !kill.Stop() {
			err = errors.Join(err, fmt.Errorf("the fixture did not stop in %s and was killed", fixtureStopGrace))
		}
		_ = cmd.Wait() // the signal is its exit status
		return err
	}

	interrupted := context.AfterFunc(ctx, func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) })
	line, err := reader.ReadBytes('\n')
	interrupted()
	if err == nil {
		err = json.Unmarshal(line, &fixture)
	}
	if err != nil {
		stopErr := stop() // Wait, inside it, ends the writes to stderr
		if last := stderr.lastMessage(); last != "" && errors.Is(err, io.EOF) {
			err = errors.New(last)
		}
		return fixture, errors.Join(fmt.Errorf("gxfixture %s did not start: %w", scenario, err), ctx.Err(), stopErr)
	}
	fixture.Stop = stop
	return fixture, nil
}

// tailSize is how much of the fixture's stderr is kept to name a failed start.
const tailSize = 4096

// tail keeps the end of what is written to it.
type tail struct{ kept []byte }

func (t *tail) Write(p []byte) (int, error) {
	t.kept = append(t.kept, p...)
	if over := len(t.kept) - tailSize; over > 0 {
		t.kept = t.kept[over:]
	}
	return len(p), nil
}

// lastMessage is the last line written, past the "exit status" line that
// `go run` adds after the fixture's own.
func (t *tail) lastMessage() string {
	lines := strings.Split(string(t.kept), "\n")
	for _, line := range slices.Backward(lines) {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "exit status ") {
			return line
		}
	}
	return ""
}
