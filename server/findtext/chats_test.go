package findtext_test

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/sessions/sessmeta"
	"github.com/elentok/gx/server/wire"
	wirefind "github.com/elentok/gx/server/wire/findtext"
)

// said is one line of a Claude conversation file.
func said(role, text string) string {
	return fmt.Sprintf(`{"type":%q,"uuid":"u","timestamp":"2026-01-01T10:00:00Z","message":{"content":[{"type":"text","text":%q}]}}`, role, text)
}

// codexSaid is one line of a Codex rollout.
func codexSaid(role, text string) string {
	kind := "input_text"
	if role == "assistant" {
		kind = "output_text"
	}
	return fmt.Sprintf(`{"type":"response_item","payload":{"type":"message","role":%q,"content":[{"type":%q,"text":%q}]}}`, role, kind, text)
}

func conversationID(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }

func claudeFile(projects, id string) string {
	return filepath.Join(projects, "-some-repo", id+".jsonl")
}

func codexFile(home, id string) string {
	return filepath.Join(home, "sessions", "2026", "01", "02", "rollout-2026-01-02T03-04-05-"+id+".jsonl")
}

func writeConversation(t *testing.T, path string, lines ...string) {
	t.Helper()
	var data string
	for _, l := range lines {
		data += l + "\n"
	}
	writeFile(t, path, data)
}

func age(t *testing.T, path string, at time.Time) {
	t.Helper()
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

func session(id, kind, name, conversation, state string) sessmeta.Meta {
	at := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	return sessmeta.Meta{
		ID: id, Harness: kind, Project: "alpha", Name: name, ConversationID: conversation,
		Status: wire.SessionStatus{State: state}, CreatedAt: at, StatusChangedAt: at,
	}
}

func TestFindText_FindsChatsAndDesigns(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	epicFile(t, store, "alpha", "quince-design", "map", "# Heading\n\nmap says tamarind")
	ticket(t, store, "alpha", "quince-design", "01", servertest.TicketOpts{})
	h := servertest.StartWithStore(t, store, func(c *server.Config) { c.WebAddr = "127.0.0.1:0" })
	env := []string{"HOME=" + h.Env("HOME"), "CLAUDE_CONFIG_DIR=" + h.Env("CLAUDE_CONFIG_DIR")}
	claude, err := harness.ClaudeProjectsDirIn(env)
	if err != nil {
		t.Fatal(err)
	}
	codex := cmp.Or(h.Env("CODEX_HOME"), filepath.Join(h.Env("HOME"), ".codex"))

	save := func(m sessmeta.Meta, at time.Time) {
		t.Helper()
		dir := filepath.Join(h.SessionsDir, m.ID)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := sessions.WriteMeta(dir, m); err != nil {
			t.Fatal(err)
		}
		age(t, filepath.Join(dir, "meta.json"), at)
	}
	record := func(r conversations.Record) {
		t.Helper()
		if err := conversations.Save(h.ConversationsDir, r); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	said1 := func(path string, at time.Time, lines ...string) {
		writeConversation(t, path, lines...)
		age(t, path, at)
	}

	running, stopped := conversationID(1), conversationID(2)
	said1(claudeFile(claude, running), old,
		said("user", "please add mango"),
		`{"type":"user","uuid":"t","timestamp":"2026-01-01T10:00:00Z","message":{"content":[{"type":"tool_result","tool_use_id":"x","content":"output says durian"}]}}`)
	said1(codexFile(codex, stopped), old, codexSaid("assistant", "I added guava"))
	save(session("s-running", "claude", "Kumquat chat", running, wire.SessionIdle), old)
	save(session("s-stopped", "codex", "Lychee chat", stopped, wire.SessionExited), old.Add(time.Hour))

	// One chat identity in two conversations and two sessions: the live session
	// opens, though the other changed last.
	first, second := conversationID(3), conversationID(4)
	said1(claudeFile(claude, first), old, said("user", "papaya first"))
	said1(claudeFile(claude, second), old, said("user", "papaya second"))
	live := session("s-live", "claude", "Twice", second, wire.SessionIdle)
	live.ChatID = first
	gone := session("s-gone", "claude", "Twice", first, wire.SessionExited)
	gone.ChatID = first
	gone.StatusChangedAt = gone.StatusChangedAt.Add(time.Hour)
	save(live, old)
	save(gone, old)
	record(conversations.Record{ID: first, ChatID: first, Harness: "claude", Kind: conversations.KindSession})

	// The map's conversation and a map ticket's, plus agents that are not read.
	mapConv, ticketConv := conversationID(5), conversationID(6)
	said1(claudeFile(claude, mapConv), old, said("assistant", "the map talk on rambutan"))
	said1(codexFile(codex, ticketConv), old, codexSaid("user", "the ticket talk on longan"))
	record(conversations.Record{ID: mapConv, Harness: "claude", Ticket: "alpha:quince-design", Design: true})
	record(conversations.Record{ID: ticketConv, Harness: "codex", Ticket: "alpha:quince-design/01", Design: true})

	queued, fix, triage := conversationID(7), conversationID(8), conversationID(9)
	for _, id := range []string{queued, fix, triage} {
		said1(claudeFile(claude, id), old, said("user", "secret starfruit"))
	}
	fixer := session("s-fix", "claude", "fix-alpha", fix, wire.SessionIdle)
	fixer.FixOf = "alpha"
	save(fixer, old)
	triager := session("s-triage", "claude", "triage", triage, wire.SessionIdle)
	triager.Flow = "triage"
	save(triager, old)

	// Name matches beat text matches, however old; each group is newest first.
	save(session("s-named", "claude", "persimmon old", "", wire.SessionExited), old)
	save(session("s-newer", "claude", "persimmon new", "", wire.SessionExited), old.Add(2*time.Hour))
	texted := conversationID(10)
	said1(claudeFile(claude, texted), old.Add(3*time.Hour), said("user", "about persimmon"))
	save(session("s-texted", "claude", "Other", texted, wire.SessionIdle), old)
	unnamed := session("s-unnamed", "claude", "", "", wire.SessionExited)
	unnamed.Ticket = "alpha:feijoa/01"
	save(unnamed, old)

	hs, err := h.Client.Handshake(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	base := servertest.WebBase(hs.WebURL)
	for query, want := range map[string][]string{
		"kumquat":          {"chat s-running Kumquat chat|"},
		"mango":            {"chat s-running Kumquat chat|please add mango"},
		"lychee":           {"chat s-stopped Lychee chat|"},
		"guava":            {"chat s-stopped Lychee chat|I added guava"},
		"durian":           {},
		"papaya first":     {"chat s-live Twice|papaya first"},
		"papaya":           {"chat s-live Twice|papaya first"},
		"quince":           {"design alpha:quince-design quince-design|"},
		"tamarind":         {"design alpha:quince-design quince-design|map says tamarind"},
		"rambutan":         {"design alpha:quince-design quince-design|the map talk on rambutan"},
		"longan":           {"design alpha:quince-design quince-design|the ticket talk on longan"},
		"secret starfruit": {},
		"persimmon":        {"chat s-newer persimmon new|", "chat s-named persimmon old|", "chat s-texted Other|about persimmon"},
		"feijoa":           {"chat s-unnamed alpha:feijoa/01|"},
	} {
		code, body := servertest.WebDo(t, h, http.MethodGet, base+"/v1/find-text/?q="+url.QueryEscape(query))
		var res wirefind.Result
		if err := json.Unmarshal([]byte(body), &res); err != nil {
			t.Fatalf("search %q = %d %s", query, code, body)
		}
		if got := rows(res); !slices.Equal(got, want) {
			t.Errorf("search %q = %q, want %q", query, got, want)
		}
	}
}
