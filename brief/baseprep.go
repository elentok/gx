package brief

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// basePreparer is a Tool that needs more than the checkout before it can run on
// a base.
type basePreparer interface {
	prepareBase(o Options) error
}

// PrepareBase readies the fresh checkout o.Dir is in for tool. Closing o.Stop
// interrupts it.
func PrepareBase(tool Tool, o Options) error {
	if p, ok := tool.(basePreparer); ok {
		return p.prepareBase(o)
	}
	return nil
}

func (Vitest) prepareBase(o Options) error { return installDeps(o.Dir, o) }

// The web UI is built here, not left to Plan, so that a signal ends the build.
func (Playwright) prepareBase(o Options) error {
	dir, _ := playwrightRunDir(o.Dir, o.Args)
	if err := installDeps(dir, o); err != nil {
		return err
	}
	return buildMissingDist(o.Env, dir, o.Stop)
}

// installDeps runs the frozen install of the nearest lockfile at or above dir. A
// fresh checkout has no node_modules, and a link to the caller's would break
// pnpm.
func installDeps(dir string, o Options) error {
	root, err := gitRoot(dir)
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
	cmd.Env = envOrEmpty(o.Env)
	return runQuiet(cmd, lock.Install, o.Stop)
}

// runQuiet runs cmd without showing its output, unless it fails: then the error
// holds the last lines.
func runQuiet(cmd *exec.Cmd, name string, stop <-chan struct{}) error {
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := RunForwardingSignals(cmd, stop); err != nil {
		lines := strings.Split(strings.TrimSpace(out.String()), "\n")
		return fmt.Errorf("%s failed: %v\n%s", name, err, strings.Join(lines[max(0, len(lines)-10):], "\n"))
	}
	return nil
}

// MissingOnBase returns the test files args name that exist under callerDir but
// not under baseDir, and whether those are all the test files named. Only test
// files count: other positionals are filters, not paths.
func MissingOnBase(tool Tool, callerDir, baseDir string, args []string) (missing []string, all bool) {
	var suffixes []string
	subdirs := []string{""}
	switch tool.(type) {
	case Vitest:
		suffixes = []string{".test.", ".spec."}
	case Playwright:
		suffixes = []string{".e2e."}
		callerDir, _ = playwrightRunDir(callerDir, args)
		baseDir, _ = playwrightRunDir(baseDir, args)
		// A playwright file may be named relative to the test dir.
		subdirs = append(subdirs, "e2e")
	default:
		return nil, false
	}
	exists := func(dir, file string) bool {
		for _, sub := range subdirs {
			if _, err := os.Stat(filepath.Join(dir, sub, file)); err == nil {
				return true
			}
		}
		return false
	}
	named := 0
	for _, file := range TestFileArgs(args, suffixes...) {
		named++
		if exists(callerDir, file) && !exists(baseDir, file) {
			missing = append(missing, file)
		}
	}
	return missing, len(missing) > 0 && len(missing) == named
}

// TestFileArgs returns the args that name a test file holding one of the
// markers, without a ":line" suffix.
func TestFileArgs(args []string, markers ...string) []string {
	var files []string
	for _, a := range args {
		file, _, _ := strings.Cut(a, ":")
		if strings.HasPrefix(a, "-") {
			continue
		}
		for _, m := range markers {
			if strings.Contains(filepath.Base(file), m) {
				files = append(files, file)
				break
			}
		}
	}
	return files
}
