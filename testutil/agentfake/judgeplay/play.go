// Package judgeplay plays a Judge without a model: it drives the launch's MCP
// server through a scripted turn and records every call. It must not import
// agentfake, whose WorkerConfig imports it.
package judgeplay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
)

// Config scripts the Judges of one worker config.
type Config struct {
	// Scripts maps a judge address, or its follow-up's, to what that Judge does.
	Scripts map[string]Script `json:"scripts"`
}

// Script is one Judge's turn.
type Script struct {
	// Results are submit_result arguments, sent in order until one is accepted.
	Results []json.RawMessage `json:"results,omitempty"`
	// Record is the absolute path every Event is appended to, one per line.
	Record string `json:"record"`
}

// EventEnd names the last line of a play's record.
const EventEnd = "end"

// Event is one recorded call. Name is the method, or the tool's name.
type Event struct {
	Name    string          `json:"name"`
	Args    json.RawMessage `json:"args,omitempty"`
	Reply   string          `json:"reply,omitempty"`
	IsError bool            `json:"is_error,omitempty"`
}

// Play is one Judge's connection to its gx tools.
type Play struct {
	client *client
	script Script
	record *os.File
}

// Start finds the script of the Judge server serves, then connects and lists
// its tools. The caller must Close a started play.
func Start(ctx context.Context, cfg Config, server Server) (*Play, error) {
	script, err := cfg.script(server.Args)
	if err != nil {
		return nil, err
	}
	record, err := os.OpenFile(script.Record, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	c, err := dial(ctx, server)
	if err != nil {
		_ = record.Close()
		return nil, err
	}
	p := &Play{client: c, script: script, record: record}
	for _, method := range []string{"initialize", "tools/list"} {
		reply, err := c.request(method, struct{}{})
		if err == nil {
			err = p.write(Event{Name: method, Reply: string(reply)})
		}
		if err != nil {
			return nil, errors.Join(err, p.Close())
		}
	}
	return p, nil
}

func (c Config) script(args []string) (Script, error) {
	for _, flag := range []string{"--judge", "--follow-up"} {
		if i := slices.Index(args, flag); i >= 0 && i+1 < len(args) {
			if s, ok := c.Scripts[args[i+1]]; ok {
				return s, nil
			}
		}
	}
	return Script{}, fmt.Errorf("judgeplay: no script for %q", args)
}

// Ready reports the tools as usable, as Claude's prompt hook does. An error
// means the turn must end with no work.
func (p *Play) Ready() error {
	res, err := p.call("gx_ready", json.RawMessage(`{}`))
	if err == nil && res.IsError {
		err = fmt.Errorf("gx_ready: %s", res.Reply)
	}
	return err
}

// Work reads every part of the assignment, then submits the scripted results
// until one is accepted.
func (p *Play) Work() error {
	for part, parts := 1, 1; part <= parts; part++ {
		res, err := p.call("read_assignment", json.RawMessage(fmt.Sprintf(`{"part":%d}`, part)))
		if err != nil {
			return err
		}
		if res.IsError {
			return fmt.Errorf("read_assignment: %s", res.Reply)
		}
		if part == 1 {
			heading, _, _ := strings.Cut(res.Reply, "\n")
			var first int
			if _, err := fmt.Sscanf(heading, "# Assignment, part %d of %d", &first, &parts); err != nil {
				return fmt.Errorf("read_assignment: heading %q: %w", heading, err)
			}
		}
	}
	for _, result := range p.script.Results {
		res, err := p.call("submit_result", result)
		if err != nil || !res.IsError {
			return err
		}
	}
	return nil
}

// Close records the end of the play and stops the server.
func (p *Play) Close() error {
	return errors.Join(p.client.close(), p.write(Event{Name: EventEnd}), p.record.Close())
}

func (p *Play) call(tool string, args json.RawMessage) (Event, error) {
	raw, err := p.client.request("tools/call", map[string]any{"name": tool, "arguments": args})
	if err != nil {
		return Event{}, err
	}
	var res struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return Event{}, fmt.Errorf("%s: %w", tool, err)
	}
	e := Event{Name: tool, Args: args, IsError: res.IsError}
	for _, c := range res.Content {
		e.Reply += c.Text
	}
	return e, p.write(e)
}

func (p *Play) write(e Event) error {
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	_, err = p.record.Write(append(line, '\n'))
	return err
}
