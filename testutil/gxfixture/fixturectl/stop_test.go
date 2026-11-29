package fixturectl

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeRecord(t *testing.T, base, dir, body string) {
	t.Helper()
	d := filepath.Join(base, dir)
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, pidFileName), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestStopFixture_OwnerReceivesRequestWithoutSignal(t *testing.T) {
	base := t.TempDir()
	writeRecord(t, base, "gxf1", `{"pid":11,"scenario":"ready","worktree":"/w/mine","stop_file":true}`)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	stopWatch, err := WatchStop(ctx, filepath.Join(base, "gxf1"), cancel)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stopWatch)
	signal := func(int) error {
		t.Error("signalled a fixture that accepts file requests")
		return nil
	}
	if err := stopFixture("11", "/w/other", []string{base}, signal); err == nil {
		t.Fatal("another worktree requested a stop")
	}
	if _, err := os.Stat(filepath.Join(base, "gxf1", stopFileName)); !os.IsNotExist(err) {
		t.Fatalf("stat after refused request = %v, want not exist", err)
	}
	if err := stopFixture("11", "/w/mine", []string{base}, signal); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ctx.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("fixture did not receive the stop request")
	}
	stopped := make(chan struct{})
	go func() { stopWatch(); close(stopped) }()
	select {
	case <-stopped:
	case <-time.After(3 * time.Second):
		t.Fatal("fixture stop watcher failed to exit")
	}
}

func TestStopFixture(t *testing.T) {
	base := t.TempDir()
	writeRecord(t, base, "gxf1", `{"pid":11,"scenario":"ready","worktree":"/w/mine"}`)
	writeRecord(t, base, "gxf2", `{"pid":22,"scenario":"mixed","worktree":"/w/other"}`)

	var signalled []int
	sig := func(pid int) error { signalled = append(signalled, pid); return nil }

	if err := stopFixture("ready", "/w/mine", []string{base}, sig); err != nil || len(signalled) != 1 || signalled[0] != 11 {
		t.Fatalf("stop by name: err=%v signalled=%v", err, signalled)
	}
	signalled = nil
	if err := stopFixture("11", "/w/mine", []string{base}, sig); err != nil || len(signalled) != 1 {
		t.Fatalf("stop by pid: err=%v signalled=%v", err, signalled)
	}
}

func TestStopFixture_RefusesAnotherWorktree(t *testing.T) {
	base := t.TempDir()
	writeRecord(t, base, "gxf2", `{"pid":22,"scenario":"mixed","worktree":"/w/other"}`)
	err := stopFixture("mixed", "/w/mine", []string{base}, func(int) error {
		t.Error("signalled a fixture of another worktree")
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "refusing to stop") || !strings.Contains(err.Error(), "/w/other") {
		t.Fatalf("err = %v, want a refusal naming the other worktree", err)
	}
}

func TestStopFixture_NoMatch(t *testing.T) {
	err := stopFixture("ready", "/w/mine", []string{t.TempDir()}, func(int) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "no running fixture") {
		t.Fatalf("err = %v", err)
	}
}
