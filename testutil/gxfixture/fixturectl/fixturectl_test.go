package fixturectl

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/testutil/gxfixture/output"
)

func writeOutput(t *testing.T, base, dir string, pid int) {
	t.Helper()
	if err := WriteOutput(filepath.Join(base, dir), output.Output{PID: pid}); err != nil {
		t.Fatal(err)
	}
}

// lockRoot gives the fixture in dir its lock file, held until release.
func lockRoot(t *testing.T, base, dir string) (release func()) {
	t.Helper()
	lock, err := os.Create(filepath.Join(base, dir, lockFileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lock.Close() })
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	return func() { _ = lock.Close() }
}

func TestFindFixture_Dead(t *testing.T) {
	tests := []struct {
		name    string
		target  string
		wantPID int
		wantErr []string
	}{
		{name: "one dead and one live", target: "ready", wantPID: 22},
		{name: "only dead", target: "empty", wantErr: []string{"died", "gxfixture stop 33", "gxfixture stop 44"}},
	}
	base := t.TempDir()
	writeRecord(t, base, "gxf1", `{"pid":11,"scenario":"ready","worktree":"/w/mine"}`)
	writeRecord(t, base, "gxf2", `{"pid":22,"scenario":"ready","worktree":"/w/mine"}`)
	writeRecord(t, base, "gxf3", `{"pid":33,"scenario":"empty","worktree":"/w/mine"}`)
	writeRecord(t, base, "gxf4", `{"pid":44,"scenario":"empty","worktree":"/w/mine"}`)
	for dir, pid := range map[string]int{"gxf1": 11, "gxf2": 22, "gxf3": 33, "gxf4": 44} {
		writeOutput(t, base, dir, pid)
		release := lockRoot(t, base, dir)
		if pid != 22 {
			release()
		}
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := findFixture("open", tt.target, "/w/mine", []string{base}, time.Minute, func() {
				t.Fatal("waited for an output file that is there, or for no fixture")
			})
			for _, want := range tt.wantErr {
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("err = %v, want it to contain %q", err, want)
				}
			}
			if tt.wantErr == nil && (err != nil || got.PID != tt.wantPID) {
				t.Fatalf("pid = %d, err = %v, want pid %d", got.PID, err, tt.wantPID)
			}
		})
	}
}

func TestFindFixture_DiesWhileWaiting(t *testing.T) {
	base := t.TempDir()
	writeRecord(t, base, "gxf1", `{"pid":11,"scenario":"ready","worktree":"/w/mine"}`)
	release := lockRoot(t, base, "gxf1")
	waits := 0
	_, err := findFixture("open", "ready", "/w/mine", []string{base}, time.Minute, func() {
		if waits++; waits > 1 {
			t.Fatal("kept waiting for a dead fixture")
		}
		release()
	})
	for _, want := range []string{"died", "gxfixture stop 11"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("err = %v, want it to contain %q", err, want)
		}
	}
}

func TestFindFixture(t *testing.T) {
	tests := []struct {
		name    string
		target  string
		wantPID int
		wantErr []string
	}{
		{name: "by name", target: "ready", wantPID: 11},
		{name: "by pid", target: "33", wantPID: 33},
		{name: "another worktree", target: "mixed", wantErr: []string{"refusing to open", "/w/other"}},
		{name: "several matches", target: "empty", wantErr: []string{"several", "33", "44"}},
		{name: "no match", target: "design", wantErr: []string{"no running fixture"}},
	}
	base := t.TempDir()
	writeRecord(t, base, "gxf1", `{"pid":11,"scenario":"ready","worktree":"/w/mine"}`)
	writeRecord(t, base, "gxf2", `{"pid":22,"scenario":"mixed","worktree":"/w/other"}`)
	writeRecord(t, base, "gxf3", `{"pid":33,"scenario":"empty","worktree":"/w/mine"}`)
	writeRecord(t, base, "gxf4", `{"pid":44,"scenario":"empty","worktree":"/w/mine"}`)
	for dir, pid := range map[string]int{"gxf1": 11, "gxf2": 22, "gxf3": 33, "gxf4": 44} {
		writeOutput(t, base, dir, pid)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := findFixture("open", tt.target, "/w/mine", []string{base}, time.Minute, func() {
				t.Fatal("waited for an output file that is there, or for no fixture")
			})
			if tt.wantErr != nil {
				for _, want := range tt.wantErr {
					if err == nil || !strings.Contains(err.Error(), want) {
						t.Fatalf("err = %v, want it to contain %q", err, want)
					}
				}
				return
			}
			if err != nil || got.PID != tt.wantPID {
				t.Fatalf("pid = %d, err = %v, want pid %d", got.PID, err, tt.wantPID)
			}
		})
	}
}

func TestFindFixture_MissingOutput(t *testing.T) {
	tests := []struct {
		name    string
		timeout time.Duration
		pause   func(t *testing.T, base string)
		wantErr string
	}{
		{name: "appears while waiting", timeout: time.Minute, pause: func(t *testing.T, base string) {
			writeOutput(t, base, "gxf1", 11)
		}},
		{name: "deadline", timeout: time.Millisecond, pause: func(*testing.T, string) {}, wantErr: "not ready after"},
		{name: "fixture ends while waiting", timeout: time.Minute, pause: func(t *testing.T, base string) {
			if err := os.RemoveAll(filepath.Join(base, "gxf1")); err != nil {
				t.Fatal(err)
			}
		}, wantErr: "ended before"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base := t.TempDir()
			writeRecord(t, base, "gxf1", `{"pid":11,"scenario":"ready","worktree":"/w/mine"}`)
			got, err := findFixture("open", "ready", "/w/mine", []string{base}, tt.timeout, func() { tt.pause(t, base) })
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || got.PID != 11 {
				t.Fatalf("pid = %d, err = %v", got.PID, err)
			}
		})
	}
}

func TestWriteOutput_IsPrivate(t *testing.T) {
	dir := t.TempDir()
	writeOutput(t, filepath.Dir(dir), filepath.Base(dir), 1)
	st, err := os.Stat(filepath.Join(dir, outputFileName))
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("stat = %v, err = %v, want mode 0600", st, err)
	}
}
