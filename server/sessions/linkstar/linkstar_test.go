package linkstar_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/chatlink"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/transcript"
)

func TestMain(m *testing.M) {
	servertest.RunSessionProcesses()
	os.Exit(m.Run())
}

func TestStars_OutliveTheConversationOfAnExitedChat(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, conv := servertest.StartFakeSession(t, servertest.WithChatHarness(string(agentfake.HarnessKind)))
	dir, _ := servertest.ReadMeta(t, h, id)["dir"].(string)
	path := filepath.Join(h.Env("CLAUDE_CONFIG_DIR"), "projects", transcript.Slugify(dir), conv+".jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	line := `{"type":"user","uuid":"p","message":{"content":"[docs](https://docs.dev)"}}` + "\n"
	if err := os.WriteFile(path, []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	servertest.StopFakeSession(ctx, t, h, evs, id)

	// change stars or unstars the link and says whether that announced the chat.
	change := func(unstar bool) bool {
		t.Helper()
		call := h.Client.Sessions.StarLink
		if unstar {
			call = h.Client.Sessions.UnstarLink
		}
		before := seq(ctx, t, h)
		got, err := call(ctx, chatlink.StarRequest{ID: id, URL: "https://docs.dev"})
		if err != nil || got.Refused || got.Session == nil {
			t.Fatalf("unstar=%v = %+v, %v", unstar, got, err)
		}
		after := seq(ctx, t, h)
		if before == after {
			return false
		}
		replay, err := h.Client.Events(ctx, before)
		if err != nil {
			t.Fatal(err)
		}
		for ev := range replay {
			if ev.Type == wire.EventSessionChanged && ev.Address == id {
				return true
			}
			if ev.Seq >= after {
				return false
			}
		}
		t.Fatal("event stream ended early")
		return false
	}
	links := func() []chatlink.Link {
		t.Helper()
		chat, err := h.Client.Sessions.Chat(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return chat.Links
	}

	if !change(false) {
		t.Error("a star did not announce the chat")
	}
	if change(false) {
		t.Error("a second star announced the chat")
	}

	meta := servertest.ReadMeta(t, h, id)
	meta["conversation_id"] = "no-such-conversation"
	data, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h.SessionsDir, id, "meta.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	want := []chatlink.Link{{URL: "https://docs.dev", Label: "docs", Starred: true}}
	if got := links(); !reflect.DeepEqual(got, want) {
		t.Errorf("links with no transcript = %+v, want %+v", got, want)
	}

	if !change(true) {
		t.Error("an unstar did not announce the chat")
	}
	if got := links(); len(got) != 0 {
		t.Errorf("links after unstar = %+v, want none", got)
	}
	if change(true) {
		t.Error("an unstar with no star announced the chat")
	}

	got, err := h.Client.Sessions.StarLink(ctx, chatlink.StarRequest{ID: queue.AgentIDPrefix + "x", URL: "https://docs.dev"})
	if err != nil || got.Reason != wire.ReasonSessionQueue {
		t.Errorf("Queue agent star = %+v, %v; want %s", got, err, wire.ReasonSessionQueue)
	}
}

func seq(ctx context.Context, t *testing.T, h *servertest.Harness) uint64 {
	t.Helper()
	snap, err := h.Client.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return snap.Seq
}
