package codexsession

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// writeCodexHome writes a rollout file under a fresh Codex home and returns the home.
func writeCodexHome(t *testing.T, name, contents string) string {
	t.Helper()
	home := t.TempDir()
	path := filepath.Join(home, "sessions", "2026", "08", "01", name)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(path, []byte(contents), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	return home
}

func TestRolloutByID(t *testing.T) {
	t.Parallel()
	const (
		id       = "00000000-0000-4000-8000-000000000001"
		name     = "rollout-2026-08-01T10-00-00-" + id + ".jsonl"
		active   = "sessions/2026/08/01/" + name
		later    = "sessions/2026/08/02/" + name
		archived = "archived_sessions/" + name
	)
	for _, tc := range []struct {
		state        string
		files        []string
		want         string
		wantArchived bool
	}{
		{"compressed", []string{active + ".zst"}, active + ".zst", false},
		{"archived", []string{archived}, archived, true},
		{"archived and compressed", []string{archived + ".zst"}, archived + ".zst", true},
		{"active compressed beats archived plain", []string{archived, active + ".zst"}, active + ".zst", false},
		{"active plain beats archived", []string{archived, active}, active, false},
		{"plain beats compressed in one folder", []string{active + ".zst", active}, active, false},
		{"first in walk order", []string{later, active}, active, false},
		{"no rollout", nil, "", false},
	} {
		t.Run(tc.state, func(t *testing.T) {
			t.Parallel()
			home := t.TempDir()
			for _, f := range tc.files {
				touch(t, filepath.Join(home, f))
			}
			want := ""
			if tc.want != "" {
				want = filepath.Join(home, tc.want)
			}
			got, gotArchived, ok, err := RolloutByID(home, id)
			if err != nil || got != want || gotArchived != tc.wantArchived || ok != (want != "") {
				t.Errorf("RolloutByID = %q, %v, %v, %v; want %q, archived %v", got, gotArchived, ok, err, want, tc.wantArchived)
			}
			all, err := RolloutsByID(home)
			if err != nil || all[id] != want {
				t.Errorf("RolloutsByID = %q, %v; want %q", all[id], err, want)
			}
		})
	}
}

func TestRolloutsByID_UnreadableTreeKeepsTheOther(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root reads every folder")
	}
	const id = "00000000-0000-4000-8000-000000000001"
	home := t.TempDir()
	locked := filepath.Join(home, "sessions")
	if err := os.Mkdir(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
	archived := filepath.Join(home, "archived_sessions", "rollout-x-"+id+".jsonl")
	touch(t, archived)
	touch(t, filepath.Join(home, "archived_sessions", "notes.jsonl"))

	all, err := RolloutsByID(home)
	if !errors.Is(err, fs.ErrPermission) || !maps.Equal(all, map[string]string{id: archived}) {
		t.Errorf("RolloutsByID = %v, %v; want only %q and a permission error", all, err, archived)
	}
}

func TestLastContextTokensIn_ReturnsLatestMatchingSessionForWorktree(t *testing.T) {
	home := writeCodexHome(t, "rollout-2026-08-01T10-00-00-session-1.jsonl", `{"type":"session_meta","payload":{"id":"session-1","cwd":"/repo/iter-01"}}
{"type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":120000}}}}
{"type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":151000}}}}
`)

	got, ok, err := LastContextTokensIn(home, "/repo/iter-01", "session-1")
	if err != nil {
		t.Fatalf("LastContextTokensIn: %v", err)
	}
	if !ok || got != 151000 {
		t.Errorf("LastContextTokensIn() = (%d, %t), want (151000, true)", got, ok)
	}
}

func TestVerifyIdentityIn_RequiresMatchingRolloutMetadata(t *testing.T) {
	home := t.TempDir()
	sessionsDir := filepath.Join(home, "sessions", "2026", "08", "04")
	if err := os.MkdirAll(sessionsDir, 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	write := func(name, contents string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(sessionsDir, name), []byte(contents), 0644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
	}
	write("rollout-session-good.jsonl", `{"type":"session_meta","payload":{"id":"session-good","cwd":"/repo/iter-01"}}`+"\n")
	write("rollout-session-wrong-id.jsonl", `{"type":"session_meta","payload":{"id":"different","cwd":"/repo/iter-01"}}`+"\n")
	write("rollout-session-wrong-cwd.jsonl", `{"type":"session_meta","payload":{"id":"session-wrong-cwd","cwd":"/repo/other"}}`+"\n")

	for _, tc := range []struct {
		name, cwd, sessionID string
		want                 bool
	}{
		{name: "matching", cwd: "/repo/iter-01", sessionID: "session-good", want: true},
		{name: "missing", cwd: "/repo/iter-01", sessionID: "session-missing"},
		{name: "wrong id", cwd: "/repo/iter-01", sessionID: "session-wrong-id"},
		{name: "wrong cwd", cwd: "/repo/iter-01", sessionID: "session-wrong-cwd"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := VerifyIdentityIn(home, tc.cwd, tc.sessionID)
			if err != nil {
				t.Fatalf("VerifyIdentityIn() error = %v", err)
			}
			if got != tc.want {
				t.Errorf("VerifyIdentityIn() = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestLastContextTokensIn_IgnoresMissingOrWrongWorktreeSession(t *testing.T) {
	home := writeCodexHome(t, "rollout-2026-08-01T10-00-00-session-1.jsonl", `{"type":"session_meta","payload":{"id":"session-1","cwd":"/repo/iter-02"}}
{"type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":200000}}}}
`)

	got, ok, err := LastContextTokensIn(home, "/repo/iter-01", "session-1")
	if err != nil {
		t.Fatalf("LastContextTokensIn: %v", err)
	}
	if ok || got != 0 {
		t.Errorf("LastContextTokensIn() = (%d, %t), want (0, false)", got, ok)
	}
}

func TestLastContextTokensIn_MissingOrMalformedSessionDataDoesNotReportContext(t *testing.T) {
	home := writeCodexHome(t, "rollout-2026-08-01T10-00-00-session-1.jsonl",
		"{not json}\n{\"type\":\"session_meta\",\"payload\":{\"id\":\"session-1\",\"cwd\":\"/repo/iter-01\"}}\n")

	got, ok, err := LastContextTokensIn(home, "/repo/iter-01", "session-1")
	if err != nil {
		t.Fatalf("LastContextTokensIn: %v", err)
	}
	if ok || got != 0 {
		t.Errorf("LastContextTokensIn() = (%d, %t), want (0, false)", got, ok)
	}
}

func TestLastRateLimitIn_ReturnsExhaustedPrimaryQuotaForMatchingSession(t *testing.T) {
	home := writeCodexHome(t, "rollout-session-1.jsonl", `{"type":"session_meta","payload":{"id":"session-1","cwd":"/repo/iter-01"}}
{"type":"event_msg","payload":{"type":"token_count","rate_limits":{"primary":{"used_percent":100,"resets_at":1786170140},"secondary":{"used_percent":72,"resets_at":1786200000}}}}
`)

	got, ok, err := LastRateLimitIn(home, "/repo/iter-01", "session-1")
	if err != nil {
		t.Fatalf("LastRateLimitIn: %v", err)
	}
	if !ok {
		t.Fatal("LastRateLimitIn() ok = false, want true")
	}
	if got.Quota != "primary" || !got.ResetAt.Equal(time.Unix(1786170140, 0)) {
		t.Errorf("LastRateLimitIn() = %+v, want exhausted primary at %v", got, time.Unix(1786170140, 0))
	}
}

func TestLastRateLimitIn_LatestQuotaStateClearsAnEarlierExhaustion(t *testing.T) {
	home := writeCodexHome(t, "rollout-session-1.jsonl", `{"type":"session_meta","payload":{"id":"session-1","cwd":"/repo/iter-01"}}
{"type":"event_msg","payload":{"type":"token_count","rate_limits":{"primary":{"used_percent":100,"resets_at":1786170140}}}}
{"type":"event_msg","payload":{"type":"token_count","rate_limits":{"primary":{"used_percent":12,"resets_at":1786170140}}}}
`)

	_, ok, err := LastRateLimitIn(home, "/repo/iter-01", "session-1")
	if err != nil {
		t.Fatalf("LastRateLimitIn: %v", err)
	}
	if ok {
		t.Error("LastRateLimitIn() ok = true, want false after quota reset")
	}
}

func TestReadStatsInAndLastRateLimitIn_ReadTheSameHome(t *testing.T) {
	home := writeCodexHome(t, "rollout-2026-08-01T10-00-00-session-1.jsonl", `{"type":"session_meta","timestamp":"2026-08-01T10:00:00Z","payload":{"id":"session-1","cwd":"/repo/iter-01"}}
{"type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":151000},"total_token_usage":{"total_tokens":300000}},"rate_limits":{"primary":{"used_percent":100,"resets_at":1786170140}}}}
`)

	stats, ok, err := ReadStatsIn(home, "/repo/iter-01", "session-1")
	if err != nil {
		t.Fatalf("ReadStatsIn: %v", err)
	}
	if !ok || stats.TotalTokens != 300000 {
		t.Errorf("ReadStatsIn() = (%+v, %t), want TotalTokens=300000, ok=true", stats, ok)
	}

	limit, ok, err := LastRateLimitIn(home, "/repo/iter-01", "session-1")
	if err != nil {
		t.Fatalf("LastRateLimitIn: %v", err)
	}
	if !ok || limit.Quota != "primary" {
		t.Errorf("LastRateLimitIn() = (%+v, %t), want exhausted primary, ok=true", limit, ok)
	}
}

func TestReaders_MatchARolloutThroughASymlinkedCwd(t *testing.T) {
	real := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatalf("Symlink: %v", err)
	}
	home := writeCodexHome(t, "rollout-session-1.jsonl", `{"type":"session_meta","timestamp":"2026-08-01T10:00:00Z","payload":{"id":"session-1","cwd":"`+real+`"}}
{"type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":151000},"total_token_usage":{"total_tokens":300000}},"rate_limits":{"primary":{"used_percent":100,"resets_at":1786170140}}}}
`)

	if tokens, ok, err := LastContextTokensIn(home, link, "session-1"); err != nil || !ok || tokens != 151000 {
		t.Errorf("LastContextTokensIn = (%d, %t, %v), want 151000", tokens, ok, err)
	}
	if ok, err := VerifyIdentityIn(home, link, "session-1"); err != nil || !ok {
		t.Errorf("VerifyIdentityIn = (%t, %v), want true", ok, err)
	}
	if stats, ok, err := ReadStatsIn(home, link, "session-1"); err != nil || !ok || stats.TotalTokens != 300000 {
		t.Errorf("ReadStatsIn = (%+v, %t, %v), want TotalTokens 300000", stats, ok, err)
	}
	if limit, ok, err := LastRateLimitIn(home, link, "session-1"); err != nil || !ok || limit.Quota != "primary" {
		t.Errorf("LastRateLimitIn = (%+v, %t, %v), want primary", limit, ok, err)
	}
}

func TestLastContextTokensIn_MissingHomeDirFailsSafe(t *testing.T) {
	got, ok, err := LastContextTokensIn(filepath.Join(t.TempDir(), "does-not-exist"), "/repo/iter-01", "session-1")
	if err != nil {
		t.Fatalf("LastContextTokensIn: %v", err)
	}
	if ok || got != 0 {
		t.Errorf("LastContextTokensIn() = (%d, %t), want (0, false)", got, ok)
	}
}
