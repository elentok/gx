package spendspeed

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/migrations"
	"github.com/elentok/gx/spendcollect"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/transcript"
)

const fixturePkg = "github.com/elentok/gx/testutil/gxfixture"

// Fixture is a running spend-page fixture server on a seeded machine.
type Fixture struct {
	Gx       string
	StateDir string
	Env      []string // KEY=VALUE, the fixture's own HOME and XDG dirs included
	pid      string
	cmd      *exec.Cmd

	touched []string // files the last Poll appended to before its timer
	polls   int
}

// touchedPerKind is how many transcripts and how many rollouts a poll
// interval changes, a realistic "last 30 s".
const touchedPerKind = 3

// touch appends one response to a few transcripts and one request to a few
// rollouts, so the next timed pass has changed files to read.
func (f *Fixture) touch() error {
	f.polls++
	home := f.env("HOME")
	f.touched = nil
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for i := range touchedPerKind {
		session := fmt.Sprintf("sd%05d", i)
		line := fmt.Sprintf(`{"type":"assistant","timestamp":%q,"requestId":"req_poll%d_%d","message":{"id":"msg_poll%d_%d","model":"claude-sonnet-4-5","usage":{"input_tokens":1500,"output_tokens":50}}}`+"\n",
			now, f.polls, i, f.polls, i)
		path := transcript.PathIn(home, "/work/"+session, session)
		if err := appendTo(path, line); err != nil {
			return err
		}
		f.touched = append(f.touched, path)
	}
	rollouts, err := filepath.Glob(filepath.Join(home, ".codex", "sessions", "*", "*", "*", "rollout-*.jsonl"))
	if err != nil {
		return err
	}
	for i, path := range rollouts[:min(touchedPerKind, len(rollouts))] {
		// Totals only grow, so each poll adds past the largest earlier one.
		total := int64(1_000_000_000 * f.polls)
		line := fmt.Sprintf(`{"timestamp":%q,"type":"event_msg","payload":{"type":"token_count","info":{`+
			`"total_token_usage":{"input_tokens":%d,"cached_input_tokens":0,"cache_write_input_tokens":0,"output_tokens":50,"total_tokens":%d},`+
			`"last_token_usage":{"input_tokens":1500,"cached_input_tokens":0,"cache_write_input_tokens":0,"output_tokens":50,"total_tokens":1550}}}}`+"\n",
			now, total-50, total+int64(i))
		if err := appendTo(path, line); err != nil {
			return err
		}
		f.touched = append(f.touched, path)
	}
	return nil
}

func appendTo(path, line string) error {
	fh, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = fh.WriteString(line)
	return errors.Join(err, fh.Close())
}

// Start runs the fixture with the given shape and reads its env. It never
// touches the user's own server.
func Start(ctx context.Context, shape string) (*Fixture, error) {
	cmd := exec.CommandContext(ctx, "go", "run", fixturePkg, "--env", "spend-page", "--shape", shape)
	var errOut bytes.Buffer
	cmd.Stderr = &errOut
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	// The fixture keeps running after it prints its env, so read until the
	// last variable and leave the process up.
	f := &Fixture{cmd: cmd}
	vars := map[string]string{}
	sc := bufio.NewScanner(pipe)
	for sc.Scan() {
		rest, ok := strings.CutPrefix(sc.Text(), "export ")
		if !ok {
			continue
		}
		k, v, _ := strings.Cut(rest, "=")
		v = strings.ReplaceAll(strings.Trim(v, "'"), `'\''`, "'")
		vars[k] = v
		if !strings.HasPrefix(k, "GXF_") {
			f.Env = append(f.Env, k+"="+v)
		}
		if k == "GXF_REPO" {
			break
		}
	}
	if err := sc.Err(); err != nil {
		cmd.Process.Kill()
		return nil, err
	}
	go io.Copy(io.Discard, pipe)
	f.Gx, f.StateDir, f.pid = vars["GXF_GX"], vars["GXF_STATE_DIR"], vars["GXF_PID"]
	if f.Gx == "" || f.StateDir == "" || f.pid == "" {
		cmd.Process.Kill()
		return nil, fmt.Errorf("fixture output lacks GXF_GX, GXF_STATE_DIR or GXF_PID:\n%s", errOut.String())
	}
	return f, nil
}

// Stop signals the fixture and waits for its process to end. The signal goes to
// the fixture's own pid, as `go run` does not pass it on, and `gxfixture stop`
// is refused in the Codex sandbox.
func (f *Fixture) Stop() error {
	pid, err := strconv.Atoi(f.pid)
	if err != nil {
		return fmt.Errorf("fixture pid: %w", err)
	}
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil && !errors.Is(err, syscall.ESRCH) {
		return fmt.Errorf("signal fixture %d: %w", pid, err)
	}
	return f.cmd.Wait()
}

func (f *Fixture) env(key string) string {
	for _, kv := range f.Env {
		if v, ok := strings.CutPrefix(kv, key+"="); ok {
			return v
		}
	}
	return ""
}

// Read times one run of the gx CLI against the fixture server.
func (f *Fixture) Read(args ...string) func() (time.Duration, error) {
	return func() (time.Duration, error) {
		cmd := exec.Command(f.Gx, args...)
		cmd.Env = append(os.Environ(), f.Env...)
		start := time.Now()
		if out, err := cmd.CombinedOutput(); err != nil {
			return 0, fmt.Errorf("%v: %w\n%s", args, err, out)
		}
		return time.Since(start), nil
	}
}

// Poll times one full poll pass in process: the Claude collection (every
// transcript's file stat, the changed ones read) and the Codex fill. It is
// what the server's token poll does each tick.
func (f *Fixture) Poll() func() (time.Duration, error) {
	return func() (time.Duration, error) {
		store := filepath.Join(f.env("XDG_DATA_HOME"), "gx", "tickets")
		roots, err := tickets.ProjectDirs(store)
		if err != nil {
			return 0, err
		}
		st, err := spendstore.Open(filepath.Join(f.StateDir, spendstore.FileName))
		if err != nil {
			return 0, err
		}
		defer st.Close()
		if err := f.touch(); err != nil {
			return 0, err
		}
		start := time.Now()
		_, err = migrations.CollectClaude(migrations.ClaudeCollect{
			Dirs: config.DirsFrom(f.Env), Roots: roots, StateDir: f.StateDir, Now: time.Now(), Interval: 5 * time.Second,
		})
		if err != nil {
			return 0, err
		}
		if err := spendcollect.FillCodex(filepath.Join(f.env("HOME"), ".codex"), st, time.Local, nil, spendcollect.ProjectEvidence{}); err != nil {
			return 0, err
		}
		return time.Since(start), nil
	}
}

// Measures are the three timed operations on the fixture.
func (f *Fixture) Measures() []Measure {
	return []Measure{
		{Name: "gx server stats spend --json", Limit: ReadLimit, Run: f.Read("server", "stats", "spend", "--json")},
		{Name: "gx server stats --json --range 90", Limit: ReadLimit, Run: f.Read("server", "stats", "--json", "--range", "90")},
		{Name: "poll pass (Claude + Codex)", Limit: PollLimit, Run: f.Poll()},
	}
}
