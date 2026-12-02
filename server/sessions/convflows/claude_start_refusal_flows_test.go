package convflows_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
	loginwire "github.com/elentok/gx/server/wire/claudelogin"
	"github.com/elentok/gx/testutil/claudefake"
)

func TestClaudeStartRefusalFlows(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		block  func(*claudefake.State)
		state  claudeauth.State
		reason string
	}{
		{"logged out", logOutClaude, claudeauth.StateLoggedOut, loginwire.ReasonClaudeLoggedOut},
		{"keychain locked", lockKeychain, claudeauth.StateLocked, loginwire.ReasonClaudeKeychainLocked},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fake := claudefake.New(t)
			f := rigs.StartPromptSessionWith(t, 5*time.Second, servertest.WithClaudeLogin(fake), servertest.WithChatHarness("claude"))
			waitClaudeLogin(t, f.H, claudeauth.StateLoggedIn)
			fake.Update(c.block)
			waitClaudeLogin(t, f.H, c.state)

			mark, err := f.H.Client.Sessions.MarkActionable(f.Ctx, wire.MarkActionableRequest{ID: f.ID, Reason: "next", Action: []string{"/clear", "/gx-design map"}})
			if err != nil || mark.Refused {
				t.Fatalf("mark actionable = %+v, %v", mark, err)
			}
			// The login only gates the claude harness, which the fake program is not.
			dir := filepath.Join(f.H.SessionsDir, f.ID)
			setHarness(t, dir, "claude")
			// Only a chat reader derives a design Continue, so write it.
			before := readSessionMeta(t, dir)
			before.Actionable.DesignContinue = true
			if err := sessions.WriteMeta(dir, before); err != nil {
				t.Fatal(err)
			}

			check := func(entry string, res wire.SessionResult, err error) {
				t.Helper()
				if err != nil || !res.Refused || res.Reason != c.reason {
					t.Errorf("%s = %+v, %v; want refusal %s", entry, res, err, c.reason)
				}
				after := readSessionMeta(t, dir)
				if after.Run != before.Run || after.Actionable.Reason != before.Actionable.Reason || !after.Actionable.DesignContinue {
					t.Errorf("%s: run %d actionable %+v, want run %d and the Actionable kept", entry, after.Run, after.Actionable, before.Run)
				}
			}

			res, err := f.H.Client.Sessions.Switch(f.Ctx, wire.SessionSwitchRequest{ID: f.ID, Model: "opus"})
			check("switch", res, err)
			res, err = f.H.Client.Sessions.Prompt(f.Ctx, wire.SessionPromptRequest{ID: f.ID, Continue: true})
			check("prompt continue", res, err)
			run, err := f.H.Client.Sessions.RunAction(f.Ctx, f.ID)
			check("run action", run, err)

			if res := f.Prompt(t, "still here"); res.Refused {
				t.Errorf("typed message = %+v, want sent", res)
			}

			setHarness(t, dir, "codex")
			res, err = f.H.Client.Sessions.Switch(f.Ctx, wire.SessionSwitchRequest{ID: f.ID, Model: "gpt"})
			if res.Reason == c.reason {
				t.Errorf("codex switch = %+v, %v; want no login refusal", res, err)
			}
		})
	}
}

func readSessionMeta(t *testing.T, dir string) sessions.Meta {
	t.Helper()
	meta, err := sessions.ReadMeta(dir)
	if err != nil {
		t.Fatal(err)
	}
	return meta
}

func setHarness(t *testing.T, dir, name string) {
	t.Helper()
	meta := readSessionMeta(t, dir)
	meta.Harness = name
	if err := sessions.WriteMeta(dir, meta); err != nil {
		t.Fatal(err)
	}
}
