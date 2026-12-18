package ptycodex

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	gxharness "github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/nativerunner/proctable"
	"github.com/elentok/gx/nativerunner/proctable/proctest"
	"github.com/elentok/gx/testutil"
)

const (
	agentPID    = 4242
	holderPID   = 4243
	agentStart  = "Mon Oct 6 10:00:00 2026"
	holderStart = "Mon Oct 6 09:59:59 2026"
	agentSID    = "sid-1"
)

func TestPty_ReattachChecksCodexProcessIdentity(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		kind      agentrunner.Kind
		child     proctable.Process
		removePID int
		want      nativerunner.Verdict
	}{
		{name: "live Codex", kind: gxharness.Codex, want: nativerunner.VerdictLive},
		{name: "Claude without session ID", kind: gxharness.Claude, child: proctable.Process{Start: agentStart, Cmdline: "claude"}, want: nativerunner.VerdictDied},
		{name: "legacy Claude without session ID", child: proctable.Process{Start: agentStart, Cmdline: "claude"}, want: nativerunner.VerdictDied},
		{name: "Codex PID reused", kind: gxharness.Codex, child: proctable.Process{Start: holderStart, Cmdline: "codex"}, want: nativerunner.VerdictDied},
		{name: "Codex PID gone", kind: gxharness.Codex, removePID: agentPID, want: nativerunner.VerdictDied},
		{name: "holder gone", kind: gxharness.Codex, removePID: holderPID, want: nativerunner.VerdictDied},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, _, procs := recoveryFixture(t, tt.kind)
			child := tt.child
			if child.Start != "" {
				procs.Set(agentPID, child)
			}
			procs.Remove(tt.removePID)

			s, verdict, err := p.Reattach("e-01")
			if err != nil || verdict != tt.want {
				t.Fatalf("Reattach = %v, %v; want %v", verdict, err, tt.want)
			}
			if verdict == nativerunner.VerdictLive && s.SessionID != agentSID {
				t.Errorf("Reattach session ID = %q; want %q", s.SessionID, agentSID)
			}
		})
	}
}

func TestPty_StartSameLabelPreservesLiveCodexSocket(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		noAdopt      bool
		differentCwd bool
	}{
		{name: "adopts at same cwd"},
		{name: "refuses with NoAdopt", noAdopt: true},
		{name: "refuses at different cwd", differentCwd: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, socket, _ := recoveryFixture(t, gxharness.Codex)
			before, err := os.Stat(socket)
			if err != nil {
				t.Fatal(err)
			}

			opts := agentrunner.StartOptions{Label: "e-01", Cwd: p.Root, Kind: gxharness.Codex, NoAdopt: tt.noAdopt}
			if tt.differentCwd {
				opts.Cwd = t.TempDir()
			}
			s, err := p.Start(opts)
			if tt.noAdopt || tt.differentCwd {
				var taken *agentrunner.LabelTakenError
				if !errors.As(err, &taken) || taken.HolderCwd != p.Root {
					t.Errorf("Start error = %v; want LabelTakenError for %s", err, p.Root)
				}
			} else if err != nil || s.SessionID != agentSID {
				t.Errorf("Start = %+v, %v; want existing session %s", s, err, agentSID)
			}
			after, err := os.Stat(socket)
			if err != nil || !os.SameFile(before, after) {
				t.Errorf("Start did not preserve holder.sock: %v", err)
			}
		})
	}
}

func recoveryFixture(t *testing.T, kind agentrunner.Kind) (*nativerunner.Pty, string, *proctest.Table) {
	t.Helper()
	root := testutil.ShortDir(t)
	dir := filepath.Join(root, "e-01")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	procs := proctest.New(map[int]proctable.Process{
		agentPID:  {Start: agentStart, Cmdline: "codex"},
		holderPID: {Start: holderStart, Cmdline: "gx agent-holder --session-id " + agentSID},
	})
	t.Cleanup(func() { procs.Remove(holderPID) })
	meta, err := json.Marshal(nativerunner.Meta{
		Runner: "pty", Label: "e-01", Epic: "e", SessionID: agentSID, Harness: kind, Cwd: root,
		PID: agentPID, PIDStart: agentStart, HolderPID: holderPID, HolderPIDStart: holderStart,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, nativerunner.MetaFile), meta, 0o600); err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(dir, holder.HolderSocketFile)
	serveRecoveryPing(t, socket)
	// A mistaken launch must fail without starting a real holder.
	p := &nativerunner.Pty{Root: root, Holder: []string{filepath.Join(root, "missing-holder")}, Procs: procs}
	return p, socket, procs
}

func serveRecoveryPing(t *testing.T, socket string) {
	t.Helper()
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	t.Cleanup(func() {
		_ = listener.Close()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("holder ping did not shut down")
		}
	})
	go func() {
		defer close(done)
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(time.Second))
		var request struct{ Op string }
		if err := json.NewDecoder(conn).Decode(&request); err != nil {
			t.Errorf("read holder ping: %v", err)
			return
		}
		if request.Op != "ping" {
			t.Errorf("holder op = %q; want ping", request.Op)
			return
		}
		if err := json.NewEncoder(conn).Encode(map[string]int{"pid": agentPID}); err != nil {
			t.Errorf("write holder ping: %v", err)
		}
	}()
}
