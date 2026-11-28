package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
)

const askPayload = `{"hook_event_name":"PreToolUse","tool_name":"AskUserQuestion","tool_use_id":"toolu_1","tool_input":{"questions":[{"question":"Which?","header":"Pick","multiSelect":false,"options":[{"label":"A","description":"first","preview":"a\n  preview"},{"label":"B","description":"second"}]}]}}`

// runAskHook runs the hook command on stdin against client.
func runAskHook(t *testing.T, client func() (*apiclient.Client, error), stdin string) (stdout string, err error) {
	t.Helper()
	t.Setenv(holder.AgentSessionEnv, "s1")
	c := newAgentAskQuestionCmd(Deps{Env: cmdbase.Env{Env: cmdtest.EnvFor(t), NewClient: client}})
	var out bytes.Buffer
	c.SetIn(strings.NewReader(stdin))
	c.SetOut(&out)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err = c.ExecuteContext(ctx)
	return out.String(), err
}

func TestAskQuestionHook_FailuresPrintNothingAndExitZero(t *testing.T) {
	h := servertest.Start(t)
	down := func() (*apiclient.Client, error) { return nil, errors.New("server down") }
	live := func() (*apiclient.Client, error) { return h.Client, nil }
	for _, tc := range []struct {
		name   string
		client func() (*apiclient.Client, error)
		stdin  string
	}{
		{"server down", down, askPayload},
		{"unreadable payload", live, "not json"},
		{"no questions", live, `{"tool_use_id":"t","tool_input":{"questions":[]}}`},
		{"no tool_use_id", live, `{"tool_input":{"questions":[{"question":"q"}]}}`},
	} {
		out, err := runAskHook(t, tc.client, tc.stdin)
		if err != nil || out != "" {
			t.Errorf("%s: stdout %q, err %v, want empty and nil", tc.name, out, err)
		}
	}
}

func TestAskQuestionHook_MarkerExistsOnlyWhileHeld(t *testing.T) {
	h := servertest.Start(t)
	live := func() (*apiclient.Client, error) { return h.Client, nil }
	for _, how := range []string{"resolved", "cancelled"} {
		holdDir := t.TempDir()
		t.Setenv(harness.AskHoldDirEnv, holdDir)
		markers := func() int {
			e, _ := os.ReadDir(filepath.Join(holdDir, "ask-holds"))
			return len(e)
		}
		ctx, cancel := context.WithCancel(context.Background())
		errc := make(chan error, 1)
		go func() {
			errc <- runAskQuestion(ctx, live, "s1", []byte(askPayload), io.Discard, true)
		}()
		testutil.WaitFor(t, 8*time.Second, "the marker of the held question", func() bool { return markers() == 1 })
		if n := len(h.Server.Sessions().HeldAsks("s1")); n != 1 {
			t.Errorf("%s: held asks once marked = %d, want 1", how, n)
		}
		if how == "resolved" {
			h.Server.Sessions().ResolveAsk("s1", "toolu_1", ops.AskHookResult{Decision: ops.AskHookRelease})
		} else {
			cancel()
		}
		select {
		case <-errc:
		case <-time.After(8 * time.Second):
			t.Fatalf("%s: hook did not return", how)
		}
		cancel()
		if n := markers(); n != 0 {
			t.Errorf("%s: markers after return = %d, want 0", how, n)
		}
	}
}

// A server that has not registered the question yet must see no marker: the
// marker is what shows the session Blocked, and the card has to be there then.
func TestAskQuestionHook_NoMarkerBeforeTheServerRegisters(t *testing.T) {
	holdDir := t.TempDir()
	t.Setenv(harness.AskHoldDirEnv, holdDir)
	before := make(chan int, 1)
	// A unix socket path has a short limit, which t.TempDir can pass.
	sockDir, err := os.MkdirTemp("/tmp", "gxask")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(sockDir) })
	sock := filepath.Join(sockDir, "s")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		e, _ := os.ReadDir(filepath.Join(holdDir, "ask-holds"))
		before <- len(e)
		wire.WriteJSON(w, ops.AskHookResult{Decision: ops.AskHookRelease})
	})}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	client := func() (*apiclient.Client, error) { return apiclient.New(sock), nil }
	if err := runAskQuestion(context.Background(), client, "s1", []byte(askPayload), io.Discard, true); err != nil {
		t.Fatal(err)
	}
	if n := <-before; n != 0 {
		t.Errorf("markers when the request arrived = %d, want 0", n)
	}
}

func TestAskQuestionHook_PrintsTheServersDecision(t *testing.T) {
	h := servertest.Start(t)
	live := func() (*apiclient.Client, error) { return h.Client, nil }
	for _, tc := range []struct {
		name string
		res  ops.AskHookResult
		want string
	}{
		{"allow", ops.AskHookResult{Decision: ops.AskHookAllow, UpdatedInput: json.RawMessage(`{"answers":{"Which?":"A"}}`)},
			`{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"allow","updatedInput":{"answers":{"Which?":"A"}}}}`},
		{"deny", ops.AskHookResult{Decision: ops.AskHookDeny, Reason: "use gx tickets ask"},
			`{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"use gx tickets ask"}}`},
		{"release", ops.AskHookResult{Decision: ops.AskHookRelease}, ""},
	} {
		done := make(chan struct{})
		var held []ops.AskHookRequest
		go func() {
			defer close(done)
			deadline := time.Now().Add(8 * time.Second)
			for time.Now().Before(deadline) {
				if held = h.Server.Sessions().HeldAsks("s1"); len(held) > 0 {
					h.Server.Sessions().ResolveAsk("s1", held[0].ToolUseID, tc.res)
					return
				}
				<-time.After(5 * time.Millisecond)
			}
		}()
		out, err := runAskHook(t, live, askPayload)
		<-done
		if err != nil || strings.TrimSpace(out) != tc.want {
			t.Errorf("%s: stdout %q, err %v, want %q", tc.name, out, err, tc.want)
		}
		if len(held) != 1 || held[0].ToolUseID != "toolu_1" || len(held[0].Questions) != 1 ||
			held[0].Questions[0].Header != "Pick" || len(held[0].Questions[0].Options) != 2 || held[0].Questions[0].Options[1].Description != "second" ||
			held[0].Questions[0].Options[0].Preview != "a\n  preview" {
			t.Errorf("%s: registered %+v", tc.name, held)
		}
	}
}
