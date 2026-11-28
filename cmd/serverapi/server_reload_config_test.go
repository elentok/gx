package serverapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/devvite/vitetest"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
)

func TestReloadConfig_PrintsChangesWarningsAndRefusals(t *testing.T) {
	store := t.TempDir()
	path := filepath.Join(t.TempDir(), "config.json")
	h := servertest.StartWithStore(t, store, servertest.WithConfigFile(path), func(c *server.Config) { c.MaxAgents = 3 })
	ctx := context.Background()

	servertest.WriteConfig(t, path, store, map[string]any{
		"execution-queue": map[string]any{"max-agents": 4},
		"server":          map[string]any{"web": map[string]any{"listen": "127.0.0.1:0"}},
	})
	var out bytes.Buffer
	if err := runReloadConfig(ctx, h.Client, &out, false); err != nil {
		t.Fatalf("success: %v", err)
	}
	for _, want := range []string{"gx config reloaded successfully\n", "changed: ", "execution-queue.max-agents", "warning: restart needed for server.web.listen\n"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output = %q, want %q", out.String(), want)
		}
	}

	servertest.WriteConfig(t, path, store, map[string]any{"execution-queue": map[string]any{"max-agents": 4}})
	out.Reset()
	if err := runReloadConfig(ctx, h.Client, &out, false); err != nil || !strings.Contains(out.String(), "\nno changes\n") {
		t.Errorf("unchanged = %q, %v; want no changes", out.String(), err)
	}

	servertest.WriteConfig(t, path, store, map[string]any{"evolve": "sometimes"})
	err := runReloadConfig(ctx, h.Client, &out, false)
	if err == nil || !strings.Contains(err.Error(), wire.ReasonInvalidConfig) {
		t.Errorf("invalid = %v, want a %s error", err, wire.ReasonInvalidConfig)
	}
}

func TestServerRestartNow_DuringADevBuildIsRefusedWithoutACheck(t *testing.T) {
	fakes, ctl := t.TempDir(), t.TempDir()
	script := func(name, body string) string {
		path := filepath.Join(fakes, name)
		// The loop in make also ends with the temp folder, so no process stays.
		if err := os.WriteFile(path, []byte("#!/bin/sh\nPATH=$PATH:/usr/bin:/bin\nctl='"+ctl+"'\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		return path
	}
	script("make", `while [ -d "$ctl" ] && [ ! -e "$ctl/release" ]; do sleep 0.01; done`)
	// The check fails, so a verb that runs it reports that and hides the build.
	restartBin := script("gx", `echo "$1" >> "$ctl/calls"; exit 1`)
	script("go", "echo '"+restartBin+"'")
	checkout := vitetest.WriteDevCheckout(t, true)
	h := servertest.StartWithStore(t, t.TempDir(),
		servertest.WithEnv("PATH="+fakes+":"+os.Getenv("PATH")),
		func(c *server.Config) {
			c.Settings.WebDevDir = checkout
			c.RestartBinary = func() string { return restartBin }
		})
	ctx := context.Background()
	if res, err := h.Client.Admin.StartDevBuild(ctx); err != nil || res.Refused {
		t.Fatalf("StartDevBuild = %+v, %v", res, err)
	}
	t.Cleanup(func() {
		if err := os.WriteFile(filepath.Join(ctl, "release"), nil, 0o644); err != nil {
			t.Error(err)
		}
		servertest.WaitFor(t, 10*time.Second, "the build to end", func() bool {
			st, err := h.Client.Admin.DevBuild(ctx)
			return err == nil && st.State != ops.DevBuildStateRunning
		})
	})

	var out bytes.Buffer
	err := runServerRestartNow(ctx, h.Client, &out, false)
	if err == nil || !strings.Contains(err.Error(), "refused ("+ops.ReasonDevBuildRunning+")") {
		t.Errorf("restart-now = %v, want refused %s", err, ops.ReasonDevBuildRunning)
	}

	out.Reset()
	err = runServerRestartNow(ctx, h.Client, &out, true)
	var exit *cmdbase.ExitError
	if !errors.As(err, &exit) || exit.Code == 0 {
		t.Errorf("--json err = %v, want a non-zero exit", err)
	}
	var res ops.RestartResult
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("--json output %q: %v", out.String(), err)
	}
	if !res.Refused || res.Reason != ops.ReasonDevBuildRunning {
		t.Errorf("--json = %+v, want refused %s", res, ops.ReasonDevBuildRunning)
	}

	if _, err := os.Stat(filepath.Join(ctl, "calls")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("restart binary ran (%v), want no restart check", err)
	}
}

func TestReloadConfig_FailsWhenNoServerRunning(t *testing.T) {
	cl := apiclient.New(filepath.Join(cmdtest.ShortTempDir(t), "a.sock"))
	var out bytes.Buffer
	err := runReloadConfig(context.Background(), cl, &out, false)
	if err == nil || !strings.Contains(err.Error(), "server not running") {
		t.Errorf("err = %v, want server not running", err)
	}
}
