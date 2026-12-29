package codexsession

import (
	"os"
	"path/filepath"
	"strings"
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
			if n, ok, err := LastContextTokensIn(home, cwd, "session-1", OrAnyFolder()); err != nil || !ok || n != 120000 {
				t.Errorf("context tokens = (%d, %t, %v), want 120000", n, ok, err)
			}
			if s, ok, err := ReadStatsIn(home, cwd, "session-1", OrAnyFolder()); err != nil || !ok || s.PeakContext != 120000 {
				t.Errorf("stats = (%+v, %t, %v), want peak 120000", s, ok, err)
			}
			if ok, err := VerifyIdentityIn(home, cwd, "session-1", OrAnyFolder()); err != nil || !ok {
				t.Errorf("identity = (%t, %v), want true", ok, err)
			}
			if s, ok, err := LatestUsageIn(home, cwd, "session-1", OrAnyFolder()); err != nil || !ok || len(s.Windows) != 1 {
				t.Errorf("usage = (%+v, %t, %v), want one window", s, ok, err)
			}
			if r, ok, err := LastTurnErrorIn(home, cwd, "session-1", time.Time{}, OrAnyFolder()); err != nil || !ok || r.Error.Message != "codex says no" {
				t.Errorf("turn error = (%+v, %t, %v), want the rollout's", r, ok, err)
			}
		})
	}

	if _, ok, err := LastContextTokensIn(home, "/repo/b", "session-2", OrAnyFolder()); err != nil || ok {
		t.Errorf("context tokens = (%t, %v), want none", ok, err)
	}
	if ok, err := VerifyIdentityIn(home, "/repo/b", "session-2", OrAnyFolder()); err != nil || ok {
		t.Errorf("identity = (%t, %v), want false", ok, err)
	}
}

func TestChatReaders_AreStrictAboutTheFolderWithoutTheOption(t *testing.T) {
	t.Parallel()
	home := writeCodexHome(t, "rollout-2026-08-01T10-00-00-session-1.jsonl", movedRollout)

	for _, cwd := range []string{"/repo/b", "*"} {
		_, stats, statsErr := ReadStatsIn(home, cwd, "session-1")
		_, tokens, tokensErr := LastContextTokensIn(home, cwd, "session-1")
		identity, identityErr := VerifyIdentityIn(home, cwd, "session-1")
		_, usage, usageErr := LatestUsageIn(home, cwd, "session-1")
		_, turn, turnErr := LastTurnErrorIn(home, cwd, "session-1", time.Time{})
		if stats || tokens || identity || usage || turn {
			t.Errorf("%s: found = %t %t %t %t %t, want none", cwd, stats, tokens, identity, usage, turn)
		}
		for _, err := range []error{statsErr, tokensErr, identityErr, usageErr, turnErr} {
			if err != nil {
				t.Errorf("%s: %v", cwd, err)
			}
		}
	}
	if _, ok, err := LastContextTokensIn(home, "", "session-1", OrAnyFolder()); err != nil || ok {
		t.Errorf("empty folder = (%t, %v), want none", ok, err)
	}
	if ok, err := VerifyIdentityIn(home, "", "session-1", OrAnyFolder()); err != nil || ok {
		t.Errorf("empty folder identity = (%t, %v), want false", ok, err)
	}
}

func TestChatReaders_PreferTheRolloutOfTheCallersFolder(t *testing.T) {
	t.Parallel()
	home := writeCodexHome(t, "rollout-2026-08-01T10-00-00-session-1.jsonl", movedRollout)
	// Walked after the first file, so it would win an any-folder read.
	later := strings.NewReplacer("/repo/a", "/repo/c", "120000", "7000").Replace(movedRollout)
	path := filepath.Join(home, "sessions", "rollout-2026-08-02T10-00-00-session-1.jsonl")
	if err := os.WriteFile(path, []byte(later), 0o644); err != nil {
		t.Fatal(err)
	}

	for cwd, want := range map[string]int{"/repo/a": 120000, "/repo/b": 7000} {
		if n, ok, err := LastContextTokensIn(home, cwd, "session-1", OrAnyFolder()); err != nil || !ok || n != want {
			t.Errorf("%s: context tokens = (%d, %t, %v), want %d", cwd, n, ok, err, want)
		}
	}
}
