package notify

import (
	"strings"
	"testing"

	"github.com/elentok/gx/notifykind"
)

type recordingDesktop struct{ got []DesktopNote }

func (r *recordingDesktop) Show(n DesktopNote) { r.got = append(r.got, n) }

type recordingPush struct{ got []PushNote }

func (r *recordingPush) Send(n PushNote) { r.got = append(r.got, n) }

func TestTargetPage_IsItsOwnPathAndTag(t *testing.T) {
	t.Parallel()
	target := Target{Page: "/settings/claude"}
	if got := target.Path(); got != "/settings/claude" {
		t.Errorf("Path() = %q, want /settings/claude", got)
	}
	want := notifykind.ClaudeLogin + ":page:/settings/claude"
	if got := target.Tag(notifykind.ClaudeLogin); got != want {
		t.Errorf("Tag() = %q, want %q", got, want)
	}
}

func TestServerNoticeLink_ReachesOnlyTheChatSinks(t *testing.T) {
	t.Parallel()
	slackSrv, slackReqs := fakeSlackServer(t, 200)
	desktop, push, toast := &recordingDesktop{}, &recordingPush{}, &recordingToast{}
	chat := NewServerChat(ServerChatConfig{
		SlackWebhookURL: slackSrv.URL, GateStatePath: t.TempDir() + "/gate.json",
		Desktop: desktop, Push: push, WebToast: toast,
	})
	const link = "http://gx.test/#/settings/claude"

	chat.Notice(ServerNotice{Kind: "claude-logged-out", Emoji: "🔑", Title: "Claude is logged out", Detail: "details", Link: link})
	chat.Close() // flushes the queued batch

	if reqs := slackReqs(); len(reqs) != 1 || !strings.Contains(reqs[0].Text, link) {
		t.Errorf("slack = %+v, want one message with the link", reqs)
	}
	if len(desktop.got) != 1 || len(push.got) != 1 || len(toast.got) != 1 {
		t.Fatalf("desktop %d, push %d, toast %d notes, want one each", len(desktop.got), len(push.got), len(toast.got))
	}
	for channel, body := range map[string]string{"desktop": desktop.got[0].Body, "push": push.got[0].Body, "toast": toast.got[0].Body} {
		if !strings.Contains(body, "details") || strings.Contains(body, link) {
			t.Errorf("%s body = %q, want the detail without the link", channel, body)
		}
	}
}
