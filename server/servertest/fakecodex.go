package servertest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
)

var (
	fakeCodexOnce sync.Once
	fakeCodexBin  string // dir holding the built "codex"
	fakeCodexErr  error
)

// FakeCodexDir builds fakecodex once per package run. Tests only read it; the
// package's TestMain calls RemoveFakeCodex after the run. The dir also holds a
// silent stand-in `gx`: the fake runs the launch's hooks, which would otherwise
// reach a real gx on the PATH.
func FakeCodexDir(t *testing.T) string {
	t.Helper()
	fakeCodexOnce.Do(func() {
		fakeCodexBin, fakeCodexErr = os.MkdirTemp("", "fakecodex-")
		if fakeCodexErr != nil {
			return
		}
		if out, err := exec.Command("go", "build", "-o", filepath.Join(fakeCodexBin, "codex"), "github.com/elentok/gx/testutil/agentfake/cmd/fakecodex").CombinedOutput(); err != nil {
			fakeCodexErr = fmt.Errorf("%w\n%s", err, out)
			return
		}
		fakeCodexErr = os.WriteFile(filepath.Join(fakeCodexBin, "gx"), []byte("#!/bin/sh\nexit 0\n"), 0o755)
	})
	if fakeCodexErr != nil {
		t.Fatalf("build fakecodex: %v", fakeCodexErr)
	}
	return fakeCodexBin
}

// RemoveFakeCodex deletes the dirs FakeCodexDir and WithReadingPrograms built,
// if any.
func RemoveFakeCodex() {
	for _, dir := range []string{fakeCodexBin, readingProgramsBin} {
		if dir != "" {
			os.RemoveAll(dir)
		}
	}
}
