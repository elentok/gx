package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"

	"github.com/elentok/gx/server/servertest"
)

// codexSession seeds a Codex session record: its "/" list is the built-ins,
// so no harness starts.
func codexSession(t *testing.T, h *servertest.Harness) string {
	t.Helper()
	dir := filepath.Join(h.SessionsDir, "cdx")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	meta, _ := json.Marshal(map[string]any{"id": "cdx", "harness": "codex", "project": "proj", "dir": t.TempDir()})
	if err := os.WriteFile(filepath.Join(dir, "meta.json"), meta, 0o644); err != nil {
		t.Fatal(err)
	}
	return "cdx"
}

func TestAgentsCommands_PrintsRows(t *testing.T) {
	t.Parallel()
	h := servertest.StartWithStore(t, t.TempDir())
	id := codexSession(t, h)
	var out bytes.Buffer
	if err := runAgentsCommands(context.Background(), h.Client, &out, false, id, "", "", "", "/"); err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, line := range strings.Split(out.String(), "\n") {
		if cols := strings.Split(line, "\t"); len(cols) == 4 && cols[0] == "compact" && cols[2] == "built-in" {
			found = true
		}
	}
	if !found {
		t.Errorf("no compact row in %q", out.String())
	}
}

func TestAgentsCommands_JSON(t *testing.T) {
	t.Parallel()
	h := servertest.StartWithStore(t, t.TempDir())
	id := codexSession(t, h)
	var out bytes.Buffer
	if err := runAgentsCommands(context.Background(), h.Client, &out, true, id, "", "", "", "/"); err != nil {
		t.Fatal(err)
	}
	var got wire.SessionCommandsResponse
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || len(got.Entries) == 0 || got.Degraded {
		t.Errorf("output %q: %+v, %v; want the built-ins", out.String(), got, err)
	}
}

func TestAgentsCommands_HarnessFlag(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "plain", "01", "first", "")
	repo := testutil.TempRepo(t)
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store)
	id := codexSession(t, h)
	project := []string{"--project", "proj", "--dir", repo}

	for name, tc := range map[string]struct {
		args   []string
		reason string
	}{
		"project":              {append([]string{"--harness", "codex"}, project...), ""},
		"harness with no list": {append([]string{"--harness", "no-such-harness"}, project...), wire.ReasonPromptHarnessNotSupported},
		"session and harness":  {[]string{id, "--harness", "codex"}, wire.ReasonSessionBadRequest},
	} {
		cmd := newAgentsCommandsCmd(Deps{Env: cmdbase.Env{
			Env:       cmdtest.EnvFor(t),
			NewClient: func() (*apiclient.Client, error) { return h.Client, nil },
		}})
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetArgs(tc.args)
		cmd.SilenceUsage, cmd.SilenceErrors = true, true
		err := cmd.ExecuteContext(context.Background())
		if tc.reason != "" {
			if err == nil || !strings.Contains(err.Error(), tc.reason) {
				t.Errorf("%s: err = %v, want refusal %q", name, err, tc.reason)
			}
		} else if err != nil || !strings.Contains(out.String(), "compact\t") {
			t.Errorf("%s: output %q, %v; want Codex's built-ins", name, out.String(), err)
		}
	}
}

func TestAgentsCommands_RefusalIsAnError(t *testing.T) {
	t.Parallel()
	h := servertest.StartWithStore(t, t.TempDir())
	var out bytes.Buffer
	err := runAgentsCommands(context.Background(), h.Client, &out, false, "nope", "", "", "", "/")
	if err == nil || !strings.Contains(err.Error(), wire.ReasonSessionUnknown) {
		t.Errorf("err = %v, want it to name %s", err, wire.ReasonSessionUnknown)
	}
}
