package sessions_test

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/agentfake"
)

// idleChat starts a named plain chat (or req) and waits for its first Idle, so
// no later status write races an edit of its meta.
func idleChat(t *testing.T, req wire.CreateSessionRequest) (*servertest.Harness, context.Context, <-chan wire.Event, string, string) {
	t.Helper()
	h, ctx, evs, id, conv := startFakeSessionWith(t, req)
	waitForHolder(t, filepath.Join(h.SessionsDir, id))
	report(t, conv, agentfake.Control{State: "done"})
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionIdle })
	return h, ctx, evs, id, conv
}

func editMeta(t *testing.T, h *servertest.Harness, id string, fields map[string]any) {
	t.Helper()
	meta := readMeta(t, h, id)
	maps.Copy(meta, fields)
	data, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h.SessionsDir, id, "meta.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func readRecord(t *testing.T, h *servertest.Harness, conv string) conversations.Record {
	t.Helper()
	r, err := conversations.Read(h.ConversationsDir, conv)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func exitedAt(t *testing.T, h *servertest.Harness, id string) time.Time {
	t.Helper()
	at, err := time.Parse(time.RFC3339Nano, readMeta(t, h, id)["status_changed_at"].(string))
	if err != nil {
		t.Fatal(err)
	}
	return at
}

func removeChat(ctx context.Context, t *testing.T, h *servertest.Harness, id string, yes bool) {
	t.Helper()
	res, err := h.Client.Sessions.RemoveMany(ctx, []string{id}, yes)
	if err != nil || len(res.Results) != 1 || res.Results[0].Refused() {
		t.Fatalf("remove = %+v, %v", res, err)
	}
}

func TestCloseRecord_StopAndSelfExit(t *testing.T) {
	t.Parallel()
	for name, end := range map[string]func(context.Context, *testing.T, *servertest.Harness, <-chan wire.Event, string, string){
		"stop": func(ctx context.Context, t *testing.T, h *servertest.Harness, evs <-chan wire.Event, id, _ string) {
			stopFakeSession(ctx, t, h, evs, id)
		},
		"self exit": func(ctx context.Context, t *testing.T, h *servertest.Harness, evs <-chan wire.Event, id, conv string) {
			if err := agentfake.SendProgramControl(conv, agentfake.Control{Action: agentfake.ActionExit}); err != nil {
				t.Fatal(err)
			}
			waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionExited })
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h, ctx, evs, id, conv := idleChat(t, wire.CreateSessionRequest{Name: "spike"})
			editMeta(t, h, id, map[string]any{
				"model": "m-1", "effort": "high", "tier": "light", "switched_by_hand": true,
				"linked_worktree": "/linked", "made_worktree": true,
			})
			end(ctx, t, h, evs, id, conv)

			got := readRecord(t, h, conv)
			if got.Closed == nil {
				t.Fatalf("record = %+v, want the closed fields", got)
			}
			at := exitedAt(t, h, id)
			want := conversations.Closed{
				PlainChat: true, At: got.Closed.At, Project: "proj", Name: "spike", HandNamed: true,
				Model: "m-1", Effort: "high", Tier: "light", SwitchedByHand: true,
				LinkedWorktree: "/linked", MadeWorktree: true,
			}
			if *got.Closed != want || !got.Closed.At.Equal(at) {
				t.Errorf("closed = %+v, want %+v at %v", *got.Closed, want, at)
			}
			if got.ChatID != conv || !got.LastUsedAt.Equal(at) || got.Dir == "" || got.Harness != string(agentfake.HarnessKind) {
				t.Errorf("record = %+v, want chat %s last used at %v, with dir and harness", got, conv, at)
			}
		})
	}
}

func TestCloseRecord_TicketSessionGetsNoPlainChatMark(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, conv := idleChat(t, wire.CreateSessionRequest{Ticket: "proj:epic/01"})
	stopFakeSession(ctx, t, h, evs, id)
	if got := readRecord(t, h, conv); got.Closed != nil || got.ChatID != conv {
		t.Errorf("record = %+v, want the chat identity and no closed fields", got)
	}
}

func TestCloseRecord_Remove(t *testing.T) {
	t.Parallel()
	t.Run("stopped keeps the exit time", func(t *testing.T) {
		t.Parallel()
		h, ctx, evs, id, conv := idleChat(t, wire.CreateSessionRequest{Name: "spike"})
		stopFakeSession(ctx, t, h, evs, id)
		at := exitedAt(t, h, id)
		editMeta(t, h, id, map[string]any{"name": "renamed"})

		removeChat(ctx, t, h, id, false)

		got := readRecord(t, h, conv)
		if got.Closed == nil || !got.Closed.At.Equal(at) || got.Closed.Name != "renamed" {
			t.Errorf("closed = %+v, want the current name and close time %v", got.Closed, at)
		}
	})
	t.Run("running", func(t *testing.T) {
		t.Parallel()
		h, ctx, _, id, conv := idleChat(t, wire.CreateSessionRequest{Name: "spike"})
		before := time.Now()

		removeChat(ctx, t, h, id, true)

		got := readRecord(t, h, conv)
		if got.Closed == nil || got.Closed.At.Before(before) || got.Closed.Name != "spike" {
			t.Errorf("closed = %+v, want a close after %v", got.Closed, before)
		}
	})
}

// moveChat has the fake report conversation next, as /clear or /resume does.
func moveChat(ctx context.Context, t *testing.T, h *servertest.Harness, evs <-chan wire.Event, id, from, next string) {
	t.Helper()
	if err := agentfake.SendProgramControl(from, agentfake.Control{Action: agentfake.ActionConversation, ConversationID: next}); err != nil {
		t.Fatal(err)
	}
	report(t, from, agentfake.Control{State: "idle"})
	waitForSession(ctx, t, h, evs, id, func(wire.SessionInfo) bool { return readMeta(t, h, id)["conversation_id"] == next })
}

func TestCloseRecord_OneChatAcrossConversations(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, first := idleChat(t, wire.CreateSessionRequest{})
	second := first + "-cleared"

	moveChat(ctx, t, h, evs, id, first, second)
	a, b := readRecord(t, h, first), readRecord(t, h, second)
	if a.ChatID != first || b.ChatID != first || !b.LastUsedAt.After(a.LastUsedAt) {
		t.Fatalf("records = %+v, %+v; want one chat %s, the new one last", a, b, first)
	}

	// The fake keeps reading the control pipe it started on.
	moveChat(ctx, t, h, evs, id, first, first)
	a, b = readRecord(t, h, first), readRecord(t, h, second)
	if a.ChatID != first || !a.LastUsedAt.After(b.LastUsedAt) {
		t.Errorf("records = %+v, %+v; want the first one last again", a, b)
	}
}

func TestCloseRecord_RemoveLeavesAConversationAnotherChatUsedLater(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, conv := idleChat(t, wire.CreateSessionRequest{})
	stopFakeSession(ctx, t, h, evs, id)

	res, err := h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir(), Harness: string(agentfake.HarnessKind)})
	if err != nil || res.Session == nil {
		t.Fatalf("create = %+v, %v", res, err)
	}
	other := res.Session.ID
	otherConv, _ := readMeta(t, h, other)["conversation_id"].(string)
	waitForHolder(t, filepath.Join(h.SessionsDir, other))
	moveChat(ctx, t, h, evs, other, otherConv, conv)

	removeChat(ctx, t, h, id, false)

	if got := readRecord(t, h, conv); got.ChatID != otherConv || got.Closed != nil {
		t.Errorf("record = %+v, want it to stay with chat %s", got, otherConv)
	}
}

func TestCloseRecord_FailedWritesBlockNeitherStopNorRemove(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, _ := idleChat(t, wire.CreateSessionRequest{})
	if err := os.RemoveAll(h.ConversationsDir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(h.ConversationsDir, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	stopFakeSession(ctx, t, h, evs, id)
	removeChat(ctx, t, h, id, false)

	if _, err := os.Stat(filepath.Join(h.SessionsDir, id)); !os.IsNotExist(err) {
		t.Errorf("state dir after remove: %v, want gone", err)
	}
	log, err := os.ReadFile(server.LogPath(h.StateDir))
	if err != nil || !strings.Contains(string(log), "record conversation") {
		t.Errorf("server log read %v, want the failed record write in it", err)
	}
}
