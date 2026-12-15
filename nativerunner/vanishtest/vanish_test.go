package vanishtest_test

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/testutil"
)

// serveVanishingHolder answers one ping and closes its listener before the
// reply, so the next holder call finds no socket.
func serveVanishingHolder(t *testing.T, dir string, ops []string) {
	t.Helper()
	ln, err := net.Listen("unix", holder.SocketPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		var req map[string]any
		_ = json.NewDecoder(conn).Decode(&req)
		_ = ln.Close()
		pid := os.Getpid()
		_ = json.NewEncoder(conn).Encode(map[string]any{
			"version": 1, "ops": ops, "pid": pid, "holder_pid": pid,
		})
	}()
}

// Large: a vanished holder could read as a socket error instead of an exit, which needs a real holder process.
func TestPtyLaunch_VanishedHolderIsAnExit(t *testing.T) {
	tests := []struct {
		name       string
		ops        []string
		exitCode   string
		exitedOpen bool
		want       string
		wantSocket bool
	}{
		{name: "watch call fails, exit code saved", ops: []string{holder.OpWatch}, exitCode: "1\n", want: "claude exited (code 1)"},
		{name: "status call fails, exit code saved", exitCode: "1\n", want: "claude exited (code 1)"},
		{name: "no exit code, holder exited", want: "holder exited"},
		{name: "no exit code, holder running", exitedOpen: true, wantSocket: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := testutil.ShortDir(t)
			if tt.exitCode != "" {
				if err := os.WriteFile(filepath.Join(dir, holder.ExitCodeFile), []byte(tt.exitCode), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			serveVanishingHolder(t, dir, tt.ops)
			exited := make(chan struct{})
			if !tt.exitedOpen {
				close(exited)
			}
			err := nativerunner.LaunchProbe(10*time.Millisecond, dir, os.Getpid(), exited)
			if err == nil {
				t.Fatal("Launch = nil, want an error")
			}
			if tt.wantSocket {
				if !(strings.Contains(err.Error(), "no such file or directory") && !strings.Contains(err.Error(), "exited")) {
					t.Fatalf("Launch = %v, want the original socket error", err)
				}
				return
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Launch = %v, want it to say %q", err, tt.want)
			}
		})
	}
}
