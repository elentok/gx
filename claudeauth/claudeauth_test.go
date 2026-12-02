package claudeauth_test

import (
	"testing"

	"github.com/elentok/gx/claudeauth"
)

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
