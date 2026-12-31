package sessions_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/sessions/chat/livereads"
	sessprompt "github.com/elentok/gx/server/sessions/prompt"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/closedchat"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/transcript"
	"github.com/klauspost/compress/zstd"
)

// chatRig starts more plain chats on the harness of a first one, so one closed
// list can hold several.
type chatRig struct {
	h   *servertest.Harness
	ctx context.Context
	evs <-chan wire.Event
}

// newChatRig returns the rig with its first chat, idle, named name.
func newChatRig(t *testing.T, name string) (chatRig, string, string) {
	t.Helper()
	h, ctx, evs, id, conv := idleChat(t, wire.CreateSessionRequest{Name: name})
	return chatRig{h: h, ctx: ctx, evs: evs}, id, conv
}

func (r chatRig) chat(t *testing.T, req wire.CreateSessionRequest) (string, string) {
	t.Helper()
	req.Project, req.Dir, req.Harness = "proj", t.TempDir(), string(agentfake.HarnessKind)
	res, err := r.h.Client.Sessions.Create(r.ctx, req)
	if err != nil || res.Session == nil {
		t.Fatalf("create = %+v, %v", res, err)
	}
	id := res.Session.ID
	conv, _ := readMeta(t, r.h, id)["conversation_id"].(string)
	waitForHolder(t, filepath.Join(r.h.SessionsDir, id))
	report(t, conv, agentfake.Control{State: "done"})
	r.waitState(t, id, wire.SessionIdle)
	return id, conv
}

func (r chatRig) waitState(t *testing.T, id, state string) {
	t.Helper()
	waitForSession(r.ctx, t, r.h, r.evs, id, func(s wire.SessionInfo) bool { return s.Status.State == state })
}

// move takes the session id from conversation from to conversation to.
func (r chatRig) move(t *testing.T, id, from, to string) {
	t.Helper()
	if err := agentfake.SendProgramControl(from, agentfake.Control{Action: agentfake.ActionConversation, ConversationID: to}); err != nil {
		t.Fatal(err)
	}
	if !servertest.Poll(10*time.Second, func() bool {
		_, err := conversations.Read(r.h.ConversationsDir, to)
		return err == nil && readMeta(t, r.h, id)["conversation_id"] == to
	}) {
		t.Fatalf("session %s never moved to conversation %s", id, to)
	}
}

func (r chatRig) claudeFile(t *testing.T, conv string, lines ...string) string {
	t.Helper()
	projects, err := harness.ClaudeProjectsDirIn([]string{"HOME=" + r.h.Env("HOME"), "CLAUDE_CONFIG_DIR=" + r.h.Env("CLAUDE_CONFIG_DIR")})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(projects, "-some-repo", conv+".jsonl")
	writeLines(t, path, []byte(strings.Join(lines, "\n")+"\n"))
	return path
}

func (r chatRig) codexHome() string {
	return cmp.Or(r.h.Env("CODEX_HOME"), filepath.Join(r.h.Env("HOME"), ".codex"))
}

func (r chatRig) transcript(t *testing.T, chatID string) wire.SessionChatResponse {
	t.Helper()
	got, err := r.h.Client.Sessions.ClosedTranscript(r.ctx, chatID)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func messageTexts(res wire.SessionChatResponse) []string {
	texts := []string{}
	for _, m := range res.Messages {
		texts = append(texts, m.Text)
	}
	return texts
}

func claudeSaid(uuid, text string) string {
	return fmt.Sprintf(`{"type":"user","uuid":%q,"timestamp":"2026-01-01T10:00:00Z","message":{"content":%q}}`, uuid, text)
}

func (r chatRig) stop(t *testing.T, id string) {
	t.Helper()
	stopFakeSession(r.ctx, t, r.h, r.evs, id)
}

func (r chatRig) closed(t *testing.T) []closedchat.Chat {
	t.Helper()
	got, err := r.h.Client.Sessions.Closed(r.ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func chatIDs(chats []closedchat.Chat) []string {
	ids := []string{}
	for _, c := range chats {
		ids = append(ids, c.ID)
	}
	return ids
}

func saveRecord(t *testing.T, r chatRig, rec conversations.Record) {
	t.Helper()
	if err := conversations.Save(r.h.ConversationsDir, rec); err != nil {
		t.Fatal(err)
	}
}

func writeLines(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestClosedChats_StoppedAndRemovedNewestFirst(t *testing.T) {
	t.Parallel()
	r, stopped, stoppedConv := newChatRig(t, "stopped one")
	removed, removedConv := r.chat(t, wire.CreateSessionRequest{Name: "removed one"})
	r.chat(t, wire.CreateSessionRequest{Name: "live one"})
	ticketed, _ := r.chat(t, wire.CreateSessionRequest{Ticket: "proj:epic/01"})
	flowed, _ := r.chat(t, wire.CreateSessionRequest{Name: "flow one"})
	editMeta(t, r.h, flowed, map[string]any{"flow": "triage", "flow_key": "proj"})
	once, onceConv := r.chat(t, wire.CreateSessionRequest{Name: "once ticketed"})
	r.stop(t, ticketed)
	r.stop(t, flowed)
	r.stop(t, once)
	removeChat(r.ctx, t, r.h, once, false)
	saveRecord(t, r, conversations.Record{ID: "older-" + onceConv, ChatID: onceConv, Ticket: "proj:epic/02"})
	r.stop(t, stopped)
	r.stop(t, removed)
	removedAt, removedDir := exitedAt(t, r.h, removed), readMeta(t, r.h, removed)["dir"].(string)
	removeChat(r.ctx, t, r.h, removed, false)
	if err := os.WriteFile(filepath.Join(r.h.ConversationsDir, "broken.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}

	got := r.closed(t)

	want := []closedchat.Chat{
		{ID: removedConv, Title: "removed one", State: closedchat.ChatStateRemoved, Dir: removedDir, ClosedAt: removedAt, Conversations: []string{removedConv}},
		{ID: stoppedConv, Title: "stopped one", State: closedchat.ChatStateStopped, Dir: readMeta(t, r.h, stopped)["dir"].(string), ClosedAt: exitedAt(t, r.h, stopped), Conversations: []string{stoppedConv}},
	}
	for i := range want {
		want[i].Project, want[i].Harness, want[i].Reason = "proj", string(agentfake.HarnessKind), closedchat.NoConversationReason
		// The rig's ticket store has no proj.
		want[i].ProjectGone = true
	}
	if len(got) != len(want) {
		t.Fatalf("closed = %+v, want %+v", got, want)
	}
	for i, c := range got {
		at := c.ClosedAt
		c.ClosedAt = want[i].ClosedAt
		if !at.Equal(want[i].ClosedAt) || !reflect.DeepEqual(c, want[i]) {
			t.Errorf("row %d = %+v closed at %v, want %+v", i, c, at, want[i])
		}
	}
}

func TestClosedChats_ConversationBelongsToItsLastChat(t *testing.T) {
	t.Parallel()
	r, first, firstConv := newChatRig(t, "first")
	// first moves to a second conversation, so it is one chat with two.
	secondConv := agentfake.NewConversationID(t)
	r.move(t, first, firstConv, secondConv)
	emptied, emptiedConv := r.chat(t, wire.CreateSessionRequest{Name: "emptied"})
	taker, takerConv := r.chat(t, wire.CreateSessionRequest{Name: "taker"})
	r.stop(t, emptied)
	r.move(t, taker, takerConv, emptiedConv)
	r.stop(t, taker)
	r.stop(t, first)

	got := r.closed(t)

	if !slices.Equal(chatIDs(got), []string{firstConv, takerConv}) {
		t.Fatalf("closed = %+v, want first then taker, and no emptied chat", got)
	}
	if want := []string{firstConv, secondConv}; !slices.Equal(got[0].Conversations, want) {
		t.Errorf("first conversations = %v, want %v", got[0].Conversations, want)
	}
	if want := []string{takerConv, emptiedConv}; !slices.Equal(got[1].Conversations, want) {
		t.Errorf("taker conversations = %v, want %v", got[1].Conversations, want)
	}
}

func TestClosedChats_RemovedChatKeepsItsOlderConversation(t *testing.T) {
	t.Parallel()
	r, removed, firstConv := newChatRig(t, "removed one")
	secondConv := agentfake.NewConversationID(t)
	r.move(t, removed, firstConv, secondConv)
	r.stop(t, removed)
	removeChat(r.ctx, t, r.h, removed, false)
	taker, takerConv := r.chat(t, wire.CreateSessionRequest{Name: "taker"})
	r.move(t, taker, takerConv, secondConv)
	// The target already had a record, so move can return before the takeover.
	if !servertest.Poll(10*time.Second, func() bool {
		rec, err := conversations.Read(r.h.ConversationsDir, secondConv)
		return err == nil && rec.ChatID == takerConv
	}) {
		t.Fatal("the taker never took the second conversation")
	}
	r.claudeFile(t, firstConv, claudeSaid("u1", "from the first"))
	got := r.closed(t)
	if !slices.Equal(chatIDs(got), []string{firstConv}) || !slices.Equal(got[0].Conversations, []string{firstConv}) {
		t.Fatalf("closed = %+v, want the removed chat with its first conversation", got)
	}
	if texts := messageTexts(r.transcript(t, firstConv)); !slices.Equal(texts, []string{"from the first"}) {
		t.Errorf("transcript = %q", texts)
	}
	registerProj(t, r.h)
	_, meta := restoreRemoved(r.ctx, t, r.h, wire.SessionResumeRequest{ID: firstConv})
	if meta["conversation_id"] != firstConv {
		t.Errorf("restored conversation = %v, want %s", meta["conversation_id"], firstConv)
	}
}

func TestClosedChats_ReasonOnlyWithoutAConversationFile(t *testing.T) {
	t.Parallel()
	r, claude, claudeConv := newChatRig(t, "claude")
	compressed, compressedConv := r.chat(t, wire.CreateSessionRequest{Name: "compressed"})
	archived, archivedConv := r.chat(t, wire.CreateSessionRequest{Name: "archived"})
	missing, missingConv := r.chat(t, wire.CreateSessionRequest{Name: "missing"})
	for _, id := range []string{claude, compressed, archived, missing} {
		r.stop(t, id)
	}
	editMeta(t, r.h, compressed, map[string]any{"harness": "codex"})
	editMeta(t, r.h, archived, map[string]any{"harness": "codex"})
	projects, err := harness.ClaudeProjectsDirIn([]string{"HOME=" + r.h.Env("HOME"), "CLAUDE_CONFIG_DIR=" + r.h.Env("CLAUDE_CONFIG_DIR")})
	if err != nil {
		t.Fatal(err)
	}
	writeLines(t, filepath.Join(projects, "-some-repo", claudeConv+".jsonl"), nil)
	codex := r.codexHome()
	writeLines(t, filepath.Join(codex, "sessions", "2026", "01", "02", "rollout-2026-01-02T03-04-05-"+compressedConv+".jsonl.zst"), nil)
	writeLines(t, filepath.Join(codex, "archived_sessions", "rollout-2026-01-02T03-04-05-"+archivedConv+".jsonl"), nil)

	reasons := map[string]string{}
	for _, c := range r.closed(t) {
		reasons[c.ID] = c.Reason
	}

	want := map[string]string{claudeConv: "", compressedConv: "", archivedConv: "", missingConv: closedchat.NoConversationReason}
	if !maps.Equal(reasons, want) {
		t.Errorf("reasons = %v, want %v", reasons, want)
	}
}

func TestClosedTranscript_WholeChatUntilItsFilesAreGone(t *testing.T) {
	t.Parallel()
	r, id, firstConv := newChatRig(t, "two conversations")
	secondConv := agentfake.NewConversationID(t)
	r.move(t, id, firstConv, secondConv)
	// More than the live chat's cap.
	var said []string
	want := []string{}
	for i := range 301 {
		said = append(said, claudeSaid(fmt.Sprintf("u%d", i), fmt.Sprintf("first %d", i)))
		want = append(want, fmt.Sprintf("first %d", i))
	}
	first := r.claudeFile(t, firstConv, said...)
	second := r.claudeFile(t, secondConv, claudeSaid("u0", "second"),
		`{"type":"assistant","uuid":"a","message":{"content":[{"type":"tool_use","id":"toolu_1","name":"Agent","input":{"description":"look"}}]}}`)
	want = append(want, "New conversation", "second", "")
	r.stop(t, id)

	check := func(state string) {
		t.Helper()
		got := r.transcript(t, firstConv)
		if texts := messageTexts(got); !slices.Equal(texts, want) {
			t.Fatalf("%s: texts = %q, want %q", state, texts, want)
		}
		brk := got.Messages[301]
		if brk.Kind != transcript.ChatKindConversation || brk.Role != "" || !brk.At.IsZero() {
			t.Errorf("%s: break = %+v", state, brk)
		}
		ids := map[string]bool{}
		for _, m := range got.Messages {
			ids[m.ID] = true
		}
		if len(ids) != len(want) {
			t.Errorf("%s: %d unique ids, want %d", state, len(ids), len(want))
		}
		if calls := got.Messages[303].SubagentCalls; len(calls) != 1 || calls[0].State != wire.SubagentCallNoRecord {
			t.Errorf("%s: subagent calls = %+v, want one with no record", state, calls)
		}
		if got.Truncated || got.Next != nil || len(got.Questions) != 0 {
			t.Errorf("%s: truncated=%v next=%v questions=%v, want a read-only whole", state, got.Truncated, got.Next, got.Questions)
		}
	}
	check("stopped")
	removeChat(r.ctx, t, r.h, id, false)
	check("removed")

	if err := os.Remove(first); err != nil {
		t.Fatal(err)
	}
	if texts := messageTexts(r.transcript(t, firstConv)); !slices.Equal(texts, []string{"second", ""}) {
		t.Errorf("without the first file: texts = %q, want the second conversation and no break", texts)
	}
	if err := os.Remove(second); err != nil {
		t.Fatal(err)
	}
	_, err := r.h.Client.Sessions.ClosedTranscript(r.ctx, firstConv)
	var se *apiclient.StatusError
	if !errors.As(err, &se) || se.Code != http.StatusNotFound {
		t.Errorf("without any file: err = %v, want not found", err)
	}
}

func TestClosedTranscript_CodexPlainAndCompressed(t *testing.T) {
	t.Parallel()
	r, plain, _ := newChatRig(t, "plain")
	packed, _ := r.chat(t, wire.CreateSessionRequest{Name: "packed"})
	enc, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		session, conv, suffix string
		pack                  func([]byte) []byte
	}{
		{plain, "01900000-0000-7000-8000-000000000001", ".jsonl", func(b []byte) []byte { return b }},
		{packed, "01900000-0000-7000-8000-000000000002", ".jsonl.zst", func(b []byte) []byte { return enc.EncodeAll(b, nil) }},
	} {
		r.stop(t, c.session)
		editMeta(t, r.h, c.session, map[string]any{"harness": "codex", "conversation_id": c.conv})
		line := `{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"hello"}]}}` + "\n"
		writeLines(t, filepath.Join(r.codexHome(), "sessions", "2026", "01", "02", "rollout-2026-01-02T03-04-05-"+c.conv+c.suffix), c.pack([]byte(line)))

		// The session now holds another conversation, which names its chat.
		if texts := messageTexts(r.transcript(t, c.conv)); !slices.Equal(texts, []string{"hello"}) {
			t.Errorf("%s: texts = %q, want hello", c.suffix, texts)
		}
	}
}

func TestListSessions_StoredTriageSessionIsListed(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	dir := filepath.Join(root, "abcdef")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	meta := `{"id":"abcdef","flow":"triage","flow_key":"proj"}`
	if err := os.WriteFile(filepath.Join(dir, "meta.json"), []byte(meta), 0o600); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.DiscardHandler)
	c := chat.New(chat.Deps{Log: log})
	mg := sessions.NewManager(sessions.ManagerDeps{
		Cfg: sessions.SessionsConfig{SessionsDir: root}, Log: log,
		Chat: c, Reads: livereads.New(livereads.Deps{Chat: c}),
		Prompter: sessprompt.New(sessprompt.Deps{Log: log}),
	})

	got, err := mg.ListSessions()

	if err != nil || len(got) != 1 || got[0].ID != "abcdef" || got[0].Flow != string(tickets.FlowTriage) || got[0].FlowKey != "proj" {
		t.Errorf("sessions = %+v, err = %v, want the triage session of proj", got, err)
	}
}
