package catalog

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/transcript"
)

// longChatReplies is enough one-line messages to make the message box scroll,
// and few enough that the page loads them all at once.
const longChatReplies = 40

// longChatScenario is one chat with the prompt "hello" followed by numbered
// agent messages, for a check that must keep a scroll position. The session is
// launched without a prompt: the chat fake would answer it with its own reply.
func longChatScenario() scenario {
	return scenario{Chat: true,
		Sessions:  []spec.SessionSpec{{Project: project}},
		PostStart: writeLongChat,
	}
}

func writeLongChat(env output.PostStartEnv) (*output.WorktreeDiffOutput, error) {
	list, err := env.Sessions()
	if err != nil || len(list) != 1 {
		return nil, fmt.Errorf("long-chat: %d sessions, want 1: %v", len(list), err)
	}
	meta, err := sessions.ReadMeta(filepath.Join(env.Root, "data", "gx", "sessions", list[0].ID))
	if err != nil {
		return nil, err
	}
	path := transcript.PathIn(filepath.Join(env.Root, "home"), meta.Dir, meta.ConversationID)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	if err := agentfake.AppendMessage(path, "user", "hello"); err != nil {
		return nil, err
	}
	for i := 1; i <= longChatReplies; i++ {
		text := []map[string]any{{"type": "text", "text": fmt.Sprintf("Reply %02d", i)}}
		if err := agentfake.AppendMessage(path, "assistant", text); err != nil {
			return nil, err
		}
	}
	return nil, nil
}
