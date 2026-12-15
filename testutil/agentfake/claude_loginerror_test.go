package agentfake

import (
	"bufio"
	"encoding/json"
	"strings"
	"testing"

	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/nativerunner/turnerror"
	"github.com/elentok/gx/testutil/claudefake"
)

// Large: two failed turns in the stream could share a key, which needs the real fake process stream.
func TestRunClaude_FailingTurnEndsWithTheAPIError(t *testing.T) {
	login := claudefake.New(t)
	name, dir, _ := strings.Cut(login.Env()[0], "=")
	t.Setenv(name, dir)
	login.Update(func(s *claudefake.State) { s.API = claudefake.APIRefresh401 })
	in := `{"type":"user","uuid":"u1","message":{"content":"hello"}}
{"type":"agentfake_control","action":"finish"}
{"type":"user","uuid":"u2","message":{"content":"again"}}
{"type":"agentfake_control","action":"finish"}
`
	var out strings.Builder

	if err := runClaude(strings.NewReader(in), &out, `{"type":"system","subtype":"init"}`); err != nil {
		t.Fatal(err)
	}

	var tracker turnerror.Tracker
	var errs []claudeauth.AgentError
	for scanner := bufio.NewScanner(strings.NewReader(out.String())); scanner.Scan(); {
		var line struct {
			Type string `json:"type"`
			UUID string `json:"uuid"`
			turnerror.Line
		}
		if err := json.Unmarshal(scanner.Bytes(), &line); err != nil {
			t.Fatal(err)
		}
		switch line.Type {
		case "assistant":
			tracker.Reply(line.UUID, line.Line)
		case "result":
			tracker.Result(line.UUID, line.Line)
			if e, ok := tracker.TurnError(); ok {
				errs = append(errs, e)
			}
		}
	}
	if len(errs) != 2 {
		t.Fatalf("failed turns = %+v, want 2; output:\n%s", errs, out.String())
	}
	for _, e := range errs {
		if e.Name != "authentication_failed" || e.Status != 401 || e.Key == "" {
			t.Errorf("turn error = %+v", e)
		}
	}
	if errs[0].Key == errs[1].Key {
		t.Errorf("both turns have key %q", errs[0].Key)
	}
}
