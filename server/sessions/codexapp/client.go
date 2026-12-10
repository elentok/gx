// Package codexapp observes and interrupts turns in a chat's private Codex App Server.
package codexapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/websocket"
)

const requestTimeout = 5 * time.Second

// ErrStaleTurn means App Server refused to interrupt the selected turn.
var ErrStaleTurn = errors.New("the Codex turn has ended or changed")

type message struct {
	ID     json.RawMessage `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (r *rpcError) Error() string { return fmt.Sprintf("Codex App Server (%d): %s", r.Code, r.Message) }

type client struct {
	conn *websocket.Conn
	next int
}

func withClient(ctx context.Context, socket string, run func(*client) error) error {
	conn, err := (&net.Dialer{Timeout: requestTimeout}).DialContext(ctx, "unix", socket)
	if err != nil {
		return err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	if err := conn.SetDeadline(time.Now().Add(requestTimeout)); err != nil {
		return err
	}
	cfg, err := websocket.NewConfig("ws://localhost/", "http://localhost")
	if err != nil {
		return err
	}
	ws, err := websocket.NewClient(cfg, conn)
	if err != nil {
		return err
	}
	c := &client{conn: ws}
	params := map[string]any{"clientInfo": map[string]string{"name": "gx", "version": "1"}}
	if err := c.call("initialize", params, nil, nil); err != nil {
		return err
	}
	if err := websocket.JSON.Send(ws, message{Method: "initialized"}); err != nil {
		return err
	}
	return run(c)
}

func (c *client) call(method string, params any, result any, observe func(message)) error {
	body, err := json.Marshal(params)
	if err != nil {
		return err
	}
	c.next++
	id := strconv.AppendInt(nil, int64(c.next), 10)
	if err := websocket.JSON.Send(c.conn, message{ID: id, Method: method, Params: body}); err != nil {
		return err
	}
	for {
		msg, err := c.receive()
		if err != nil {
			return err
		}
		if msg.Method != "" || !bytes.Equal(msg.ID, id) {
			if observe != nil {
				observe(msg)
			}
			continue
		}
		if msg.Error != nil {
			return msg.Error
		}
		if result != nil {
			return json.Unmarshal(msg.Result, result)
		}
		return nil
	}
}

func (c *client) receive() (message, error) {
	var msg message
	err := websocket.JSON.Receive(c.conn, &msg)
	return msg, err
}

type turn struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

// Reconnect watches a thread until stopped. SessionStart can report the ID
// before the rollout exists, so opening its subscription may need a retry.
func Reconnect(ctx context.Context, socket, threadID string, changed func(string), disconnected func(error)) {
	for ctx.Err() == nil {
		err := Watch(ctx, socket, threadID, changed)
		if ctx.Err() != nil {
			return
		}
		changed("")
		disconnected(err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

// Watch subscribes to the known thread, reports its active turn (an empty
// string means idle), and keeps reading until the socket or context closes.
func Watch(ctx context.Context, socket, threadID string, changed func(string)) error {
	return withClient(ctx, socket, func(c *client) error {
		var resumed struct {
			Thread struct {
				ID string `json:"id"`
			} `json:"thread"`
		}
		var latest struct {
			Data []turn `json:"data"`
		}
		active, started := "", false
		completed := make(map[string]bool)
		ready := false
		observe := func(msg message) {
			if msg.Method != "turn/started" && msg.Method != "turn/completed" {
				return
			}
			var event struct {
				ThreadID string `json:"threadId"`
				Turn     turn   `json:"turn"`
			}
			if json.Unmarshal(msg.Params, &event) != nil || event.ThreadID != threadID || event.Turn.ID == "" {
				return
			}
			if msg.Method == "turn/started" {
				active, started = event.Turn.ID, true
			} else if active == event.Turn.ID {
				active = ""
			}
			if !ready && msg.Method == "turn/completed" {
				completed[event.Turn.ID] = true
			}
			if ready {
				changed(active)
			}
		}
		params := map[string]any{"threadId": threadID, "excludeTurns": true}
		if err := c.call("thread/resume", params, &resumed, observe); err != nil {
			return err
		}
		if resumed.Thread.ID != threadID {
			return errors.New("Codex App Server returned a different thread")
		}
		params = map[string]any{"threadId": threadID, "limit": 1, "itemsView": "notLoaded"}
		if err := c.call("thread/turns/list", params, &latest, observe); err != nil {
			return err
		}
		if !started {
			if len(latest.Data) > 0 && latest.Data[0].Status == "inProgress" && !completed[latest.Data[0].ID] {
				active = latest.Data[0].ID
			}
		}
		ready = true
		changed(active)
		if err := c.conn.SetDeadline(time.Time{}); err != nil {
			return err
		}
		for {
			msg, err := c.receive()
			if err != nil {
				return err
			}
			observe(msg)
		}
	})
}

// Interrupt asks App Server to stop exactly the turn gx observed.
func Interrupt(ctx context.Context, socket, threadID, turnID string) error {
	if threadID == "" || turnID == "" {
		return ErrStaleTurn
	}
	err := withClient(ctx, socket, func(c *client) error {
		return c.call("turn/interrupt", map[string]string{"threadId": threadID, "turnId": turnID}, nil, nil)
	})
	var rpc *rpcError
	if errors.As(err, &rpc) && (rpc.Message == "no active turn to interrupt" || strings.HasPrefix(rpc.Message, "expected active turn id ")) {
		return ErrStaleTurn
	}
	return err
}
