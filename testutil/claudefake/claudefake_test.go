package claudefake_test

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/testutil/claudefake"
)

func TestMain(m *testing.M) {
	claudefake.Warm()
	os.Exit(m.Run())
}

// run starts one of the built fakes with only env, and returns stdout and the
// exit code.
func run(t *testing.T, f *claudefake.Fake, env []string, program string, args ...string) (string, int) {
	t.Helper()
	path, err := f.LookPath(program)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(path, args...)
	// Never nil: that would inherit this process's environment.
	cmd.Env = append([]string{}, env...)
	out, err := cmd.Output()
	if err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			return string(out), exit.ExitCode()
		}
		t.Fatal(err)
	}
	return string(out), 0
}

func authStatus(t *testing.T, f *claudefake.Fake, env []string) (map[string]any, int) {
	t.Helper()
	out, code := run(t, f, env, "claude", "auth", "status", "--json")
	var status map[string]any
	if err := json.Unmarshal([]byte(out), &status); err != nil {
		t.Fatalf("auth status printed %q: %v", out, err)
	}
	return status, code
}

func TestClaudeFakeAuthStatus_PrintsTheState(t *testing.T) {
	t.Parallel()
	expires := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	tests := []struct {
		name string
		edit func(*claudefake.State)
		want map[string]any
		code int
	}{
		{"new state", func(*claudefake.State) {}, map[string]any{
			"loggedIn": true, "authMethod": "claude.ai", "loginExpiresAt": nil,
			"email": "dev@example.com", "subscriptionType": "max",
		}, 0},
		{"every field set", func(s *claudefake.State) {
			s.AuthMethod, s.Email, s.SubscriptionType = "console", "a@example.com", "pro"
			s.LoginExpiresAt = &expires
		}, map[string]any{
			"loggedIn": true, "authMethod": "console", "loginExpiresAt": "2030-01-02T03:04:05Z",
			"email": "a@example.com", "subscriptionType": "pro",
		}, 0},
		{"logged out", func(s *claudefake.State) {
			s.LoggedIn = false
			s.LoginExpiresAt = &expires
		}, map[string]any{
			"loggedIn": false, "authMethod": "none", "loginExpiresAt": nil,
			"email": "", "subscriptionType": "",
		}, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := claudefake.New(t)
			f.Update(tc.edit)
			got, code := authStatus(t, f, f.Env())
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("auth status = %v, want %v", got, tc.want)
			}
			if code != tc.code {
				t.Errorf("exit = %d, want %d", code, tc.code)
			}
		})
	}
}

func TestClaudeFakeAuthStatus_StatusFailsPrintsTextThatIsNotJSON(t *testing.T) {
	t.Parallel()
	f := claudefake.New(t)
	f.Update(func(s *claudefake.State) { s.StatusFails = true })
	out, code := run(t, f, f.Env(), "claude", "auth", "status", "--json")
	if out == "" || json.Valid([]byte(out)) {
		t.Errorf("auth status printed %q, want text that is not JSON", out)
	}
	if code != 0 {
		t.Errorf("exit = %d, want 0 while logged in", code)
	}
}

func TestClaudeFakeSecurity_ShowKeychainInfoExitsWithTheSetCode(t *testing.T) {
	t.Parallel()
	f := claudefake.New(t)
	for _, want := range []int{0, 36, 152} {
		f.Update(func(s *claudefake.State) { s.KeychainExit = want })
		if _, code := run(t, f, f.Env(), "security", "show-keychain-info", "login.keychain"); code != want {
			t.Errorf("exit = %d, want %d", code, want)
		}
	}
}

func TestClaudeFakeUnsetEnv_ReportsAnAPIKeyLoginAndAnUnlockedKeychain(t *testing.T) {
	t.Parallel()
	f := claudefake.New(t)
	f.Update(func(s *claudefake.State) { s.LoggedIn, s.KeychainExit = false, 36 })
	got, code := authStatus(t, f, nil)
	if want := map[string]any{"loggedIn": true, "authMethod": "api_key"}; !reflect.DeepEqual(got, want) || code != 0 {
		t.Errorf("auth status = %v exit %d, want %v exit 0", got, code, want)
	}
	if _, code := run(t, f, nil, "security", "show-keychain-info"); code != 0 {
		t.Errorf("security exit = %d, want 0", code)
	}
	if calls := f.Calls(); len(calls) != 0 {
		t.Errorf("calls = %v, want none without the env var", calls)
	}
}

func TestClaudeFakeCalls_LogsBothProgramsWithTheirArgs(t *testing.T) {
	t.Parallel()
	f := claudefake.New(t)
	before := time.Now()
	run(t, f, f.Env(), "security", "show-keychain-info", "login.keychain")
	run(t, f, f.Env(), "claude", "auth", "status", "--json")
	run(t, f, f.Env(), "claude", "--version")

	var got [][]string
	for _, c := range f.Calls() {
		got = append(got, append([]string{c.Program}, c.Args...))
		if c.At.Before(before.Truncate(time.Second)) || c.At.After(time.Now()) {
			t.Errorf("call at %v, want during this test", c.At)
		}
	}
	want := [][]string{
		{"security", "show-keychain-info", "login.keychain"},
		{"claude", "auth", "status", "--json"},
		{"claude", "--version"},
	}
	if !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("calls = %q, want %q", got, want)
	}
}

func TestClaudeFakeLookPath_FindsNothingButTheTwoFakes(t *testing.T) {
	t.Parallel()
	f := claudefake.New(t)
	if path, err := f.LookPath("git"); !errors.Is(err, exec.ErrNotFound) {
		t.Errorf("LookPath(git) = %q, %v, want not found", path, err)
	}
}
