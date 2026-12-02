package claudeauth_test

import (
	"testing"
	"time"

	"github.com/elentok/gx/claudeauth"
)

func TestNewAgentError_KeyIsTheLineUUIDElsePathAndTime(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	got := claudeauth.NewAgentError("/t.jsonl", "e1", "authentication_failed", "", 401, at)
	if want := (claudeauth.AgentError{Key: "e1", Name: "authentication_failed", Status: 401, At: at}); got != want {
		t.Errorf("NewAgentError = %+v, want %+v", got, want)
	}
	got = claudeauth.NewAgentError("/t.jsonl", "", "invalid_request", "oauth_refresh_store_refused", 0, at)
	if want := "/t.jsonl@2026-01-01T10:00:00Z"; got.Key != want || !got.LoginError() {
		t.Errorf("Key = %q, LoginError = %v; want %q, true", got.Key, got.LoginError(), want)
	}
}

func TestClaudeLoginErrorClassification(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		code   string
		status int
		want   bool
	}{
		{name: "authentication_failed", code: "network_edge_blocked"},
		{code: "network_edge_blocked", status: 401},
		{name: "authentication_failed", status: 403},
		{code: "oauth_refresh_store_refused", status: 403},
		{name: "invalid_request", code: "oauth_refresh_store_refused", want: true},
		{status: 401, want: true},
		{name: "authentication_failed", want: true},
		{name: "authentication_failed", status: 401, want: true},
		{name: "server_error", code: "connection_failed"},
		{name: "rate_limit", status: 429},
		{},
	}
	for _, tt := range tests {
		if got := claudeauth.IsLoginError(tt.name, tt.code, tt.status); got != tt.want {
			t.Errorf("IsLoginError(%q, %q, %d) = %v, want %v", tt.name, tt.code, tt.status, got, tt.want)
		}
	}
}
