package askflows_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/server/servertest"
)

// The servertest harness runs this test binary as its session holder;
// without the call the binary re-runs the suite in every child and forks
// without end.
func TestMain(m *testing.M) {
	servertest.RunSessionProcesses()
	cleanup, err := prepareGxBin()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	code := m.Run()
	cleanup()
	os.Exit(code)
}

// gxBinDir holds the real gx: the hook command the fake runs is
// `gx agent ask-question`.
var gxBinDir string

// prepareGxBin takes the directory from GX_TEST_FIXTURE_BIN_DIR (scripts/test.sh
// builds it once), or builds gx once into a temp dir the cleanup removes.
func prepareGxBin() (func(), error) {
	if dir := os.Getenv("GX_TEST_FIXTURE_BIN_DIR"); dir != "" {
		if !filepath.IsAbs(dir) {
			return nil, fmt.Errorf("GX_TEST_FIXTURE_BIN_DIR must be an absolute path: %q", dir)
		}
		gx := filepath.Join(dir, "gx")
		info, err := os.Stat(gx)
		if err != nil {
			return nil, fmt.Errorf("GX_TEST_FIXTURE_BIN_DIR: %w", err)
		}
		if !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
			return nil, fmt.Errorf("GX_TEST_FIXTURE_BIN_DIR: %q is not an executable file", gx)
		}
		gxBinDir = dir
		return func() {}, nil
	}
	dir, err := os.MkdirTemp("", "gxbin-")
	if err != nil {
		return nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	out, err := exec.Command("go", "build", "-tags", "gxfixture", "-o", filepath.Join(dir, "gx"), "github.com/elentok/gx").CombinedOutput()
	if err != nil {
		cleanup()
		return nil, fmt.Errorf("go build gx: %w\n%s", err, out)
	}
	gxBinDir = dir
	return cleanup, nil
}

const (
	answerAddr = servertest.AnswerAddr
	schedEpic  = servertest.SchedEpic
)

var (
	waitFor          = servertest.Await
	startFakeSession = servertest.StartFakeSession
	waitForHolder    = servertest.WaitForHolder
	waitForSession   = servertest.WaitForSession
)
