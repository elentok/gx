package fixturetest

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/elentok/gx/check"
	"github.com/elentok/gx/syshealth"
)

const tmpPrefix = check.FixtureDirPrefix

// makeTempDir makes this run's build dir, named gxfb-<pid>-<random>, after
// removing the dirs of runs that died. Run's defer RemoveAll never fires when
// go test kills the binary (timeout, SIGKILL), and each dir holds ~90 MB of
// binaries, so the pid in the name lets the next run tell the orphans apart.
func makeTempDir() (string, error) {
	sweepOrphans(os.TempDir())
	return os.MkdirTemp("", fmt.Sprintf("%s%d-", tmpPrefix, os.Getpid()))
}

// sweepOrphans removes the gxfb-<pid>-* dirs under root whose pid is gone.
func sweepOrphans(root string) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, e := range entries {
		if pid, ok := check.FixtureOwnerPID(e.Name()); ok && e.IsDir() && !syshealth.PidAlive(pid) {
			_ = os.RemoveAll(filepath.Join(root, e.Name()))
		}
	}
}
