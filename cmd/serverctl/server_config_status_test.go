package serverctl

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/cmd/serverapi"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/lifecycle"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
)

func TestConfigStatus_ShowsLastReloadAndPendingKey(t *testing.T) {
	dirs := config.DirsFrom(cmdtest.TempEnv(t))
	store := t.TempDir()
	path := filepath.Join(t.TempDir(), "config.json")
	h := servertest.StartWithStore(t, store, servertest.WithConfigFile(path))
	ctx := context.Background()

	var out bytes.Buffer
	if err := runServerStatusWith(ctx, dirs, h.Client, false, &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "config:") {
		t.Errorf("fresh status = %q, want no config block", out.String())
	}

	servertest.WriteConfig(t, path, store, map[string]any{"server": map[string]any{"web": map[string]any{"listen": "127.0.0.1:0"}}})
	if _, err := h.Client.Admin.ReloadConfig(ctx); err != nil {
		t.Fatal(err)
	}

	out.Reset()
	env := cmdbase.Env{Stdout: &out, Stderr: &bytes.Buffer{}, Env: cmdtest.EnvFor(t), NewClient: func() (*apiclient.Client, error) { return h.Client, nil }}
	if err := cmdtest.Run(t, env, []string{"server", "config-status", "--json"}, New(Deps{Env: env}, serverapi.Commands(serverapi.Deps{Env: env})...)); err != nil {
		t.Fatal(err)
	}
	var st wire.ConfigStatus
	if err := json.Unmarshal(out.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if st.LastReload == nil || st.LastReload.Outcome != wire.EventLevelWarning || !slices.Equal(st.PendingRestart, []string{"server.web.listen"}) {
		t.Errorf("config-status --json = %s", out.String())
	}

	out.Reset()
	if err := runServerStatusWith(ctx, dirs, h.Client, true, &out); err != nil {
		t.Fatal(err)
	}
	var info StatusInfo
	if err := json.Unmarshal(out.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	if info.Config == nil || info.Config.LastReload == nil || !slices.Equal(info.Config.PendingRestart, []string{"server.web.listen"}) {
		t.Errorf("status --json = %s, want the config block", out.String())
	}

	out.Reset()
	if err := runServerStatusWith(ctx, dirs, h.Client, false, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"config:\n  last reload: warning (command, ", "\n  restart needed for: server.web.listen\n"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("status = %q, want %q", out.String(), want)
		}
	}
}

func TestServerStatus_BrokenConfigStillReportsTheError(t *testing.T) {
	env := cmdtest.TempEnv(t)
	home := cmdtest.EnvValue(env, "HOME")
	if err := os.MkdirAll(filepath.Join(home, ".config", "gx"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".config", "gx", "config.json"), []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := servertest.Start(t)

	var out bytes.Buffer
	if err := runServerStatusWith(context.Background(), config.DirsFrom(env), h.Client, false, &out); err != nil {
		t.Fatalf("status: %v", err)
	}
	if !strings.HasPrefix(out.String(), "config error: config ") || !strings.Contains(out.String(), "\nrunning\n") {
		t.Errorf("status = %q, want the config error on top", out.String())
	}
}

func TestServerStatus_LockHeldNotAnswering_StartingOrStopping(t *testing.T) {
	status := func(t *testing.T, marker bool, jsonOut bool) string {
		dirs := config.DirsFrom(cmdtest.TempEnv(t))
		stateDir, err := dirs.StateDir()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(stateDir, 0o755); err != nil {
			t.Fatal(err)
		}
		l, err := lifecycle.AcquireLock(filepath.Join(stateDir, lifecycle.LockFileName))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(l.Release)
		if marker {
			if err := lifecycle.WriteStopping(stateDir); err != nil {
				t.Fatal(err)
			}
		}
		c := apiclient.New(filepath.Join(t.TempDir(), "none.sock"))
		var out bytes.Buffer
		if err := runServerStatusWith(context.Background(), dirs, c, jsonOut, &out); err != nil {
			t.Fatalf("status: %v", err)
		}
		return out.String()
	}
	pid := strconv.Itoa(os.Getpid())

	if got := status(t, false, false); !strings.Contains(got, "starting (pid "+pid+"): indexing the ticket store") {
		t.Errorf("no marker: %q, want starting", got)
	}
	got := status(t, true, false)
	if !strings.Contains(got, "stopping (pid "+pid+"): shutting down, not answering") || strings.Contains(got, "indexing") {
		t.Errorf("marker: %q, want stopping", got)
	}
	got = status(t, true, true)
	if !strings.Contains(got, `"stopping": true`) || strings.Contains(got, `"starting"`) {
		t.Errorf("marker json: %q, want stopping and no starting", got)
	}
}

func TestServerStatus_PrintsFingerprintAndAWarningPerLeftOutHost(t *testing.T) {
	dirs := config.DirsFrom(cmdtest.TempEnv(t))
	store := t.TempDir()
	path := filepath.Join(t.TempDir(), "config.json")
	h := servertest.StartWithStore(t, store, servertest.WithConfigFile(path), func(c *server.Config) {
		c.WebAddr = "127.0.0.1:0"
		c.WebAllowedHosts = []string{"a.example.org"}
	})
	servertest.WriteConfig(t, path, store, map[string]any{
		"server": map[string]any{"web": map[string]any{"allowed-hosts": []string{"a.example.org", "outside.example.net"}}},
	})
	if res, err := h.Client.Admin.ReloadConfig(context.Background()); err != nil || res.Refused {
		t.Fatalf("reload: %+v, %v", res, err)
	}
	var out bytes.Buffer
	if err := runServerStatusWith(context.Background(), dirs, h.Client, false, &out); err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`(?m)^fingerprint: ([0-9a-f]{8} ){7}[0-9a-f]{8}$`).MatchString(out.String()) {
		t.Errorf("status = %q, want a fingerprint line in 8 groups of 8", out.String())
	}
	if !strings.Contains(out.String(), "warning: web certificate leaves out allowed host outside.example.net") {
		t.Errorf("status = %q, want a warning for outside.example.net", out.String())
	}
	if strings.Contains(out.String(), "allowed host a.example.org") {
		t.Errorf("status = %q, want no warning for the permitted host", out.String())
	}
}

func TestServerStatus_PrintsThePlainWebURLAndTheSetupCodeWhilePending(t *testing.T) {
	dirs := config.DirsFrom(cmdtest.TempEnv(t))
	h := servertest.StartWithStore(t, t.TempDir(), func(c *server.Config) { c.WebAddr = "127.0.0.1:0" })
	hs, err := h.Client.Handshake(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	info, err := h.Client.Web.Info(context.Background())
	if err != nil || info.SetupCode == "" {
		t.Fatalf("web info %+v, %v", info, err)
	}

	var out bytes.Buffer
	if err := runServerStatusWith(context.Background(), dirs, h.Client, false, &out); err != nil {
		t.Fatal(err)
	}
	want := "web: " + hs.WebURL + "\nsetup code: " + info.SetupCode + " (expires "
	if !strings.Contains(out.String(), want) {
		t.Errorf("status = %q, want it to contain %q", out.String(), want)
	}

	var js bytes.Buffer
	if err := runServerStatusWith(context.Background(), dirs, h.Client, true, &js); err != nil {
		t.Fatal(err)
	}
	var got StatusInfo
	if err := json.Unmarshal(js.Bytes(), &got); err != nil {
		t.Fatalf("json: %v\n%s", err, js.String())
	}
	if got.WebURL != hs.WebURL {
		t.Errorf("json web_url = %q, want the plain URL %q", got.WebURL, hs.WebURL)
	}
	if got.WebSetupCode != info.SetupCode || got.WebSetupExpires.IsZero() {
		t.Errorf("json setup code %q expires %v, want %q with an expiry", got.WebSetupCode, got.WebSetupExpires, info.SetupCode)
	}
}

func TestServerStatus_NoSetupCodeAfterSetup(t *testing.T) {
	dirs := config.DirsFrom(cmdtest.TempEnv(t))
	h := servertest.StartWithStore(t, t.TempDir(), func(c *server.Config) { c.WebAddr = "127.0.0.1:0" })
	cmdtest.FinishWebSetup(t, h)

	var out, js bytes.Buffer
	if err := runServerStatusWith(context.Background(), dirs, h.Client, false, &out); err != nil {
		t.Fatal(err)
	}
	if err := runServerStatusWith(context.Background(), dirs, h.Client, true, &js); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "setup code") || strings.Contains(js.String(), "web_setup_code") {
		t.Errorf("status holds a setup code after setup:\n%s\n%s", out.String(), js.String())
	}
}

// Story 113: gx server status prints no TOTP secret or otpauth:// URI.
func TestServerStatus_NeverPrintsATOTPSecret(t *testing.T) {
	secretLeak := regexp.MustCompile(`otpauth://|\b[A-Z2-7]{32}\b`)
	h := servertest.StartWithStore(t, t.TempDir(), func(c *server.Config) { c.WebAddr = "127.0.0.1:0" })
	check := func(stage string) {
		for _, jsonOut := range []bool{false, true} {
			var out bytes.Buffer
			if err := runServerStatusWith(context.Background(), config.DirsFrom(cmdtest.TempEnv(t)), h.Client, jsonOut, &out); err != nil {
				t.Fatalf("%s: %v", stage, err)
			}
			if secretLeak.MatchString(out.String()) {
				t.Errorf("%s: json=%v printed a secret:\n%s", stage, jsonOut, out.String())
			}
		}
	}
	check("setup pending")
	cmdtest.FinishWebSetup(t, h)
	check("after setup")
}

func TestServerStatus_NotRunningFromATempEnv(t *testing.T) {
	var stdout bytes.Buffer
	env := cmdbase.Env{Stdout: &stdout, Stderr: &bytes.Buffer{}, Env: cmdtest.TempEnv(t)}
	if err := cmdtest.Run(t, env, []string{"server", "status"}, New(Deps{Env: env})); err != nil {
		t.Fatalf("server status: %v", err)
	}
	if !strings.Contains(stdout.String(), "not running") {
		t.Errorf("status = %q, want it to say not running", stdout.String())
	}
}

func TestWebToken_CommandIsGone(t *testing.T) {
	err := cmdtest.Run(t, testEnv(t), []string{"server", "web-token"}, New(testDeps(t)))
	if err == nil || !strings.Contains(err.Error(), "unknown command") {
		t.Errorf("err = %v, want unknown command", err)
	}
}
