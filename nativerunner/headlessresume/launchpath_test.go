package headlessresume_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/proccap"
	"github.com/elentok/gx/testutil"
)

// launchOnPath starts a headless agent whose claude is left to the launch
// PATH, and returns the start error and the file the fake records its args in.
// The test process's own PATH holds only ps, which the runner reads its
// process with, so only the launch PATH can find claude.
func launchOnPath(t *testing.T, launchPath string, cap proccap.Source) (error, string) {
	t.Helper()
	ps, err := exec.LookPath("ps")
	if err != nil {
		t.Fatal(err)
	}
	own := t.TempDir()
	if err := os.Symlink(ps, filepath.Join(own, "ps")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", own)
	record := filepath.Join(t.TempDir(), "args.json")
	runner := &nativerunner.Headless{Root: t.TempDir(), ProcCap: cap, PollInterval: 5 * time.Millisecond, StopGrace: 2 * time.Second}
	s, err := runner.Start(agentrunner.StartOptions{
		Label: "epic-path", Epic: "epic", Cwd: t.TempDir(), Kind: "claude",
		Env: []string{fakeEnv + "=1", recordEnv + "=" + record, "PATH=" + launchPath},
	})
	if err == nil {
		t.Cleanup(func() { _ = runner.Stop(s) })
	}
	return err, record
}

// claudeDir is a folder holding a claude that is this test binary.
func claudeDir(t *testing.T) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Symlink(exe, filepath.Join(dir, "claude")); err != nil {
		t.Fatal(err)
	}
	return dir
}

func waitRecord(t *testing.T, record string) {
	t.Helper()
	testutil.WaitFor(t, 10*time.Second, "the claude on the launch PATH to record a launch", func() bool {
		_, err := os.Stat(record)
		return err == nil
	})
}

func TestHeadless_StartRunsTheClaudeOnTheLaunchPath(t *testing.T) {
	var hard unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_NPROC, &hard); err != nil {
		t.Fatal(err)
	}
	limit := int(min(hard.Max, 3000))
	capped := proccap.Source{
		Headroom: func() int { return 10 },
		Count:    func() (int, error) { return limit - 10, nil },
	}
	for name, cap := range map[string]proccap.Source{"no cap": {}, "cap": capped} {
		t.Run(name, func(t *testing.T) {
			err, record := launchOnPath(t, claudeDir(t), cap)
			if err != nil {
				t.Fatalf("Start: %v", err)
			}
			waitRecord(t, record)
		})
	}
}

func TestHeadless_StartFailsWhenTheLaunchPathHasNoClaude(t *testing.T) {
	err, _ := launchOnPath(t, t.TempDir(), proccap.Source{})
	if err == nil || !strings.Contains(err.Error(), "claude is not on PATH") {
		t.Fatalf("Start error = %v, want claude is not on PATH", err)
	}
}
