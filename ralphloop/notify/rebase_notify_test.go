package notify

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestServerChat_RebaseNotificationsCarryLabelAndReason(t *testing.T) {
	cases := []struct {
		name, label string
		send        func(c *ServerChat)
		paused      bool
	}{
		{"failed", "Rebase on main failed", func(c *ServerChat) { c.RebaseFailed("p", nil, "e", "step x conflicted") }, true},
		{"refused", "Rebase on main: push refused", func(c *ServerChat) { c.RebasePushRefused("p", nil, "e", "non-fast-forward") }, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv, reqs := fakeSlackServer(t, 200)
			c := NewServerChat(ServerChatConfig{SlackWebhookURL: srv.URL, GateStatePath: filepath.Join(t.TempDir(), "gate.json")})
			tc.send(c)
			c.Close()
			got := reqs()
			if len(got) != 1 {
				t.Fatalf("got %d sends, want 1", len(got))
			}
			text := got[0].Text
			if !strings.Contains(text, tc.label) {
				t.Errorf("text lacks label %q:\n%s", tc.label, text)
			}
			if !strings.Contains(text, "conflicted") && !strings.Contains(text, "non-fast-forward") {
				t.Errorf("text lacks the reason:\n%s", text)
			}
			if !tc.paused && strings.Contains(strings.ToLower(text), "paused") {
				t.Errorf("push-refused text says paused:\n%s", text)
			}
		})
	}
}
