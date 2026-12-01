package judgeplay

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"
)

// requestTimeout bounds one request, so a hung MCP server cannot hang a test. It
// is not a limit on the whole play, which a script's hold can stretch.
const requestTimeout = time.Minute

// Server is the stdio MCP server a Judge's launch names. Env entries are added
// to the fake's own environment.
type Server struct {
	Command string
	Args    []string
	Env     []string
}

// client speaks newline-delimited JSON-RPC to one MCP server process.
type client struct {
	cancel context.CancelFunc
	cmd    *exec.Cmd
	in     io.WriteCloser
	out    *bufio.Reader
	// stderr is only read once the process has been waited for.
	stderr bytes.Buffer
	id     int
	closed bool
}

func dial(ctx context.Context, s Server) (*client, error) {
	ctx, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(ctx, s.Command, s.Args...)
	cmd.WaitDelay = time.Second
	cmd.Env = append(os.Environ(), s.Env...)
	c := &client{cancel: cancel, cmd: cmd}
	cmd.Stderr = &c.stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	c.in, c.out = in, bufio.NewReader(out)
	if err := c.cmd.Start(); err != nil {
		cancel()
		return nil, err
	}
	return c, nil
}

// request sends one request and returns the result of its reply.
func (c *client) request(method string, params any) (json.RawMessage, error) {
	c.id++
	// Cancelling kills the server, which ends a blocked read.
	defer time.AfterFunc(requestTimeout, c.cancel).Stop()
	req := map[string]any{"jsonrpc": "2.0", "id": c.id, "method": method, "params": params}
	if err := json.NewEncoder(c.in).Encode(req); err != nil {
		return nil, c.broken(method, err)
	}
	for {
		// Not a Scanner: a reply is one line of any length.
		line, err := c.out.ReadBytes('\n')
		if err != nil {
			return nil, c.broken(method, err)
		}
		var res struct {
			ID     int             `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(line, &res); err != nil {
			return nil, c.broken(method, err)
		}
		if res.ID != c.id {
			continue
		}
		if res.Error != nil {
			return nil, fmt.Errorf("%s: %s", method, res.Error.Message)
		}
		return res.Result, nil
	}
}

// broken ends the server and reports err with what it wrote to stderr.
func (c *client) broken(method string, err error) error {
	c.cancel()
	_ = c.close()
	return fmt.Errorf("%s: %w; server stderr: %s", method, err, c.stderr.String())
}

// close ends the server by closing its stdin.
func (c *client) close() error {
	if c.closed {
		return nil
	}
	c.closed = true
	defer c.cancel()
	_ = c.in.Close()
	return c.cmd.Wait()
}
