package serverctl

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/ralphloop/notify"
	"github.com/elentok/gx/server/wire"
)

func TestChatTestHooks(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		env     map[string]string
		want    notify.ServerChatConfig
		wantErr string
	}{
		{name: "unset keeps every default"},
		{
			name: "valid values",
			env: map[string]string{
				"GX_CHAT_FLUSH_INTERVAL":    "100ms",
				"GX_CHAT_PROGRESS_INTERVAL": "2s",
				"GX_CHAT_TELEGRAM_BASE_URL": "http://127.0.0.1:9",
			},
			want: notify.ServerChatConfig{FlushInterval: 100 * time.Millisecond, ProgressInterval: 2 * time.Second, TelegramBaseURL: "http://127.0.0.1:9"},
		},
		{name: "bad flush interval", env: map[string]string{"GX_CHAT_FLUSH_INTERVAL": "soon"}, wantErr: "GX_CHAT_FLUSH_INTERVAL"},
		{name: "bad progress interval", env: map[string]string{"GX_CHAT_PROGRESS_INTERVAL": "15"}, wantErr: "GX_CHAT_PROGRESS_INTERVAL"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := chatTestHooks(func(k string) string { return tt.env[k] })
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want one naming %s", err, tt.wantErr)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("got %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}

func TestDetachedServerCmd_RunsUnderTheGivenEnv(t *testing.T) {
	env := []string{"HOME=/h", "PATH=/p"}
	if got := detachedServerCmd("gx", env, nil).Env; !slices.Equal(got, env) {
		t.Errorf("Env = %v, want %v", got, env)
	}
	if got := detachedServerCmd("gx", nil, nil).Env; got == nil {
		t.Error("an empty env must stay empty, not inherit the process env (nil Env)")
	}
}

func TestServerSpawnEnv(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.json")
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(good, []byte(`["PATH=/fake","X=1"]`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bad, []byte(`{not json`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Run("unset gives the caller env", func(t *testing.T) {
		caller := []string{"HOME=/h", "PATH=/real"}
		got, err := serverSpawnEnv(config.DirsFrom(caller))
		if err != nil || !slices.Equal(got, caller) {
			t.Fatalf("got %v, %v; want %v", got, err, caller)
		}
	})
	t.Run("set gives the file env", func(t *testing.T) {
		got, err := serverSpawnEnv(config.DirsFrom([]string{"PATH=/real", ServerEnvFileVar + "=" + good}))
		if want := []string{"PATH=/fake", "X=1"}; err != nil || !slices.Equal(got, want) {
			t.Fatalf("got %v, %v; want %v", got, err, want)
		}
	})
	for name, path := range map[string]string{"missing": filepath.Join(dir, "nope.json"), "malformed": bad} {
		t.Run(name+" file is an error naming variable and path, spawning nothing", func(t *testing.T) {
			dirs := config.DirsFrom([]string{ServerEnvFileVar + "=" + path})
			if _, err := serverSpawnEnv(dirs); err == nil || !strings.Contains(err.Error(), ServerEnvFileVar) || !strings.Contains(err.Error(), path) {
				t.Fatalf("err = %v, want one naming %s and %s", err, ServerEnvFileVar, path)
			}
			spawn, _ := serverSpawn(dirs, filepath.Join(dir, "state"))
			if _, err := spawn(); err == nil {
				t.Fatal("spawn succeeded, want the env file error")
			}
			if _, err := os.Stat(filepath.Join(dir, "state")); err == nil {
				t.Error("state dir was created, so a spawn was attempted")
			}
		})
	}
}

func TestStatusWarnings(t *testing.T) {
	remote := t.TempDir()
	if err := exec.Command("git", "init", "-q", remote).Run(); err != nil {
		t.Fatal(err)
	}
	noRemote := statusWarnings(apiclient.Negotiation{}, remote)
	if len(noRemote) != 1 || !strings.Contains(noRemote[0], "no push remote") {
		t.Fatalf("no-remote warnings = %q", noRemote)
	}
	if err := exec.Command("git", "-C", remote, "remote", "add", "origin", "x:y").Run(); err != nil {
		t.Fatal(err)
	}
	if got := statusWarnings(apiclient.Negotiation{}, remote); len(got) != 0 {
		t.Fatalf("clean warnings = %q", got)
	}
	n := apiclient.Negotiation{Handshake: wire.Handshake{WebError: "address in use"}, Hint: "server is an older build"}
	all := strings.Join(statusWarnings(n, remote), "\n")
	for _, want := range []string{"web UI listener failed to bind", "older build"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in %q", want, all)
		}
	}
}

func TestWaitForExit_WaitsUntilPidIsGone(t *testing.T) {
	checks := 0
	alive := func(int) bool { checks++; return checks < 3 }
	if err := waitForExit(42, time.Now().Add(time.Second), alive); err != nil {
		t.Fatal(err)
	}
	if checks != 3 {
		t.Fatalf("got %d alive checks, want 3", checks)
	}
}

func TestWaitForExit_PidOutlivesDeadline(t *testing.T) {
	alive := func(int) bool { return true }
	err := waitForExit(42, time.Now().Add(100*time.Millisecond), alive)
	if err == nil || !strings.Contains(err.Error(), "pid 42") {
		t.Fatalf("got %v, want a still-running error", err)
	}
}
