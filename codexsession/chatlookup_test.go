package codexsession

import (
	"testing"
	"time"
)

const movedRollout = `{"timestamp":"2026-08-01T10:00:00Z","type":"session_meta","payload":{"id":"session-1","cwd":"/repo/a"}}
{"timestamp":"2026-08-01T10:01:00Z","type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":120000}},"rate_limits":{"primary":{"used_percent":40,"window_minutes":300,"resets_at":1785600000}}}}
{"timestamp":"2026-08-01T10:02:00Z","type":"event_msg","payload":{"type":"task_complete","error":{"message":"codex says no","codex_error_info":"other"}}}
`

func TestChatReaders_FindTheRolloutByIDFromAnyFolder(t *testing.T) {
	t.Parallel()
	home := writeCodexHome(t, "rollout-2026-08-01T10-00-00-session-1.jsonl", movedRollout)

	for _, cwd := range []string{"/repo/a", "/repo/b"} {
		t.Run(cwd, func(t *testing.T) {
			if n, ok, err := ChatContextTokensIn(home, cwd, "session-1"); err != nil || !ok || n != 120000 {
				t.Errorf("context tokens = (%d, %t, %v), want 120000", n, ok, err)
			}
			if s, ok, err := ReadChatStatsIn(home, cwd, "session-1"); err != nil || !ok || s.PeakContext != 120000 {
				t.Errorf("stats = (%+v, %t, %v), want peak 120000", s, ok, err)
			}
			if ok, err := VerifyChatIdentityIn(home, cwd, "session-1"); err != nil || !ok {
				t.Errorf("identity = (%t, %v), want true", ok, err)
			}
			if s, ok, err := LatestChatUsageIn(home, cwd, "session-1"); err != nil || !ok || len(s.Windows) != 1 {
				t.Errorf("usage = (%+v, %t, %v), want one window", s, ok, err)
			}
			if r, ok, err := LastChatTurnErrorIn(home, cwd, "session-1", time.Time{}); err != nil || !ok || r.Error.Message != "codex says no" {
				t.Errorf("turn error = (%+v, %t, %v), want the rollout's", r, ok, err)
			}
		})
	}

	if _, ok, err := ChatContextTokensIn(home, "/repo/b", "session-2"); err != nil || ok {
		t.Errorf("context tokens = (%t, %v), want none", ok, err)
	}
	if ok, err := VerifyChatIdentityIn(home, "/repo/b", "session-2"); err != nil || ok {
		t.Errorf("identity = (%t, %v), want false", ok, err)
	}
}
