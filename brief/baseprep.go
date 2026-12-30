package brief

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/brief/argnames"
	"github.com/elentok/gx/brief/childproc"
	"github.com/elentok/gx/brief/runexec"
)

// BaseRunner is a Tool that supports --base.
type BaseRunner interface {
	Tool
	prepareBase(o Options) error
	// MissingOnBase returns what args name that exists under callerDir but not
	// under baseDir.
	MissingOnBase(callerDir, baseDir string, args []string) argnames.Absent
	// ArgNames returns the test names or test files the caller's args name.
	ArgNames(args []string) []string
	// FailedNames returns the names of the failures of a run.
	FailedNames(failures []Unit) []string
}

// newOnBranchMessage is NotOnBaseMessage for a dropped package.
const newOnBranchMessage = "brief: new on the branch, not run on the base"

// keepArgs is for a tool whose run takes the missing files as they are.
func keepArgs(args []string, a argnames.Absent) argnames.Absent {
	a.Message, a.Args = NotOnBaseMessage, args
	return a
}

// PrepareBase readies the fresh checkout o.Dir is in for tool. Closing o.Stop
// interrupts it.
func PrepareBase(tool BaseRunner, o Options) error { return tool.prepareBase(o) }

// installDeps runs the frozen install of the nearest lockfile at or above dir:
// a fresh checkout has no node_modules, and a link to the caller's breaks pnpm.
func installDeps(dir string, o Options) error {
	root, err := GitRoot(dir)
	if err != nil {
		return err
	}
	lock, lockDir, ok := findLockfile(dir, root)
	if !ok {
		return fmt.Errorf("cannot install the dependencies: no lockfile at or above %s", dir)
	}
	argv := strings.Fields(lock.Install)
	bin, err := LookPath(o.Env, argv[0])
	if err != nil {
		return err
	}
	cmd := exec.Command(bin, argv[1:]...)
	cmd.Dir = lockDir
	cmd.Env = runexec.EnvOrEmpty(o.Env)
	return childproc.RunQuiet(cmd, lock.Install, o.Stop)
}

// nodeArgNames returns the test files args name, shortened to their names, and
// the titles the filter flags spell out.
func nodeArgNames(args, markers []string, filterFlags ...string) []string {
	var names []string
	for _, file := range argnames.TestFiles(args, markers...) {
		names = append(names, filepath.Base(file))
	}
	return append(names, argnames.TitleNames(argnames.FlagValues(args, filterFlags...))...)
}

func nodeFailedNames(failures []Unit) []string {
	var names []string
	for _, u := range failures {
		names = append(names, filepath.Base(u.Location))
		if u.Kind == KindTest {
			names = append(names, u.Name)
		}
	}
	return names
}
