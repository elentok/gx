package fixturectl

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/testutil/claudefake"
	"github.com/elentok/gx/testutil/gxfixture/output"
)

func claudeFixture(t *testing.T) output.Output {
	t.Helper()
	c := output.ClaudeLoginOutput{StateDir: t.TempDir(), BinDir: t.TempDir()}
	c.ClockFile = filepath.Join(c.StateDir, "clock")
	if err := os.WriteFile(filepath.Join(c.BinDir, "claude"), nil, 0o755); err != nil {
		t.Fatal(err)
	}
	return output.Output{ClaudeLogin: &c}
}

func claudeState(t *testing.T, info output.Output) (got claudefake.State) {
	t.Helper()
	if err := claudefake.Edit(info.ClaudeLogin.StateDir, func(s *claudefake.State) { got = *s }); err != nil {
		t.Fatal(err)
	}
	return got
}

func signInIs(mode string) func(claudefake.State) bool {
	return func(s claudefake.State) bool { return s.SignIn == mode }
}

func apply(t *testing.T, info output.Output, action, value string) {
	t.Helper()
	if err := ApplyClaude(info, action, value); err != nil {
		t.Fatal(err)
	}
}

func TestClaudeLogin_ActionsRewriteTheFakeState(t *testing.T) {
	info := claudeFixture(t)
	steps := []struct {
		action, value string
		holds         func(claudefake.State) bool
	}{
		{"login", "ok", func(s claudefake.State) bool { return s.LoggedIn }},
		{"login", "logged-out", func(s claudefake.State) bool { return !s.LoggedIn }},
		{"keychain", "locked", func(s claudefake.State) bool { return s.KeychainExit == 36 }},
		{"keychain", "unlocked", func(s claudefake.State) bool { return s.KeychainExit == 0 }},
		{"auth-method", "api-key", func(s claudefake.State) bool { return s.AuthMethod == "api_key" }},
		{"auth-method", "claude.ai", func(s claudefake.State) bool { return s.AuthMethod == "claude.ai" }},
		{"api", "logged-out", func(s claudefake.State) bool { return s.API == claudefake.APILoggedOut }},
		{"api", "refresh-401", func(s claudefake.State) bool { return s.API == claudefake.APIRefresh401 }},
		{"api", "edge-403", func(s claudefake.State) bool { return s.API == claudefake.APIEdge403 }},
		{"api", "unreachable", func(s claudefake.State) bool { return s.API == claudefake.APIUnreach }},
		{"api", "save-refused", func(s claudefake.State) bool { return s.API == claudefake.APISaveRefuse }},
		{"api", "ok", func(s claudefake.State) bool { return s.API == claudefake.APIOK }},
		{"sign-in", "hold-link", signInIs(claudefake.SignInHoldLink)},
		{"sign-in", "hold-code", signInIs(claudefake.SignInHoldCode)},
		{"sign-in", "bad-code", signInIs(claudefake.SignInBadCode)},
		{"sign-in", "refused-code", func(s claudefake.State) bool {
			return s.SignIn == claudefake.SignInRefusedCode && s.SignInExitDelay == time.Second
		}},
		{"sign-in", "fail", signInIs(claudefake.SignInFail)},
		{"sign-in", "no-link", signInIs(claudefake.SignInNoLink)},
		{"sign-in", "ok", signInIs(claudefake.SignInOK)},
	}
	for _, step := range steps {
		apply(t, info, step.action, step.value)
		if got := claudeState(t, info); !step.holds(got) {
			t.Errorf("%s %s: state = %+v", step.action, step.value, got)
		}
	}
}

func TestClaudeLogin_MissingTakesClaudeOffPathUntilClaudeAI(t *testing.T) {
	info := claudeFixture(t)
	bin := filepath.Join(info.ClaudeLogin.BinDir, "claude")
	apply(t, info, "auth-method", "missing")
	apply(t, info, "auth-method", "missing")
	if _, err := os.Stat(bin); !os.IsNotExist(err) {
		t.Errorf("claude is still on PATH (err = %v)", err)
	}
	apply(t, info, "auth-method", "claude.ai")
	if _, err := os.Stat(bin); err != nil {
		t.Errorf("claude was not put back: %v", err)
	}
}

func TestClaudeLogin_AdvanceAddsUpAndLoginEndsCountsFromTheClock(t *testing.T) {
	info := claudeFixture(t)
	apply(t, info, "advance", "5m")
	apply(t, info, "advance", "48h")
	data, err := os.ReadFile(info.ClaudeLogin.ClockFile)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(data); got != "48h5m0s" {
		t.Errorf("clock file = %q, want 48h5m0s", got)
	}

	before := time.Now()
	apply(t, info, "login-ends", "10")
	ends := claudeState(t, info).LoginExpiresAt
	if ends == nil {
		t.Fatal("no expiry")
	}
	want := before.Add(48*time.Hour+5*time.Minute).AddDate(0, 0, 10)
	if diff := ends.Sub(want); diff < 0 || diff > time.Minute {
		t.Errorf("expiry = %s, want just after %s", ends, want)
	}
}

func TestClaudeLogin_RefusesABadCommand(t *testing.T) {
	info := claudeFixture(t)
	for _, c := range [][2]string{{"nope", "ok"}, {"login", "maybe"}, {"api", "hang"}, {"login-ends", "soon"}, {"advance", "5"}, {"keychain", ""}, {"sign-in", "maybe"}, {"sign-in", ""}, {"restart", "now"}} {
		err := ApplyClaude(info, c[0], c[1])
		if err == nil || !strings.Contains(err.Error(), ClaudeUsage) {
			t.Errorf("%q: err = %v, want the usage line", c, err)
		}
	}
	if err := ApplyClaude(output.Output{}, "login", "ok"); err == nil {
		t.Error("a fixture without a fake login was accepted")
	}
}
