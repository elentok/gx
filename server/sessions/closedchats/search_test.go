package closedchats_test

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/servertest"
	"github.com/klauspost/compress/zstd"
)

// history holds removed chats written straight to disk, each closed an hour
// before the one saved ahead of it.
type history struct {
	h                  *servertest.Harness
	claude, codex      string
	closedAt           time.Time
	conversationNumber int
}

func newHistory(t *testing.T) *history {
	t.Helper()
	h := servertest.Start(t)
	claude, err := harness.ClaudeProjectsDirIn([]string{"HOME=" + h.Env("HOME"), "CLAUDE_CONFIG_DIR=" + h.Env("CLAUDE_CONFIG_DIR")})
	if err != nil {
		t.Fatal(err)
	}
	codex := cmp.Or(h.Env("CODEX_HOME"), filepath.Join(h.Env("HOME"), ".codex"))
	return &history{h: h, claude: claude, codex: codex, closedAt: time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)}
}

func (h *history) id() string {
	h.conversationNumber++
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", h.conversationNumber)
}

// chat saves a removed chat named name with the given conversations, oldest first.
func (h *history) chat(t *testing.T, name, kind string, ids ...string) {
	t.Helper()
	h.closedAt = h.closedAt.Add(-time.Hour)
	for i, id := range ids {
		err := conversations.Save(h.h.ConversationsDir, conversations.Record{
			ID: id, ChatID: ids[0], Harness: kind, LastUsedAt: h.closedAt.Add(time.Duration(i) * time.Minute),
			Closed: &conversations.Closed{PlainChat: true, Name: name, Project: "proj", At: h.closedAt},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func write(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func lines(all []string) []byte {
	var out []byte
	for _, l := range all {
		out = append(out, l+"\n"...)
	}
	return out
}

func (h *history) claudeFile(t *testing.T, id string, all ...string) {
	t.Helper()
	write(t, filepath.Join(h.claude, "-some-repo", id+".jsonl"), lines(all))
}

func (h *history) rollout(id string) string {
	return filepath.Join(h.codex, "sessions", "2026", "01", "02", "rollout-2026-01-02T03-04-05-"+id+".jsonl")
}

func said(role, text string) string {
	return fmt.Sprintf(`{"type":%q,"uuid":"u","timestamp":"2026-01-01T10:00:00Z","message":{"content":[{"type":"text","text":%q}]}}`, role, text)
}

func codexSaid(role, text string) string {
	kind := "input_text"
	if role == "assistant" {
		kind = "output_text"
	}
	return fmt.Sprintf(`{"type":"response_item","payload":{"type":"message","role":%q,"content":[{"type":%q,"text":%q}]}}`, role, kind, text)
}

func TestClosedChats_Search(t *testing.T) {
	t.Parallel()
	h := newHistory(t)

	titled, claude, codex, packed, first, second := h.id(), h.id(), h.id(), h.id(), h.id(), h.id()
	h.chat(t, "Cookie banner", "claude", titled)
	h.claudeFile(t, titled, said("user", "a cookie in the messages too"))
	h.chat(t, "claude chat", "claude", claude)
	h.claudeFile(t, claude, said("user", "Look at the login.\nThe **Cookie** jar is `empty`."))
	h.chat(t, "codex chat", "codex", codex)
	write(t, h.rollout(codex), lines([]string{codexSaid("assistant", "Deleted the cookie file.")}))
	h.chat(t, "packed chat", "codex", packed)
	enc, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatal(err)
	}
	write(t, h.rollout(packed)+".zst", enc.EncodeAll(lines([]string{codexSaid("user", "Bake COOKIES today")}), nil))
	h.chat(t, "two conversations", "claude", first, second)
	h.claudeFile(t, first, said("assistant", "Rhubarb crumble it is."))
	h.claudeFile(t, second, said("user", "thanks"))

	tools := h.id()
	h.chat(t, "tool chat", "claude", tools)
	h.claudeFile(t, tools,
		`{"type":"assistant","uuid":"a1","message":{"content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"echo pineapple"}}]}}`,
		`{"type":"user","uuid":"u1","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"pineapple"}]}}`,
		`{"type":"user","uuid":"u2","message":{"content":"<local-command-stdout>pineapple</local-command-stdout>"}}`,
		`{"type":"assistant","uuid":"s1","isSidechain":true,"message":{"content":[{"type":"text","text":"pineapple"}]}}`,
	)
	write(t, filepath.Join(h.claude, "-some-repo", tools, "subagents", "agent-1.jsonl"), lines([]string{said("assistant", "pineapple")}))
	codexTools := h.id()
	h.chat(t, "codex tool chat", "codex", codexTools)
	write(t, h.rollout(codexTools), lines([]string{
		`{"type":"response_item","payload":{"type":"function_call","name":"shell","call_id":"c1","arguments":"{\"command\":\"echo pineapple\"}"}}`,
		`{"type":"response_item","payload":{"type":"function_call_output","call_id":"c1","output":"pineapple"}}`,
	}))

	greyed, broken := h.id(), h.id()
	h.chat(t, "greyed mango", "claude", greyed)
	h.chat(t, "broken mango", "codex", broken)
	write(t, h.rollout(broken)+".zst", []byte("not zstd"))

	twice := h.id()
	h.chat(t, "twice filed", "codex", twice)
	write(t, h.rollout(twice), lines([]string{codexSaid("user", "papaya from the active file")}))
	write(t, filepath.Join(h.codex, "archived_sessions", filepath.Base(h.rollout(twice))),
		lines([]string{codexSaid("user", "guava from the archived file")}))

	type hit struct{ Title, Match string }
	cookies := []hit{
		{"Cookie banner", ""},
		{"claude chat", "The **Cookie** jar is `empty`."},
		{"codex chat", "Deleted the cookie file."},
		{"packed chat", "Bake COOKIES today"},
	}
	all := []hit{
		{"Cookie banner", ""}, {"claude chat", ""}, {"codex chat", ""}, {"packed chat", ""},
		{"two conversations", ""}, {"tool chat", ""}, {"codex tool chat", ""},
		{"greyed mango", ""}, {"broken mango", ""}, {"twice filed", ""},
	}
	for _, tc := range []struct {
		name, search string
		want         []hit
	}{
		{"title and message hits keep the list order", "cookie", cookies},
		{"case and outer spaces", "  cOOkIe \t", cookies},
		{"earlier conversation", "crumble", []hit{{"two conversations", "Rhubarb crumble it is."}}},
		{"tool output and subagents", "pineapple", []hit{}},
		{"greyed and unreadable by title", "mango", []hit{{"greyed mango", ""}, {"broken mango", ""}}},
		{"active rollout of two", "papaya", []hit{{"twice filed", "papaya from the active file"}}},
		{"archived rollout of two", "guava", []hit{}},
		{"not a regexp", "c.okie", []hit{}},
		{"blank", "   ", all},
	} {
		list, err := h.h.Client.Sessions.Closed(context.Background(), tc.search)
		if err != nil {
			t.Fatal(err)
		}
		got := []hit{}
		for _, c := range list {
			got = append(got, hit{c.Title, c.Match})
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: search %q = %q, want %q", tc.name, tc.search, got, tc.want)
		}
	}
}
