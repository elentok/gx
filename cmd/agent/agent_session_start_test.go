package agent

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/nativerunner/holder"
	wireprogress "github.com/elentok/gx/server/wire/progress"
)

// serveSocket serves handler on a unix socket and returns a client for it.
func serveSocket(t *testing.T, handler http.HandlerFunc) *apiclient.Client {
	t.Helper()
	// t.TempDir is too long for a socket path on macOS.
	dir, err := os.MkdirTemp("", "ss")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	path := filepath.Join(dir, "s.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: handler}
	go srv.Serve(listener)
	t.Cleanup(func() { srv.Close() })
	return apiclient.New(path)
}

// runSessionStart runs the command in chat id and returns everything it printed.
func runSessionStart(t *testing.T, client *apiclient.Client, id, stdin string, timeout time.Duration, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	d := agentTestDeps(&out, map[string]string{holder.AgentSessionEnv: id})
	d.NewClient = func() (*apiclient.Client, error) { return client, nil }
	cmd := newAgentSessionStartCmd(d, timeout)
	cmd.SetIn(strings.NewReader(stdin))
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	// A nil slice would make cobra read the test binary's own arguments.
	cmd.SetArgs(append([]string{}, args...))
	err := cmd.Execute()
	return out.String(), err
}

func TestAgentSessionStart(t *testing.T) {
	t.Parallel()
	const payload = `{"session_id":"conv-1","source":"clear","hook_event_name":"SessionStart"}`
	for name, tc := range map[string]struct {
		id, stdin string
		want      []wireprogress.SessionStartRequest
	}{
		"reports the event": {"chat-1", payload, []wireprogress.SessionStartRequest{{ID: "chat-1", ConversationID: "conv-1", Source: "clear"}}},
		"outside a chat":    {"", payload, nil},
		"bad JSON":          {"chat-1", "{", nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := make(chan wireprogress.SessionStartRequest, 2)
			client := serveSocket(t, func(w http.ResponseWriter, r *http.Request) {
				var req wireprogress.SessionStartRequest
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil || r.URL.Path != "/v1/sessions/progress/session-start" {
					t.Errorf("%s: %v", r.URL.Path, err)
				}
				got <- req
				// A refusal is silent too.
				w.Write([]byte(`{"refused":true,"reason":"r","message":"m"}`))
			})
			out, err := runSessionStart(t, client, tc.id, tc.stdin, sessionStartTimeout)
			if out != "" || err != nil {
				t.Errorf("session-start = %q, %v; want silence", out, err)
			}
			var sent []wireprogress.SessionStartRequest
			for len(got) > 0 {
				sent = append(sent, <-got)
			}
			if len(sent) != len(tc.want) || (len(sent) == 1 && sent[0] != tc.want[0]) {
				t.Errorf("sent %+v, want %+v", sent, tc.want)
			}
		})
	}
}

func TestAgentSessionStart_JSONPrintsTheAnswer(t *testing.T) {
	t.Parallel()
	client := serveSocket(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{"refused":true,"reason":"why","message":"m"}`))
	})
	out, err := runSessionStart(t, client, "chat-1", `{"source":"clear"}`, sessionStartTimeout, "--json")
	if !strings.Contains(out, `"why"`) || err != nil {
		t.Errorf("session-start --json = %q, %v; want the refusal", out, err)
	}
}

func TestAgentSessionStart_NoServer(t *testing.T) {
	t.Parallel()
	client := apiclient.New(filepath.Join(t.TempDir(), "none.sock"))
	out, err := runSessionStart(t, client, "chat-1", `{"source":"clear"}`, sessionStartTimeout)
	if out != "" || err != nil {
		t.Errorf("session-start = %q, %v; want silence", out, err)
	}
}

func TestAgentSessionStart_GivesUpOnAServerThatNeverAnswers(t *testing.T) {
	t.Parallel()
	if sessionStartTimeout != 5*time.Second {
		t.Errorf("sessionStartTimeout = %v, want 5s", sessionStartTimeout)
	}
	asked := make(chan struct{}, 1)
	release := make(chan struct{})
	client := serveSocket(t, func(http.ResponseWriter, *http.Request) {
		asked <- struct{}{}
		<-release
	})
	t.Cleanup(func() { close(release) })

	done := make(chan struct{})
	var out string
	var err error
	go func() {
		defer close(done)
		out, err = runSessionStart(t, client, "chat-1", `{"source":"clear"}`, 50*time.Millisecond)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("session-start still waits on the server")
	}
	if out != "" || err != nil {
		t.Errorf("session-start = %q, %v; want silence", out, err)
	}
	if len(asked) != 1 {
		t.Error("the server was never asked")
	}
}
