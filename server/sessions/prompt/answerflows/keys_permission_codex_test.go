package prompt_test

import (
	"testing"

	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
)

// startCodexPermissionSession is a Codex session with its own conversation id,
// because the fake's control channel is named by it and these tests run in
// parallel.
func startCodexPermissionSession(t *testing.T) promptFixture {
	t.Helper()
	return fromPrompt(rigs.StartCodexPermissionSession(t))
}

func (f promptFixture) blockCodex(t *testing.T, command string) {
	t.Helper()
	f.fixture().BlockCodex(t, command)
}

func TestSessionKeys_CodexScreenDialogTakesYAndEsc(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		decision string
		want     func(wire.SessionInfo) bool
	}{
		"allow": {"allow", func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionWorking }},
		"deny":  {"deny", func(s wire.SessionInfo) bool { return s.Status.State != wire.SessionBlocked }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := startCodexPermissionSession(t)
			f.blockCodex(t, "rg foo")
			if res := f.permission(t, tc.decision, ""); res.Refused {
				t.Fatalf("%s = %+v", tc.decision, res)
			}
			waitForSession(f.ctx, t, f.h, f.evs, f.id, tc.want)
		})
	}
}

// Without a dialog gx can read, Esc is still sent but Allow has no key to
// press.
func TestSessionKeys_CodexUnreadableScreenDeniesButNeverApproves(t *testing.T) {
	t.Parallel()
	f := startCodexPermissionSession(t)
	// A dialog with no command under its title is not one gx answers.
	f.blockCodex(t, "")
	if res := f.permission(t, "allow", ""); !res.Refused || res.Reason != wire.ReasonNotApprovable {
		t.Fatalf("allow = %+v, want %s", res, wire.ReasonNotApprovable)
	}
	// The refused Allow sent no y: the fake is still blocked, and Esc ends it.
	if got := sessionSnapshotOf(t, f.designsFixture, f.id).Status.State; got != wire.SessionBlocked {
		t.Fatalf("state after the refusal = %s, want blocked", got)
	}
	if res := f.permission(t, "deny", ""); res.Refused {
		t.Fatalf("deny = %+v", res)
	}
}

func TestCodexPermissionCard_ScreenOnlyApprovalListsNoCardAndKeepsTheBanner(t *testing.T) {
	t.Parallel()
	f := startCodexPermissionSession(t)
	f.blockCodex(t, "rg foo")
	chat, err := f.h.Client.Sessions.Chat(f.ctx, f.id)
	if err != nil {
		t.Fatal(err)
	}
	if len(chat.Questions) != 0 {
		t.Errorf("questions = %+v, want none", chat.Questions)
	}
	if chat.Failure == nil || chat.Failure.Kind != wire.FailureKindBlocked {
		t.Errorf("failure = %+v, want the blocked banner", chat.Failure)
	}
}
