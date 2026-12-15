package tuiclaude

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/elentok/gx/transcript"

	. "github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/claudefake"
)

// assistantLines are the transcript's assistant lines, none while it is absent.
func assistantLines(t *testing.T, path string) (lines []string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(raw)) {
		if strings.Contains(line, `"type":"assistant"`) && strings.HasSuffix(line, "\n") {
			lines = append(lines, line)
		}
	}
	return lines
}

// Large: an API state could end a turn with the wrong error line, which needs the real fake TUI on a pty.
func TestTUIClaude_APIStateEndsTurnsWithItsErrorLine(t *testing.T) {
	login := claudefake.New(t)
	setAPI := func(api string) { login.Update(func(s *claudefake.State) { s.API = api }) }
	f := startTUIFake(t, tuiLaunchArgs, login.Env()...)
	f.writeWorkerConfig(WorkerConfig{Chat: true})
	f.waitStatus(StatusIdle, "")
	path := f.transcriptPath()

	seen := map[string]bool{}
	cases := []struct {
		api, prompt string
		want        transcript.APIError
	}{
		{claudefake.APILoggedOut, "hello", transcript.APIError{Error: "authentication_failed"}},
		{claudefake.APIRefresh401, "/gx-design gx:epic", transcript.APIError{Error: "authentication_failed", Status: 401}},
		{claudefake.APIEdge403, "/gx-investigate gx:epic/01 is stuck", transcript.APIError{Error: "authentication_failed", Code: "network_edge_blocked", Status: 403}},
		{claudefake.APIUnreach, "hello", transcript.APIError{Error: "server_error", Code: "connection_failed"}},
		{claudefake.APISaveRefuse, "hello", transcript.APIError{Error: "invalid_request", Code: "oauth_refresh_store_refused"}},
		{claudefake.APIRateLimit, "hello", transcript.APIError{Error: "rate_limit", Status: 429}},
	}
	for _, c := range cases {
		setAPI(c.api)
		before := len(assistantLines(t, path))
		f.typeLine(c.prompt)
		f.waitFor("an assistant line for "+c.api, func() bool { return len(assistantLines(t, path)) > before })
		got, ok, err := transcript.LastAPIError(path)
		if err != nil || !ok {
			t.Fatalf("%s: LastAPIError = %+v, %v, %v; want an error line", c.api, got, ok, err)
		}
		if got.UUID == "" || seen[got.UUID] {
			t.Errorf("%s: uuid = %q, want a new one", c.api, got.UUID)
		}
		seen[got.UUID] = true
		got.UUID, got.Message, got.Timestamp = "", "", c.want.Timestamp
		if got != c.want {
			t.Errorf("%s: error = %+v, want %+v", c.api, got, c.want)
		}
		f.waitStatus(StatusIdle, "")
	}

	// A built-in command starts no turn, logged out or not.
	before := len(assistantLines(t, path))
	f.typeLine("/clear")
	f.waitFor("the new sessionId", func() bool { return f.pidFile()["sessionId"] == "sess-1-cleared" })
	if got := len(assistantLines(t, path)); got != before {
		t.Errorf("/clear wrote %d assistant lines", got-before)
	}

	for _, api := range []string{claudefake.APIOK, ""} {
		setAPI(api)
		path = transcript.PathIn(f.home, f.pidFile()["cwd"].(string), "sess-1-cleared")
		before := len(assistantLines(t, path))
		f.typeLine("hello")
		f.waitFor("a reply with API "+api, func() bool { return len(assistantLines(t, path)) > before })
		if got, ok, err := transcript.LastAPIError(path); ok || err != nil {
			t.Errorf("API %q: LastAPIError = %+v, %v, %v; want a reply", api, got, ok, err)
		}
		f.waitStatus(StatusIdle, "")
	}
}
