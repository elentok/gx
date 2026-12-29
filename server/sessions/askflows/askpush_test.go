package askflows_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/ralphloop/notify"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil/agentfake"
)

// pushRig is an ask fixture whose server chats to a recording Slack hook.
type pushRig struct {
	f       askFixture
	chat    *rigs.SlackHook
	started int
	gate    string
}

func startPushRig(t *testing.T, link *wire.LinkSessionRequest, seed func(gate string)) *pushRig {
	t.Helper()
	return startPushRigAs(t, wire.CreateSessionRequest{}, link, seed)
}

// startPushRigAs is startPushRig with the session made from create.
func startPushRigAs(t *testing.T, create wire.CreateSessionRequest, link *wire.LinkSessionRequest, seed func(gate string)) *pushRig {
	t.Helper()
	chat := rigs.NewSlackHook(t)
	gate := filepath.Join(t.TempDir(), "gate.json")
	if seed != nil {
		seed(gate)
	}
	f := startAskFixtureAs(t, create, link, func(c *server.Config) {
		c.Chat = notify.ServerChatConfig{SlackWebhookURL: chat.URL, GateStatePath: gate, FlushInterval: servertest.FlushInterval}
	})
	return &pushRig{f: f, chat: chat, started: chat.WaitStarted(t), gate: gate}
}

// questions waits out the chat flush and returns the Question posts.
func (r *pushRig) questions() int {
	time.Sleep(10 * servertest.FlushInterval) // negative wait: no event marks the chat flush
	return r.posted()
}

// waitQuestion waits for the first Question post.
func (r *pushRig) waitQuestion(t *testing.T) {
	t.Helper()
	servertest.WaitFor(t, 10*time.Second, "the question push", func() bool { return r.posted() > 0 })
}

// posted counts the Question posts received so far.
func (r *pushRig) posted() int {
	n := 0
	for _, p := range r.chat.PostsFrom(r.started) {
		n += strings.Count(p, "❓ Question")
	}
	return n
}

// blockOn reports Blocked on waitingFor over rows and waits for the status.
func (r *pushRig) blockOn(t *testing.T, waitingFor string, rows []string) {
	t.Helper()
	r.f.block(t, waitingFor, rows)
	r.f.waitDialog(t, waitingFor)
}

// Large: a push sent too early or twice shows only with the real status watcher and chat flush.
func TestChatQuestionPush_LateDialogCardSendsOnePush(t *testing.T) {
	t.Parallel()
	r := startPushRig(t, nil, nil)
	rows := agentfake.AskDialogRows("Which color?", "red", "blue")
	r.blockOn(t, colorDialogTitle, []string{"thinking"})
	if got := r.questions(); got != 0 {
		t.Fatalf("Question pushes before the dialog = %d, want none", got)
	}
	redraw := agentfake.Control{Action: agentfake.ActionRedraw, Dialog: rows}
	if err := agentfake.SendTUIControl(r.f.home, r.f.conv, redraw); err != nil {
		t.Fatal(err)
	}
	if card := r.f.waitCard(t); card.Source != wire.CardSourceClaudeDialog {
		t.Fatalf("card = %+v, want a dialog card", card)
	}
	r.waitQuestion(t)
	// A new message in the same block.
	r.blockOn(t, "input needed", rows)
	r.blockOn(t, colorDialogTitle, rows)
	r.f.waitCard(t)
	if got := r.questions(); got != 1 {
		t.Errorf("Question pushes = %d, want 1", got)
	}
}

// Large: a new status message could push twice, or a new block push nothing; only real status changes of a live session show it.
func TestChatQuestionPush_PermissionCardPushesOncePerBlock(t *testing.T) {
	t.Parallel()
	r := startPushRig(t, nil, nil)
	rows := agentfake.BashPermissionDialog("ls")
	r.f.blockThenDraw(t)
	r.waitQuestion(t)
	// A new message in the same block moves the status time, not the block.
	r.blockOn(t, "input needed", rows)
	r.blockOn(t, "permission prompt", rows)
	r.f.waitCard(t)
	if got := r.questions(); got != 1 {
		t.Fatalf("Question pushes in one block = %d, want 1", got)
	}
	r.f.keys(t, "esc")
	servertest.WaitForSession(r.f.ctx, t, r.f.h, r.f.evs, r.f.id, func(s wire.SessionInfo) bool {
		return s.Status.State == wire.SessionIdle
	})
	r.blockOn(t, "permission prompt", rows)
	servertest.WaitFor(t, 10*time.Second, "the second block's push", func() bool { return r.posted() == 2 })
}

func TestChatQuestionPush_SameScreenQuestionPushesAgainInANewBlock(t *testing.T) {
	t.Parallel()
	r := startPushRig(t, nil, nil)
	rows := agentfake.AskDialogRows("Which color?", "red", "blue")
	r.blockOn(t, colorDialogTitle, rows)
	r.waitQuestion(t)
	r.f.keys(t, "esc")
	r.f.waitIdle(t)
	r.blockOn(t, colorDialogTitle, rows)
	servertest.WaitFor(t, 10*time.Second, "the second block's push", func() bool { return r.posted() == 2 })
}

// The hook registers the question before the session reports Blocked, and the
// push must not wait for that report.
// Large: the push could wait for a Blocked report and never go; only a real held hook request with no report shows it.
func TestChatQuestionPush_HeldDialogPushesWhenItRegisters(t *testing.T) {
	t.Parallel()
	r := startPushRig(t, nil, nil)
	ctx, cancel := context.WithCancel(r.f.ctx)
	done := make(chan struct{})
	t.Cleanup(func() { cancel(); <-done })
	go func() {
		defer close(done)
		_, _ = r.f.h.Client.Sessions.AskHold(ctx, ops.AskHookRequest{
			Session: r.f.id, ToolUseID: "toolu_ask",
			Questions: []ops.AskHookQuestion{{Question: "Which color?", Options: []ops.AskHookOption{{Label: "red"}}}},
		}, func() {})
	}()
	r.waitQuestion(t)
	if got := r.questions(); got != 1 {
		t.Errorf("Question pushes = %d, want 1", got)
	}
}

// Large: a restart could resend a question already pushed; only the real gate file and a live ask show it.
func TestChatQuestionPush_AMarkedCardIsNeverResent(t *testing.T) {
	t.Parallel()
	var id string
	r := startPushRig(t, nil, nil)
	id = r.f.id
	// What a restart leaves behind: the card's mark already on disk.
	if isNew, err := notify.MarkOnce(r.gate, "chat-question:"+id+":"+wire.CardSourceClaudeDialog+":toolu_ask"); err != nil || !isNew {
		t.Fatalf("seed mark = %v, %v", isNew, err)
	}
	r.f.ask(t)
	r.f.waitBlocked(t)
	if got := r.questions(); got != 0 {
		t.Errorf("Question pushes = %d, want none for a card already marked", got)
	}
}

// Large: a question already on screen could still be pushed; only the real server, a TUI focus report and a live ask show it.
func TestChatQuestionPush_NotSentWhileOpenOnScreen(t *testing.T) {
	t.Parallel()
	r := startPushRig(t, nil, nil)
	servertest.OpenTUI(r.f.ctx, t, r.f.h, "tui-1")
	servertest.ReportFocus(r.f.ctx, t, r.f.h, wire.FocusReport{Client: "tui-1", Focused: true, Session: r.f.id})
	r.f.ask(t)
	r.f.waitBlocked(t)
	if got := r.questions(); got != 0 {
		t.Errorf("Question pushes = %d, want none while open", got)
	}
}

// A Fix agent is not a plain chat: a question dialog on its screen lists a
// dialog card (here the hookless fallback's) but sends no Question push.
// Large: a Fix agent's dialog could send a Question push; only a real dialog card and chat flush show it.
func TestChatQuestionPush_FixSessionListsDialogCardAndSendsNoPush(t *testing.T) {
	t.Parallel()
	r := startPushRigAs(t, wire.CreateSessionRequest{FixOf: "proj"}, nil, nil)
	r.f.block(t, colorDialogTitle, agentfake.AskDialogRows("Which color?", "red", "blue"))
	r.f.waitBlocked(t)
	if card := r.f.waitCard(t); card.Source != wire.CardSourceClaudeDialog {
		t.Errorf("card source = %q, want %q", card.Source, wire.CardSourceClaudeDialog)
	}
	if got := r.questions(); got != 0 {
		t.Errorf("Question pushes = %d, want none", got)
	}
}

// Large: a Design session's question could be pushed by this path too; only a live ask and the real chat flush show it.
func TestChatQuestionPush_DesignSessionsSendNone(t *testing.T) {
	t.Parallel()
	for name, link := range map[string]wire.LinkSessionRequest{
		"design": {Ticket: "proj:map"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := startPushRig(t, &link, nil)
			r.f.ask(t)
			r.f.waitBlocked(t)
			if got := r.questions(); got != 0 {
				t.Errorf("Question pushes = %d, want none", got)
			}
		})
	}
}
