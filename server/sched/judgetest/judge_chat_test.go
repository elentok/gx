package judgetest_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/runnerfake"
)

// ptyHosted answers to "pty": only a PTY run has a Queue agent chat.
type ptyHosted struct{ *servertest.HeadlessFake }

func (ptyHosted) Name() string { return "pty" }

// writeAgentSession writes the agent dir a PTY runner keeps: gx's start id in
// the meta, and the id Codex gave itself as the hook saves it.
func writeAgentSession(t *testing.T, stateDir, startID, codexID, cwd string) {
	t.Helper()
	dir := filepath.Join(nativerunner.AgentsRoot(stateDir, "proj"), judgeLabel)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	meta, err := json.Marshal(nativerunner.Meta{Runner: "pty", Label: judgeLabel, SessionID: startID, Cwd: cwd, Harness: "codex"})
	if err != nil {
		t.Fatal(err)
	}
	saved := fmt.Sprintf(`{"session_id":%q}`, codexID)
	for name, data := range map[string][]byte{nativerunner.MetaFile: meta, harness.CodexSessionFile: []byte(saved)} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestJudgeChat_CodexReadsTheJudgeHome(t *testing.T) {
	t.Parallel()
	const codexID = "019a0000-0000-7000-8000-000000000001"
	_, setup := withCodexLogin(t, true)
	// The plain fake cannot reattach, so a restart would not reclaim the run.
	reattachable := func(f *runnerfake.Runner, c *server.Config) {
		live := servertest.NewHeadlessFake(nativerunner.VerdictLive)
		live.Runner = f
		servertest.WithRunner(ptyHosted{live})(c)
	}
	h, fake, _ := queueJudge(t, "codex", "unknown", setup, reattachable)
	awaitJudgeRun(t, h, fake, 1)
	start := fake.StartOptions(judgeLabel)[0]
	writeJudgeRollout(t, start, codexID, 1)
	rollout := filepath.Join(harness.LookupEnv(start.Env, "CODEX_HOME"), "sessions", "rollout-"+codexID+".jsonl")
	f, err := os.OpenFile(rollout, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := fmt.Fprintf(f, `{"type":"response_item","timestamp":%q,"ordinal":1,"payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"judge says hi"}]}}`+"\n", time.Now().Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	writeAgentSession(t, h.StateDir, h.Server.Runs()[0].Session.SessionID, codexID, start.Cwd)

	awaitChat := func(when string) {
		t.Helper()
		var chat wire.SessionChatResponse
		var err error
		defer func() {
			if t.Failed() {
				t.Logf("%s: chat = %+v, %v", when, chat, err)
			}
		}()
		servertest.WaitFor(t, 10*time.Second, "the judge's message in the chat "+when, func() bool {
			chat, err = h.Client.Sessions.Chat(context.Background(), queue.AgentID("proj:epic-a/01"))
			return err == nil && slices.ContainsFunc(chat.Messages, func(m wire.SessionChatMessage) bool {
				return strings.Contains(m.Text, "judge says hi")
			})
		})
	}
	awaitChat("while it runs")
	h.Restart(t)
	awaitChat("after a restart")
}
