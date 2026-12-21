package promptflows_test

import (
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/agentfake"
)

func TestCodexDesign_RetryRateLimitedTurn(t *testing.T) {
	t.Parallel()
	rig := rigs.StartCodexPromptSessionAs(t, func(c *server.Config) {
		c.PromptGrace = longPromptGrace
	}, wire.CreateSessionRequest{Ticket: "proj:map"})
	f := fromPrompt(rig)
	const prompt = "$gx-design proj:map"
	path, found, err := codexsession.RolloutPathIn(rig.CodexHome, f.conv)
	if err != nil || !found {
		t.Fatalf("failed to find fake Codex rollout: %v", err)
	}
	// The fake is idle at its composer. Give the watcher the records of a
	// failed turn and the same error report that real Codex emits.
	servertest.AppendLines(t, path,
		`{"type":"event_msg","payload":{"type":"task_started"}}`,
		`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":`+strconv.Quote(prompt)+`}]}}`,
		`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"<skill>\nexpanded skill"}]}}`,
		`{"type":"event_msg","payload":{"type":"task_complete","error":{"message":"limit reached","codex_error_info":"usage_limit_exceeded"}}}`,
	)
	if err := agentfake.SendProgramControl(f.conv, agentfake.Control{Action: agentfake.ActionReport, State: "error"}); err != nil {
		t.Fatal(err)
	}
	row := waitForSession(f.ctx, t, f.h, f.evs, f.id, func(s wire.SessionInfo) bool {
		return s.Status.State == wire.SessionRateLimited
	})
	log, err := f.h.Client.Sessions.Chat(f.ctx, f.id)
	if err != nil || len(log.Messages) == 0 {
		t.Fatalf("read failed turn: %+v, %v", log, err)
	}
	req := wire.SessionPromptRequest{
		ID: f.id, RetryRateLimit: sessions.SessionStateToken(row), LastMessage: log.Messages[len(log.Messages)-1].ID,
	}
	const route = "/v1/sessions/prompt"
	stale := req
	stale.LastMessage = "old"
	if res := f.webPost(t, route, stale); !res.Refused || res.Reason != wire.ReasonStale {
		t.Fatalf("stale retry = %+v", res)
	}
	holder := servertest.WaitForHolder(t, filepath.Join(f.h.SessionsDir, f.id))
	if res, err := f.h.Client.Sessions.Keys(f.ctx, wire.SessionKeysRequest{ID: f.id, Text: "x"}); err != nil || res.Refused {
		t.Fatalf("type draft = %+v, %v", res, err)
	}
	servertest.WaitForScreen(t, holder, "› x")
	if res := f.webPost(t, route, req); !res.Refused || res.Reason != wire.ReasonSessionNoAction {
		t.Fatalf("retry with a draft = %+v", res)
	}
	servertest.WaitForScreen(t, holder, "› x")
	if res, err := f.h.Client.Sessions.Keys(f.ctx, wire.SessionKeysRequest{ID: f.id, Key: "Backspace"}); err != nil || res.Refused {
		t.Fatalf("clear draft = %+v, %v", res, err)
	}
	if !servertest.Poll(5*time.Second, func() bool {
		return !servertest.ScreenHas(t, holder, "› x")
	}) {
		t.Fatal("the draft remained after Backspace")
	}
	if res := f.webPost(t, route, req); res.Refused {
		t.Fatalf("retry = %+v", res)
	}
	waitForSession(f.ctx, t, f.h, f.evs, f.id, func(s wire.SessionInfo) bool {
		return s.Status.State == wire.SessionWorking
	})
	if res := f.webPost(t, route, req); !res.Refused || res.Reason != wire.ReasonStale {
		t.Fatalf("duplicate retry = %+v", res)
	}
	waitForSubmitted(t, f.conv, strconv.Quote(prompt)+"\n")
}
