package limits

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/server/wire"
)

var (
	refreshedClaude = wire.UsageRefreshProvider{State: wire.UsageRefreshStateOK, LimitsReport: wire.LimitsReport{
		FiveHour: &wire.LimitWindow{UsedPercentage: 34}, SevenDay: &wire.LimitWindow{UsedPercentage: 81}}}
	refreshedCodex = wire.UsageRefreshProvider{State: wire.UsageRefreshStateOK, LimitsReport: wire.LimitsReport{
		SevenDay: &wire.LimitWindow{UsedPercentage: 7}}}
	refreshFailed  = wire.UsageRefreshProvider{State: wire.UsageRefreshStateFailed}
	refreshSkipped = wire.UsageRefreshProvider{State: wire.UsageRefreshStateSkipped}
)

// runRefresh runs `usage refresh` against a server that answers with res.
func runRefresh(t *testing.T, res wire.UsageRefreshResult, args ...string) (string, error) {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/usage/refresh", func(w http.ResponseWriter, _ *http.Request) { wire.WriteJSON(w, res) })
	sock := filepath.Join(cmdtest.ShortTempDir(t), "s")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(mux)
	srv.Listener = ln
	srv.Start()
	t.Cleanup(srv.Close)

	c := NewUsage(Deps{Env: cmdbase.Env{NewClient: func() (*apiclient.Client, error) { return apiclient.New(sock), nil }}})
	var out bytes.Buffer
	c.SetOut(&out)
	c.SetErr(&bytes.Buffer{})
	c.SilenceErrors, c.SilenceUsage = true, true
	c.SetArgs(append([]string{"refresh"}, args...))
	c.SetContext(context.Background())
	err = c.Execute()
	return out.String(), err
}

// assertRefreshExit checks the exit code the error carries; 0 is no error.
func assertRefreshExit(t *testing.T, err error, code int) {
	t.Helper()
	if code == 0 {
		if err != nil {
			t.Errorf("err = %v, want exit 0", err)
		}
		return
	}
	var exit *cmdbase.ExitError
	if !errors.As(err, &exit) || exit.Code != code {
		t.Errorf("err = %v, want exit status %d", err, code)
	}
}

func assertRefreshRun(t *testing.T, claude, codex wire.UsageRefreshProvider, code int, want string) {
	t.Helper()
	out, err := runRefresh(t, wire.UsageRefreshResult{Claude: claude, Codex: codex})
	assertRefreshExit(t, err, code)
	if out != want {
		t.Errorf("output = %q, want %q", out, want)
	}
}

func TestUsageRefresh_VerbBothSucceed(t *testing.T) {
	assertRefreshRun(t, refreshedClaude, refreshedCodex, 0, "claude: 5-hour 34%, weekly 81%\ncodex: weekly 7%\n")
}

func TestUsageRefresh_VerbOneFails(t *testing.T) {
	assertRefreshRun(t, refreshFailed, refreshedCodex, 0, "claude: failed\ncodex: weekly 7%\n")
}

func TestUsageRefresh_VerbBothFailExitsOne(t *testing.T) {
	assertRefreshRun(t, refreshFailed, refreshFailed, 1, "claude: failed\ncodex: failed\n")
}

func TestUsageRefresh_VerbSkippedIsNoSuccess(t *testing.T) {
	assertRefreshRun(t, refreshedClaude, refreshSkipped, 0, "claude: 5-hour 34%, weekly 81%\ncodex: skipped\n")
	assertRefreshRun(t, refreshFailed, refreshSkipped, 1, "claude: failed\ncodex: skipped\n")
}

func TestUsageRefresh_VerbJSON(t *testing.T) {
	for _, tc := range []struct {
		claude wire.UsageRefreshProvider
		code   int
	}{{refreshedClaude, 0}, {refreshFailed, 1}} {
		out, err := runRefresh(t, wire.UsageRefreshResult{Claude: tc.claude, Codex: refreshSkipped}, "--json")
		assertRefreshExit(t, err, tc.code)
		var got wire.UsageRefreshResult
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("output %q: %v", out, err)
		}
		if got.Claude.State != tc.claude.State || got.Codex.State != wire.UsageRefreshStateSkipped {
			t.Errorf("body = %+v, want claude %s and codex skipped", got, tc.claude.State)
		}
	}
}
