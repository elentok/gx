// Package judgeplay plays a Judge without a model: it drives the launch's MCP
// server through a scripted turn and records every call. It must not import
// agentfake, whose WorkerConfig imports it.
package judgeplay

import (
	"cmp"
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
	// Text plays every Judge no script names, from its assignment's text.
	Text *TextScripts `json:"text,omitempty"`
}

// Script is one Judge's turn.
type Script struct {
	// Behaviour ends the turn before the Judge is ready; empty plays the script.
	Behaviour string `json:"behaviour,omitempty"`
	// Before are calls made before the assignment is read.
	Before []Call `json:"before,omitempty"`
	// Hold makes the play wait on the worker config's hold file before it submits.
	Hold bool `json:"hold,omitempty"`
	// Results are submit_result arguments, sent in order until one is accepted.
	// None ends the turn with no submit.
	Results []json.RawMessage `json:"results,omitempty"`
	// Record is the absolute path every Event is appended to, one per line.
	Record string `json:"record"`
	// Text takes Results from the assignment's directive (see Decide).
	Text bool `json:"text,omitempty"`
	// RefuseFirst puts a submit gx refuses before the text's result.
	RefuseFirst bool `json:"refuse_first,omitempty"`
}

// Call is one scripted tool call.
type Call struct {
	Tool string          `json:"tool"`
	Args json.RawMessage `json:"args"`
}

const (
	// BehaviourExit makes the agent exit before its first model request.
	BehaviourExit = "exit"
	// BehaviourNeverReady ends the turn with no gx_ready, as a blocked prompt does.
	BehaviourNeverReady = "never-ready"
)

const (
	// EventHold marks a play that started to wait on its hold.
	EventHold = "hold"
	// EventEnd names the last line of a play's record.
	EventEnd = "end"
)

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
// its tools. The caller must Close a started play. A failed start writes its
// error on the record's end line, if the record is known and opens.
func Start(ctx context.Context, cfg Config, server Server) (*Play, error) {
	script, err := cfg.script(server.Args)
	if script.Record == "" {
		return nil, cmp.Or(err, fmt.Errorf("judgeplay: the script of %v has no record", server.Args))
	}
	record, openErr := os.OpenFile(script.Record, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if openErr != nil {
		return nil, cmp.Or(err, openErr)
	}
	p := &Play{script: script, record: record}
	if err == nil {
		err = p.connect(ctx, server)
	}
	if err != nil {
		return nil, errors.Join(err, p.end(Event{Name: EventEnd, Reply: err.Error(), IsError: true}))
	}
	return p, nil
}

func (p *Play) connect(ctx context.Context, server Server) error {
	c, err := dial(ctx, server)
	if err != nil {
		return err
	}
	p.client = c
	for _, method := range []string{"initialize", "tools/list"} {
		reply, err := c.request(method, struct{}{})
		if err == nil {
			err = p.write(Event{Name: method, Reply: string(reply)})
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// script is the Script of the Judge args name. A failing script keeps its Record
// when that is known.
func (c Config) script(args []string) (Script, error) {
	for _, flag := range []string{"--judge", "--follow-up"} {
		if i := slices.Index(args, flag); i >= 0 && i+1 < len(args) {
			if s, ok := c.Scripts[args[i+1]]; ok {
				if !slices.Contains([]string{"", BehaviourExit, BehaviourNeverReady}, s.Behaviour) {
					return s, fmt.Errorf("judgeplay: unknown behaviour %q", s.Behaviour)
				}
				return s, nil
			}
		}
	}
	if c.Text != nil {
		return c.Text.textScript(args)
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

// Behaviour is the script's Behaviour. A play that has one must not get Ready or
// Work.
func (p *Play) Behaviour() string { return p.script.Behaviour }

// Work makes the Before calls, reads every part of the assignment, calls hold if
// the script holds, then submits the scripted results until one is accepted.
func (p *Play) Work(hold func()) error {
	// A refused look is only recorded: the script goes on.
	for _, c := range p.script.Before {
		if _, err := p.call(c.Tool, c.Args); err != nil {
			return err
		}
	}
	var assignment strings.Builder
	for part, parts := 1, 1; part <= parts; part++ {
		res, err := p.call("read_assignment", json.RawMessage(fmt.Sprintf(`{"part":%d}`, part)))
		if err != nil {
			return err
		}
		if res.IsError {
			return fmt.Errorf("read_assignment: %s", res.Reply)
		}
		assignment.WriteString(res.Reply)
		assignment.WriteByte('\n')
		if part == 1 {
			heading, _, _ := strings.Cut(res.Reply, "\n")
			var first int
			if _, err := fmt.Sscanf(heading, "# Assignment, part %d of %d", &first, &parts); err != nil {
				return fmt.Errorf("read_assignment: heading %q: %w", heading, err)
			}
		}
	}
	if p.script.Text {
		results, err := Decide(assignment.String(), p.script.RefuseFirst)
		if err != nil {
			return err
		}
		p.script.Results = results
	}
	if p.script.Hold {
		if err := p.write(Event{Name: EventHold}); err != nil {
			return err
		}
		hold()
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
func (p *Play) Close() error { return p.end(Event{Name: EventEnd}) }

// end stops the server, if one started, and closes the record with e.
func (p *Play) end(e Event) error {
	var closeErr error
	if p.client != nil {
		closeErr = p.client.close()
	}
	return errors.Join(closeErr, p.write(e), p.record.Close())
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
