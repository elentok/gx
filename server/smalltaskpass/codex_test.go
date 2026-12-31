package smalltaskpass_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
)

func newCodexChat(t *testing.T) *chat {
	t.Helper()
	c := newChat(t)
	c.editMeta(t, map[string]any{"harness": "codex", "conversation_id": c.conv})
	return c
}

func (c *chat) rollout(conv string) string {
	home := c.h.Env("CODEX_HOME")
	if home == "" {
		home = filepath.Join(c.h.Env("HOME"), ".codex")
	}
	return filepath.Join(home, "sessions", "rollout-"+conv+".jsonl")
}

func (c *chat) writeCodex(t *testing.T, lines ...string) {
	t.Helper()
	c.lines = append(c.lines, lines...)
	servertest.WriteTranscript(t, c.rollout(c.conv), c.lines...)
}

func codexEvent(at time.Time, kind string) string {
	return fmt.Sprintf(`{"timestamp":%q,"type":"event_msg","payload":{"type":%q}}`, stamp(at), kind)
}

func codexMessage(at time.Time, role, text string) string {
	return fmt.Sprintf(`{"timestamp":%q,"type":"response_item","payload":{"type":"message","role":%q,"content":[{"type":"input_text","text":%q}]}}`,
		stamp(at), role, text)
}

const skillText = "<skill>\n<name>gx-small-task</name>\nBody.\n</skill>"

// record saves a conversation record of the chat of run id.
func (c *chat) record(t *testing.T, runID, conv, harness string) {
	t.Helper()
	err := conversations.Save(c.h.ConversationsDir, conversations.Record{
		ID: conv, ChatID: c.run(t, runID).ChatID, Harness: harness, LastUsedAt: time.Now(),
	})
	if err != nil {
		t.Fatal(err)
	}
}

func (c *chat) wantConversations(t *testing.T, id string, want ...string) {
	t.Helper()
	slices.Sort(want)
	if convs, err := c.st.SmallTaskConversations(id); err != nil || !slices.Equal(convs, want) {
		t.Errorf("conversations = %q, %v, want %q", convs, err, want)
	}
}

func TestPass_ACodexRunSpansTheDeclaringAndTheReportingTurn(t *testing.T) {
	t.Parallel()
	c := newCodexChat(t)
	began := time.Now().Add(-time.Minute)
	c.writeCodex(t,
		codexMessage(began.Add(-time.Hour), "user", "earlier"),
		codexEvent(began.Add(-2*time.Second), "task_started"),
		codexMessage(began.Add(-time.Second), "user", skillText),
		codexMessage(began, "user", "$gx-small-task go"),
		codexMessage(began.Add(time.Second), "user", "also this"),
	)
	id := c.start(t)
	c.finish(t)
	c.record(t, id, "older-conversation", "codex")
	c.setStatus(t, wire.SessionWorking)
	after := time.Now()
	c.writeCodex(t, codexMessage(after.Add(time.Second), "user", skillText))
	c.pass()
	wantUnmeasured(t, c.run(t, id))

	c.writeCodex(t, codexEvent(after.Add(2*time.Second), "task_complete"), codexMessage(after.Add(3*time.Second), "assistant", "ok"))
	c.pass()
	wantMeasured(t, c.run(t, id), began, after.Add(2*time.Second))
	c.wantConversations(t, id, c.conv, "older-conversation")
}

func TestPass_ALaterCodexTurnStartEndsTheTurn(t *testing.T) {
	t.Parallel()
	c := newCodexChat(t)
	began := time.Now().Add(-time.Minute)
	// No task_started: the start is the last message before the report.
	c.writeCodex(t, codexMessage(began, "user", "go"))
	id := c.start(t)
	c.finish(t)
	c.setStatus(t, wire.SessionWorking)
	after := time.Now()
	c.writeCodex(t,
		codexMessage(after.Add(time.Second), "assistant", "ok"),
		codexEvent(after.Add(time.Hour), "task_started"),
		codexEvent(after.Add(2*time.Hour), "task_complete"),
	)
	c.pass()
	wantMeasured(t, c.run(t, id), began, after.Add(time.Second))
}

func TestPass_AnAbortedCodexTurnEndsTheRun(t *testing.T) {
	t.Parallel()
	c := newCodexChat(t)
	began := time.Now().Add(-time.Minute)
	c.writeCodex(t, codexMessage(began, "user", "go"))
	id := c.start(t)
	c.finish(t)
	c.setStatus(t, wire.SessionWorking)
	after := time.Now()
	c.writeCodex(t, codexEvent(after.Add(time.Second), "turn_aborted"))
	c.pass()
	wantMeasured(t, c.run(t, id), began, after.Add(time.Second))
}

func TestPass_ACodexReadErrorWaitsForALaterPass(t *testing.T) {
	t.Parallel()
	c := newCodexChat(t)
	began := time.Now().Add(-time.Minute)
	id := c.start(t)
	c.finish(t)
	broken := c.rollout(c.conv) + ".zst"
	servertest.WriteTranscript(t, broken, "not zstd")
	c.pass()
	wantUnmeasured(t, c.run(t, id))

	if err := os.Remove(broken); err != nil {
		t.Fatal(err)
	}
	after := time.Now()
	c.writeCodex(t, codexMessage(began, "user", "go"), codexEvent(after.Add(time.Second), "task_complete"))
	c.pass()
	wantMeasured(t, c.run(t, id), began, after.Add(time.Second))
}

// Another conversation of the chat that is still on disk says nothing about the
// run whose own transcript is gone.
func TestPass_AGoneCodexRolloutKeepsTheReportTimes(t *testing.T) {
	t.Parallel()
	c := newCodexChat(t)
	id := c.start(t)
	c.finish(t)
	reported := c.run(t, id)
	c.record(t, id, "older-conversation", "codex")
	servertest.WriteTranscript(t, c.rollout("older-conversation"), codexMessage(reported.Start.Add(-time.Hour), "user", "go"))
	c.pass()
	wantMeasured(t, c.run(t, id), reported.Start, reported.End)
	wantNoValues(t, c.run(t, id))
}

func TestPass_AClaudeRunKeepsTheChatsRecordedConversations(t *testing.T) {
	t.Parallel()
	c := newChat(t)
	began := time.Now().Add(-time.Minute)
	c.write(t, person(began))
	id := c.start(t)
	c.finish(t)
	c.record(t, id, "older-conversation", "claude")
	after := time.Now()
	c.write(t, turnEnd(after.Add(time.Second)))
	c.pass()
	wantMeasured(t, c.run(t, id), began, after.Add(time.Second))
	c.wantConversations(t, id, c.conv, "older-conversation")
}
