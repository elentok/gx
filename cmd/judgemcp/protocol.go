package judgemcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/elentok/gx/apiclient"
)

// The protocol is written by hand: the few methods a Judge's harness calls do
// not need an MCP library.

const (
	protocolVersion = "2025-06-18"
	serverName      = "gx_judge"
	// readyTool is called by the Claude launch's prompt hook, never by the model,
	// so tools/list leaves it out.
	readyTool = "gx_ready"

	codeMethodNotFound = -32601
	codeInternal       = -32603
)

// session is the one stdio connection of a Judge. The judge and the follow-up
// come from the flags, so no tool argument can name another.
type session struct {
	judges          *apiclient.Judges
	judge, followUp string
	// listed is set once a tools/list was answered with tools.
	listed bool
}

type message struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// serve answers the newline-delimited messages of in until it ends.
func (s *session) serve(ctx context.Context, in io.Reader, out io.Writer) error {
	// Not a Scanner: a submit is one line of any length.
	lines := bufio.NewReader(in)
	replies := json.NewEncoder(out)
	for {
		line, readErr := lines.ReadBytes('\n')
		var m message
		if json.Unmarshal(line, &m) == nil && len(m.ID) > 0 {
			res := response{JSONRPC: "2.0", ID: m.ID}
			res.Result, res.Error = s.handle(ctx, m)
			if err := replies.Encode(res); err != nil {
				return err
			}
		}
		if errors.Is(readErr, io.EOF) {
			return nil
		}
		if readErr != nil {
			return readErr
		}
	}
}

func (s *session) handle(ctx context.Context, m message) (any, *rpcError) {
	switch m.Method {
	case "initialize":
		return initialize(m.Params), nil
	case "ping":
		return struct{}{}, nil
	case "tools/list":
		tools, err := s.list(ctx)
		if err != nil {
			return nil, &rpcError{Code: codeInternal, Message: err.Error()}
		}
		return map[string]any{"tools": tools}, nil
	case "tools/call":
		return s.call(ctx, m.Params), nil
	}
	return nil, &rpcError{Code: codeMethodNotFound, Message: "method not found: " + m.Method}
}

func initialize(params json.RawMessage) any {
	var p struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	// Params that do not decode get the default version.
	if json.Unmarshal(params, &p) != nil || p.ProtocolVersion == "" {
		p.ProtocolVersion = protocolVersion
	}
	return map[string]any{
		"protocolVersion": p.ProtocolVersion,
		"capabilities":    map[string]any{"tools": map[string]any{}},
		"serverInfo":      map[string]any{"name": serverName, "version": "1"},
	}
}

type listedTool struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	InputSchema any    `json:"inputSchema"`
	Annotations object `json:"annotations,omitempty"`
}

// list is the tools the server gives this Judge, with the schemas held here.
func (s *session) list(ctx context.Context) ([]listedTool, error) {
	res, err := s.judges.Tools(ctx, s.judge)
	if err != nil {
		return nil, unanswered(err)
	}
	if res.Refused {
		return nil, errors.New(res.Message)
	}
	out := []listedTool{}
	for _, name := range res.Tools {
		t, ok := tools[name]
		if !ok {
			return nil, fmt.Errorf("no schema for the tool %q", name)
		}
		listed := listedTool{Name: name, Description: t.description, InputSchema: t.schema}
		if t.readOnly {
			listed.Annotations = object{"readOnlyHint": true}
		}
		out = append(out, listed)
	}
	s.listed = s.listed || len(out) > 0
	return out, nil
}

func (s *session) call(ctx context.Context, params json.RawMessage) toolResult {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return failed("bad tool call: " + err.Error())
	}
	if p.Name == readyTool {
		return s.ready(ctx)
	}
	t, ok := tools[p.Name]
	if !ok {
		return failed(fmt.Sprintf("unknown tool %q", p.Name))
	}
	return t.call(ctx, s, p.Arguments)
}

func (s *session) ready(ctx context.Context) toolResult {
	if !s.listed {
		return failed("the gx tools are not listed yet")
	}
	res, err := s.judges.Ready(ctx, s.judge)
	return answered(res, err, toolResult{Content: []content{}})
}

type toolResult struct {
	Content []content `json:"content"`
	IsError bool      `json:"isError"`
}

type content struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

func said(text string) toolResult {
	return toolResult{Content: []content{{Type: "text", Text: text}}}
}

func failed(text string) toolResult {
	res := said(text)
	res.IsError = true
	return res
}

// answered is the result of a server call: ok, unless the call failed or the
// server refused it.
func answered(res interface{ Refusal() (bool, string, string) }, err error, ok toolResult) toolResult {
	if err != nil {
		return failed(unanswered(err).Error())
	}
	if refused, _, message := res.Refusal(); refused {
		return failed(message)
	}
	return ok
}

func unanswered(err error) error {
	return fmt.Errorf("the gx server did not answer: %w", err)
}
