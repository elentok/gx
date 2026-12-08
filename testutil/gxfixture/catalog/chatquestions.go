package catalog

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/bgtx"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/transcript"
)

// ChatQuestionsShapes are the --shape names of the chat-questions scenario; the
// first is the default.
var ChatQuestionsShapes = []string{"round", "notice", "busy", "starting"}

const chatQuestionsPrompt = "Plan the upload retry with me. "

// ChatQuestionsScenario is the chat-questions scenario in the given shape: one
// plain chat with a Grilling round and a running background task. "round" has
// ended its turn, "notice" adds the resize notice, "busy" holds the turn, and
// "starting" has only the Person's first message, which gx still holds.
func ChatQuestionsScenario(shape string) (spec.Scenario, bool) {
	if !slices.Contains(ChatQuestionsShapes, shape) {
		return spec.Scenario{}, false
	}
	session := spec.SessionSpec{Project: project}
	if shape != "starting" {
		session.Prompt = chatQuestionsPrompt + agentfake.ChatSlowMarker
		session.BgTasks = 1
		session.BgSeed = func(now time.Time, p bgtx.Paths) bgtx.Seed {
			lines := bgtx.NewLines(now, p)
			bgtx.ChatQuestions(lines)
			return lines.Seed()
		}
	}
	return spec.Scenario{Chat: true, Sessions: []spec.SessionSpec{session},
		PostStart: func(env output.PostStartEnv) (*output.WorktreeDiffOutput, error) {
			return nil, finishChatQuestions(env, shape)
		}}, true
}

// finishChatQuestions puts the seeded chat into its shape.
func finishChatQuestions(env output.PostStartEnv, shape string) error {
	list, err := env.Sessions()
	if err != nil || len(list) != 1 {
		return fmt.Errorf("chat-questions: %d sessions, want 1: %v", len(list), err)
	}
	id, home := list[0].ID, filepath.Join(env.Root, "home")
	dir := filepath.Join(env.Root, "data", "gx", "sessions", id)
	meta, err := sessions.ReadMeta(dir)
	if err != nil {
		return err
	}
	if shape == "round" || shape == "notice" {
		if err := agentfake.SendTUIControl(home, meta.ConversationID, agentfake.Control{Action: agentfake.ActionShell}); err != nil {
			return err
		}
		if err := waitSession(env, "Working in the background", func(s wire.SessionInfo) bool {
			return s.Status.State == wire.SessionWorking && s.Status.Background
		}); err != nil {
			return err
		}
	}
	// Read again: the server may have written the meta since.
	if meta, err = sessions.ReadMeta(dir); err != nil {
		return err
	}
	meta.Notices = nil
	switch shape {
	case "notice":
		meta.Notices = []string{wire.SessionNoticeUntrustedRead}
	case "starting":
		path := transcript.PathIn(home, meta.Dir, meta.ConversationID)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := agentfake.AppendMessage(path, "user", chatQuestionsPrompt); err != nil {
			return err
		}
		meta.FirstPrompt = chatQuestionsPrompt
	}
	return sessions.WriteMeta(dir, meta)
}

// waitSession waits until ok holds for the scenario's one session.
func waitSession(env output.PostStartEnv, what string, ok func(wire.SessionInfo) bool) error {
	var list []wire.SessionInfo
	var err error
	if !testutil.Poll(30*time.Second, 100*time.Millisecond, func() bool {
		list, err = env.Sessions()
		return err == nil && len(list) == 1 && ok(list[0])
	}) {
		return fmt.Errorf("session never showed %s: %+v, %v", what, list, err)
	}
	return nil
}
