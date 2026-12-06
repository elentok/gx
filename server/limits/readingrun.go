package limits

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"time"

	"github.com/elentok/gx/server/limits/spendlimit"
	"github.com/elentok/gx/server/procgroup"
	"github.com/elentok/gx/server/wire"
)

// A runner starts one provider program and takes one reading from what it
// prints, and stops it when ctx ends. env is the program's whole environment and
// lookPath finds the program. dir must not be a project checkout, so no project
// settings or trust dialog reaches the program.

// readingTimeout is how long one reading may run before it is stopped.
const readingTimeout = 30 * time.Second

const (
	// readingStopGrace is how long a stopped group has before SIGKILL.
	readingStopGrace = time.Second
	// readingOutputDelay is how long stdout stays open after claude exits, for
	// a process it left behind that still holds the pipe.
	readingOutputDelay = time.Second
)

// readingResult is one run of a provider program, before it is stored.
type readingResult struct {
	state  wire.UsageRefreshState
	report wire.LimitsReport // set when state is ok
	spend  *spendlimit.Limit // set by a gateway reading that printed a limit
	err    error             // set when state is failed
}

func failedReading(err error) readingResult {
	return readingResult{state: wire.UsageRefreshStateFailed, err: err}
}

func parsedReading(report wire.LimitsReport, err error) readingResult {
	if err != nil {
		return failedReading(err)
	}
	return readingResult{state: wire.UsageRefreshStateOK, report: report}
}

type programLookup func(file string) (string, error)

// readingCommand returns the command in its own process group, or false when
// lookPath finds no such program.
func readingCommand(lookPath programLookup, env []string, dir, program string, args ...string) (*exec.Cmd, bool) {
	path, err := lookPath(program)
	if err != nil {
		return nil, false
	}
	cmd := exec.Command(path, args...)
	cmd.Env, cmd.Dir = env, dir
	procgroup.Configure(cmd)
	return cmd, true
}

// runClaudeReading reads only stdout: claude exits 0 on every failure that
// returns, so the parser alone finds a failed reading.
func runClaudeReading(ctx context.Context, lookPath programLookup, env []string, dir string, timeout time.Duration) readingResult {
	cmd, found := readingCommand(lookPath, env, dir, "claude",
		"-p", "/usage", "--output-format", "stream-json", "--verbose", "--safe-mode",
		"--no-session-persistence", "--strict-mcp-config", "--tools", "")
	if !found {
		return readingResult{state: wire.UsageRefreshStateSkipped}
	}
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	cmd.WaitDelay = readingOutputDelay
	if err := cmd.Start(); err != nil {
		return failedReading(fmt.Errorf("start claude: %w", err))
	}

	exited := make(chan struct{})
	go func() {
		defer close(exited)
		_ = cmd.Wait()
	}()
	var stopped error
	select {
	case <-exited:
	case <-time.After(timeout):
		stopped = fmt.Errorf("claude: stopped after %s", timeout)
	case <-ctx.Done():
		stopped = fmt.Errorf("claude: %w", ctx.Err())
	}
	// Also after a normal exit, for what claude left running.
	procgroup.Stop(cmd.Process.Pid, readingStopGrace)
	<-exited

	if stopped != nil {
		return failedReading(stopped)
	}
	if claudeUsageReport(stdout.Bytes()) == nil {
		if text, found := claudeResultText(stdout.Bytes()); found {
			return gatewayReading(text, time.Now())
		}
	}
	return parsedReading(parseClaudeUsage(stdout.Bytes()))
}

// gatewayReading reads the Spend limit from the `result` text, the way a
// gateway machine reports usage. No limit line (a `Spend (UTC):` line) is an ok
// reading with no Spend limit.
func gatewayReading(text string, now time.Time) readingResult {
	l, err := spendlimit.Parse(text, now)
	if err != nil {
		return failedReading(fmt.Errorf("claude usage text: %w", err))
	}
	return readingResult{state: wire.UsageRefreshStateOK, spend: l}
}

// claudeResultText is the `result` string of the line whose type is result.
func claudeResultText(stream []byte) (string, bool) {
	for line := range bytes.SplitSeq(stream, []byte("\n")) {
		var msg struct {
			Type   string  `json:"type"`
			Result *string `json:"result"`
		}
		if json.Unmarshal(line, &msg) == nil && msg.Type == "result" && msg.Result != nil {
			return *msg.Result, true
		}
	}
	return "", false
}

// codexReadingRequests is the exchange with codex app-server. The reply with
// codexReadingID holds the rate limits.
const (
	codexReadingID       = 2
	codexReadingRequests = `{"id":1,"method":"initialize","params":{"clientInfo":{"name":"gx","version":"0"}}}
{"method":"initialized"}
{"id":2,"method":"account/rateLimits/read"}
`
)

// runCodexReading ends codex app-server as soon as it replies: the server would
// otherwise stay up.
func runCodexReading(ctx context.Context, lookPath programLookup, env []string, dir string, timeout time.Duration) readingResult {
	cmd, found := readingCommand(lookPath, env, dir, "codex", "app-server")
	if !found {
		return readingResult{state: wire.UsageRefreshStateSkipped}
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return failedReading(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return failedReading(err)
	}
	if err := cmd.Start(); err != nil {
		return failedReading(fmt.Errorf("start codex app-server: %w", err))
	}

	replies := make(chan []byte, 1)
	go func() { replies <- codexReadingReply(stdout) }()
	// A write fails only when codex is gone, which then shows as no reply.
	_, _ = io.WriteString(stdin, codexReadingRequests)

	var result readingResult
	select {
	case reply := <-replies:
		if reply == nil {
			result = failedReading(fmt.Errorf("codex app-server: no rate limit reply"))
		} else {
			result = parsedReading(parseCodexRateLimits(reply))
		}
	case <-time.After(timeout):
		result = failedReading(fmt.Errorf("codex app-server: stopped after %s", timeout))
	case <-ctx.Done():
		result = failedReading(fmt.Errorf("codex app-server: %w", ctx.Err()))
	}

	_ = stdin.Close()
	// Wait runs beside Stop: an unreaped child still counts as a group member.
	// It also closes stdout, which ends the reader.
	exited := make(chan struct{})
	go func() {
		defer close(exited)
		_ = cmd.Wait()
	}()
	procgroup.Stop(cmd.Process.Pid, readingStopGrace)
	<-exited
	return result
}

// codexReadingReply returns the reply line, or nil when stdout ends without one.
func codexReadingReply(stdout io.Reader) []byte {
	sc := bufio.NewScanner(stdout)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		var head struct {
			ID *int `json:"id"`
		}
		if json.Unmarshal(sc.Bytes(), &head) == nil && head.ID != nil && *head.ID == codexReadingID {
			return bytes.Clone(sc.Bytes())
		}
	}
	return nil
}
