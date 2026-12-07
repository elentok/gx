package brief

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/cmd/cmdtest"
)

// fakeGo puts a `go` shell script with the given body first on PATH.
func fakeGo(t *testing.T, body string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmdtest.PrependPath(t, bin)
}

func briefDir(data string) string { return filepath.Join(data, "gx", "brief") }

// indexLines are the lines of the day files, which a run writes to.
func indexLines(t *testing.T, data string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(briefDir(data), "index", "*.jsonl"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no index files: %v", err)
	}
	var lines []string
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		lines = append(lines, strings.Split(strings.TrimRight(string(raw), "\n"), "\n")...)
	}
	return lines
}

func TestBrief_SweepRemovesOldLogsAndIndexLines(t *testing.T) {
	t.Parallel()
	data := cmdtest.EnvValue(cmdtest.EnvFor(t), "XDG_DATA_HOME")
	dir := briefDir(data)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	oldLog := filepath.Join(dir, "old.log")
	newLog := filepath.Join(dir, "new.log")
	for _, p := range []string{oldLog, newLog} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	past := time.Now().Add(-15 * 24 * time.Hour)
	if err := os.Chtimes(oldLog, past, past); err != nil {
		t.Fatal(err)
	}
	oldDay := filepath.Join(dir, "index", past.UTC().Format("2006-01-02")+".jsonl")
	if err := os.MkdirAll(filepath.Dir(oldDay), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(oldDay, []byte(`{"tool":"go-test","log":"old.log"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if out, code := runBriefCmd(t, goModule(t), "go-test", "./..."); code != 0 {
		t.Fatalf("exit = %d, out:\n%s", code, out)
	}

	if _, err := os.Stat(oldLog); !os.IsNotExist(err) {
		t.Errorf("old log still exists: %v", err)
	}
	if _, err := os.Stat(newLog); err != nil {
		t.Errorf("new log removed: %v", err)
	}
	if _, err := os.Stat(oldDay); !os.IsNotExist(err) {
		t.Errorf("old index file still exists: %v", err)
	}
	if n := len(indexLines(t, data)); n != 1 {
		t.Errorf("index has %d lines, want this run only", n)
	}
}

func TestBrief_SweepErrorDoesNotFailRun(t *testing.T) {
	t.Parallel()
	data := cmdtest.EnvValue(cmdtest.EnvFor(t), "XDG_DATA_HOME")
	dir := briefDir(data)
	// A directory named like a log, and an old index file that cannot be
	// removed because it is a directory with content.
	for _, p := range []string{"odd.log", "index/2000-01-01.jsonl/x"} {
		if err := os.MkdirAll(filepath.Join(dir, p), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	if out, code := runBriefCmd(t, goModule(t), "go-test", "./..."); code != 0 {
		t.Fatalf("exit = %d, out:\n%s", code, out)
	}
}

func TestBrief_SignalKilledChildIsFailure(t *testing.T) {
	data := cmdtest.EnvValue(cmdtest.EnvFor(t), "XDG_DATA_HOME")
	fakeGo(t, "echo partial-output\nkill -9 $$")

	out, code := runBriefCmd(t, t.TempDir(), "go-test")
	if code != 1 {
		t.Fatalf("exit = %d, out:\n%s", code, out)
	}
	raw, err := os.ReadFile(lastLine(out))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "partial-output") {
		t.Errorf("log lost partial output: %q", raw)
	}
	if lines := indexLines(t, data); len(lines) != 1 || !strings.Contains(lines[0], `"exit":1`) {
		t.Errorf("index = %v", lines)
	}
}

func TestBrief_InterruptIsForwardedToChild(t *testing.T) {
	data := cmdtest.EnvValue(cmdtest.EnvFor(t), "XDG_DATA_HOME")
	started := filepath.Join(t.TempDir(), "started")
	fakeGo(t, "trap 'echo got-interrupt; exit 3' INT\necho partial-output\ntouch "+started+"\nwhile :; do sleep 0.05; done")

	go func() {
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			if _, err := os.Stat(started); err == nil {
				_ = syscall.Kill(os.Getpid(), syscall.SIGINT)
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()

	out, code := runBriefCmd(t, t.TempDir(), "go-test")
	if code != 1 {
		t.Fatalf("exit = %d, out:\n%s", code, out)
	}
	raw, err := os.ReadFile(lastLine(out))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "partial-output") || !strings.Contains(string(raw), "got-interrupt") {
		t.Errorf("log = %q", raw)
	}
	if len(indexLines(t, data)) != 1 {
		t.Errorf("want one index line")
	}
}
