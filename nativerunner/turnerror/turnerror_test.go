package turnerror

import (
	"encoding/json"
	"testing"

	"github.com/elentok/gx/claudeauth"
)

func TestClaudeLoginTurnError(t *testing.T) {
	t.Parallel()
	const (
		noStatus = `{"type":"assistant","uuid":"a1","parent_tool_use_id":null,"error":"authentication_failed"}`
		failed   = `{"type":"result","subtype":"success","uuid":"r1","is_error":true}`
		good     = `{"type":"result","subtype":"success","uuid":"r2","is_error":false}`
	)
	login := claudeauth.AgentError{Key: "a1", Name: "authentication_failed"}
	for _, tc := range []struct {
		name  string
		lines []string
		want  claudeauth.AgentError
		ok    bool
	}{
		{name: "error with no status", lines: []string{noStatus, failed}, want: login, ok: true},
		{
			name: "401",
			lines: []string{
				`{"type":"assistant","uuid":"a1","error":"unknown","api_error_status":401}`, failed,
			},
			want: claudeauth.AgentError{Key: "a1", Name: "unknown", Status: 401}, ok: true,
		},
		{
			name: "save error",
			lines: []string{
				`{"type":"assistant","uuid":"a1","error":"unknown","apiError":"oauth_refresh_store_refused"}`, failed,
			},
			want: claudeauth.AgentError{Key: "a1", Name: "unknown", Code: "oauth_refresh_store_refused"}, ok: true,
		},
		{
			name: "403",
			lines: []string{
				`{"type":"assistant","uuid":"a1","error":"authentication_failed","api_error_status":403}`, failed,
			},
			want: claudeauth.AgentError{Key: "a1", Name: "authentication_failed", Status: 403}, ok: true,
		},
		{
			name:  "result alone",
			lines: []string{`{"type":"result","uuid":"r1","is_error":true,"api_error_status":401,"api_error":"x"}`},
			want:  claudeauth.AgentError{Key: "r1", Code: "x", Status: 401}, ok: true,
		},
		{
			name: "subagent error",
			lines: []string{
				`{"type":"assistant","uuid":"a1","parent_tool_use_id":"toolu_1","error":"authentication_failed"}`, good,
			},
		},
		{
			name:  "error then good reply",
			lines: []string{noStatus, `{"type":"assistant","uuid":"a2"}`, failed},
			want:  claudeauth.AgentError{Key: "r1"}, ok: true,
		},
		{name: "error then good turn", lines: []string{noStatus, failed, good}},
		{name: "replay by a new tracker", lines: []string{noStatus, failed}, want: login, ok: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var tr Tracker
			for _, raw := range tc.lines {
				var e struct {
					Type string `json:"type"`
					UUID string `json:"uuid"`
					Line
				}
				if err := json.Unmarshal([]byte(raw), &e); err != nil {
					t.Fatalf("line %s: %v", raw, err)
				}
				if e.Type == "result" {
					tr.Result(e.UUID, e.Line)
				} else {
					tr.Reply(e.UUID, e.Line)
				}
			}
			got, ok := tr.TurnError()
			if got != tc.want || ok != tc.ok {
				t.Errorf("TurnError() = %+v, %v; want %+v, %v", got, ok, tc.want, tc.ok)
			}
		})
	}
}
