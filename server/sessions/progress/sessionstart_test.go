package progress_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	wireprogress "github.com/elentok/gx/server/wire/progress"
	"github.com/elentok/gx/spendstore"
)

// stoppedChat is an Exited chat, so nothing but the test writes its record.
func stoppedChat(t *testing.T) chat {
	t.Helper()
	c := newChat(t)
	servertest.StopFakeSession(c.ctx, t, c.h, c.evs, c.id)
	return c
}

// declare saves the chat's harness and a list that declaring conversation made.
func (c chat) declare(t *testing.T, harnessName, declaring string) {
	t.Helper()
	meta := servertest.ReadMeta(t, c.h, c.id)
	meta["harness"] = harnessName
	meta["progress"] = wireprogress.ProgressList{Steps: items("a:current"), ConversationID: declaring}
	data, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(c.h.SessionsDir, c.id, "meta.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// sessionStart sends the event and waits for the server to have applied it.
func (c chat) sessionStart(t *testing.T, conversation, source string) {
	t.Helper()
	res, err := c.h.Client.Sessions.SessionStart(c.ctx, wireprogress.SessionStartRequest{ID: c.id, ConversationID: conversation, Source: source})
	if err != nil || res.Refused {
		t.Fatalf("session-start %s = %+v, %v", source, res, err)
	}
}

func TestProgress_SessionStart(t *testing.T) {
	t.Parallel()
	c := stoppedChat(t)
	for _, tc := range []struct {
		harness, declaring, event, source string
		removed                           bool
	}{
		{"claude", "old", "new", "clear", true},
		{"claude", "old", "new", "compact", false},
		{"claude", "old", "new", "resume", false},
		{"claude", "old", "new", "fork", false},
		{"claude", "old", "new", "startup", false},
		{"codex", "old", "new", "clear", true},
		{"codex", "old", "new", "startup", true},
		{"codex", "old", "new", "compact", false},
		{"codex", "old", "new", "resume", false},
		{"codex", "old", "new", "fork", false},

		// The declaring conversation's own event is late or repeated.
		{"claude", "new", "new", "clear", false},
		{"codex", "new", "new", "clear", false},
		{"codex", "new", "new", "startup", false},
		{"claude", "", "new", "clear", true},
		{"codex", "", "", "startup", true},

		{"claude", "old", "new", "", false},
		{"claude", "old", "new", "later", false},
		{"codex", "old", "new", "", false},
		{"codex", "old", "new", "later", false},
		{"agentfake", "old", "new", "clear", false},
	} {
		c.declare(t, tc.harness, tc.declaring)
		c.sessionStart(t, tc.event, tc.source)
		if got := c.list(t, c.id); (got == nil) != tc.removed {
			t.Errorf("%+v: list = %+v", tc, got)
		}
	}
}

// A chat that got a Session ticket is no longer a plain chat, and /clear still
// leaves its list out of date.
func TestProgress_SessionStartLinkedTicket(t *testing.T) {
	t.Parallel()
	c := stoppedChat(t)
	c.declare(t, "claude", "old")
	servertest.EditMeta(t, c.h, c.id, func(meta map[string]any) { meta["ticket"] = "demo:epic/01" })

	c.sessionStart(t, "new", "clear")

	if got := c.list(t, c.id); got != nil {
		t.Errorf("list = %+v, want none", got)
	}
	// The ticket was read: a report is now refused.
	res, err := c.h.Client.Sessions.FinishProgress(c.ctx, c.id)
	if err != nil || res.Reason != wire.ReasonSessionNotPlain {
		t.Errorf("finish = %+v, %v; want %s", res, err, wire.ReasonSessionNotPlain)
	}
}

func TestProgress_SessionStartEndsSmallTaskRun(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ harness, source string }{
		"claude clear": {"claude", "clear"},
		"codex new":    {"codex", "startup"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newChat(t)
			st := c.store(t)
			env := map[string]string{"CLAUDE_CODE_SESSION_ID": "old"}
			if out, err := cli(c.client, c.id, env, "start", "Build", "--small-task", "merge"); err != nil {
				t.Fatalf("start = %v, %s", err, out)
			}
			c.run(t, "step", "Build")
			run := c.lastRun(t, st)
			servertest.StopFakeSession(c.ctx, t, c.h, c.evs, c.id)
			servertest.EditMeta(t, c.h, c.id, func(meta map[string]any) { meta["harness"] = tc.harness })

			// Neither the exit nor the declaring conversation's own event ends it.
			c.sessionStart(t, "old", tc.source)
			if got := findRun(t, st, run.ID); got.Outcome != "" || !got.End.IsZero() {
				t.Errorf("run = %+v, want open", got)
			}

			c.sessionStart(t, "new", tc.source)
			if got := findRun(t, st, run.ID); got.Outcome != spendstore.SmallTaskStopped || got.End.IsZero() {
				t.Errorf("run = %+v, want stopped", got)
			}
			wantStretches(t, st, run.ID, "Build:closed")
		})
	}
}

func TestProgress_SessionStartClearThenCompact(t *testing.T) {
	t.Parallel()
	c := stoppedChat(t)
	c.declare(t, "claude", "old")
	c.sessionStart(t, "new", "clear")
	c.sessionStart(t, "new", "compact")
	if got := c.list(t, c.id); got != nil {
		t.Errorf("list = %+v, want none", got)
	}
}
