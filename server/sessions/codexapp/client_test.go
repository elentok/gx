package codexapp

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/testutil"
	"golang.org/x/net/websocket"
)

func TestWatchReconcilesInitialTurnAndEndsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	observed := make(chan string, 8)
	sock := serveApp(t, func(c *websocket.Conn, req message) bool {
		switch req.Method {
		case "thread/resume":
			var params struct {
				ThreadID     string `json:"threadId"`
				ExcludeTurns bool   `json:"excludeTurns"`
			}
			if err := json.Unmarshal(req.Params, &params); err != nil || params.ThreadID != "chat" || !params.ExcludeTurns {
				t.Errorf("resume params %s: %v", req.Params, err)
			}
			reply(t, c, req.ID, `{"thread":{"id":"chat"}}`)
		case "thread/turns/list":
			// Completion is already in the socket before the snapshot arrives.
			send(t, c, "turn/completed", `{"threadId":"chat","turn":{"id":"old"}}`)
			reply(t, c, req.ID, `{"data":[{"id":"old","status":"inProgress"}]}`)
			send(t, c, "turn/started", `{"threadId":"other","turn":{"id":"unrelated"}}`)
			if err := websocket.JSON.Send(c, message{ID: json.RawMessage(`"request"`),
				Method: "item/tool/requestUserInput", Params: json.RawMessage(`{"threadId":"chat"}`)}); err != nil {
				t.Errorf("send server request: %v", err)
			}
			send(t, c, "turn/started", `{"threadId":"chat","turn":{"id":"new"}}`)
			send(t, c, "turn/completed", `{"threadId":"chat","turn":{"id":"old"}}`)
			send(t, c, "turn/completed", `{"threadId":"chat","turn":{"id":"new","status":"interrupted"}}`)
		default:
			return false
		}
		return true
	})
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = Watch(ctx, sock, "chat", func(id string) {
			select {
			case observed <- id:
			case <-ctx.Done():
			}
		})
	}()
	for _, want := range []string{"", "new", "new", ""} {
		select {
		case got := <-observed:
			if got != want {
				t.Fatalf("active turn %q, want %q", got, want)
			}
		case <-done:
			t.Fatalf("watch closed before turn %q", want)
		case <-time.After(time.Second):
			t.Fatalf("watch did not report turn %q", want)
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("context cancellation did not close the watch")
	}
}

func TestInterruptSendsPinnedThreadAndTurn(t *testing.T) {
	sock := serveApp(t, func(c *websocket.Conn, req message) bool {
		if req.Method != "turn/interrupt" {
			return false
		}
		var target map[string]string
		if err := json.Unmarshal(req.Params, &target); err != nil ||
			target["threadId"] != "chat" || target["turnId"] != "turn-1" {
			t.Errorf("wrong target %s: %v", req.Params, err)
		}
		if err := websocket.JSON.Send(c, message{ID: req.ID,
			Error: &rpcError{Code: -32600, Message: "expected active turn id turn-1 but found turn-2"}}); err != nil {
			t.Errorf("send interrupt refusal: %v", err)
		}
		return true
	})
	if err := Interrupt(t.Context(), sock, "chat", "turn-1"); !errors.Is(err, ErrStaleTurn) {
		t.Fatalf("interrupt = %v, want ErrStaleTurn", err)
	}
}

func serveApp(t *testing.T, handle func(*websocket.Conn, message) bool) string {
	t.Helper()
	path := filepath.Join(testutil.ShortDir(t), "app.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: websocket.Handler(func(c *websocket.Conn) {
		for {
			var req message
			if err := websocket.JSON.Receive(c, &req); err != nil {
				return
			}
			switch req.Method {
			case "initialize":
				reply(t, c, req.ID, `{}`)
			case "initialized":
			default:
				if !handle(c, req) {
					t.Errorf("unexpected RPC request %q", req.Method)
					return
				}
			}
		}
	})}
	t.Cleanup(func() { _ = srv.Close() })
	go func() { _ = srv.Serve(ln) }()
	return path
}

func reply(t *testing.T, conn *websocket.Conn, id json.RawMessage, result string) {
	t.Helper()
	if err := websocket.JSON.Send(conn, message{ID: id, Result: json.RawMessage(result)}); err != nil {
		t.Errorf("send RPC reply: %v", err)
	}
}

func send(t *testing.T, conn *websocket.Conn, method, params string) {
	t.Helper()
	if err := websocket.JSON.Send(conn, message{Method: method, Params: json.RawMessage(params)}); err != nil {
		t.Errorf("send %s: %v", method, err)
	}
}
