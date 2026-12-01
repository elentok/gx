package brief

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/brief/childproc"
)

// BaseRunner is a Tool that can run on a base checkout; implementing it is all
// it takes to support --base.
type BaseRunner interface {
	Tool
	prepareBase(o Options) error
	// MissingOnBase returns the test files args name that exist under callerDir
	// but not under baseDir, and whether those are all the test files named.
	MissingOnBase(callerDir, baseDir string, args []string) (missing []string, all bool)
	// ArgNames returns the test names or test files the caller's args name.
	ArgNames(args []string) []string
	// FailedNames returns the names of the failures of a run.
	FailedNames(failures []Unit) []string
}

// PrepareBase readies the fresh checkout o.Dir is in for tool. Closing o.Stop
// interrupts it.
func PrepareBase(tool BaseRunner, o Options) error { return tool.prepareBase(o) }

// installDeps runs the frozen install of the nearest lockfile at or above dir. A
// fresh checkout has no node_modules, and a link to the caller's would break
// pnpm.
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
	cmd.Env = envOrEmpty(o.Env)
	return runQuiet(cmd, lock.Install, o.Stop)
}

// runQuiet runs cmd without showing its output, unless it fails: then the error
// holds the last lines.
func runQuiet(cmd *exec.Cmd, name string, stop <-chan struct{}) error {
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := childproc.RunForwardingSignals(cmd, stop); err != nil {
		lines := strings.Split(strings.TrimSpace(out.String()), "\n")
		return fmt.Errorf("%s failed: %v\n%s", name, err, strings.Join(lines[max(0, len(lines)-10):], "\n"))
	}
	return nil
}

// missingFiles is MissingOnBase for the named test files, each looked up in
// subdirs of the two directories.
func missingFiles(callerDir, baseDir string, files []string, subdirs ...string) (missing []string, all bool) {
	exists := func(dir, file string) bool {
		for _, sub := range subdirs {
			if _, err := os.Stat(filepath.Join(dir, sub, file)); err == nil {
				return true
			}
		}
		return false
	}
	for _, file := range files {
		if exists(callerDir, file) && !exists(baseDir, file) {
			missing = append(missing, file)
		}
	}
	return missing, len(missing) > 0 && len(missing) == len(files)
}

// testFileArgs returns the args that name a test file holding one of the
// markers, without a ":line" suffix. Other positionals are filters, not paths.
func testFileArgs(args []string, markers ...string) []string {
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

// nodeArgNames returns the test files args name and the titles the filter flags
// spell out. Files are shortened to their names, which a follow-up that spells
// out the path contains too.
func nodeArgNames(args, markers []string, filterFlags ...string) []string {
	var names []string
	for _, file := range testFileArgs(args, markers...) {
		names = append(names, filepath.Base(file))
	}
	return append(names, titleNames(flagValues(args, filterFlags...))...)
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

// flagValues returns the values of the named flags, written `name value` or
// `name=value`.
func flagValues(args []string, names ...string) []string {
	var values []string
	for i, a := range args {
		name, value, joined := strings.Cut(a, "=")
		if !slices.Contains(names, name) {
			continue
		}
		if !joined && i+1 < len(args) {
			value = args[i+1]
		}
		values = append(values, value)
	}
	return values
}

// minTitleName keeps a pattern such as `2\.` from matching every follow-up.
const minTitleName = 4

// titleNames reads the plain titles of title patterns: each alternative without
// its anchors, groups and escapes.
func titleNames(patterns []string) []string {
	var names []string
	for _, p := range patterns {
		for _, alt := range strings.Split(p, "|") {
			if name := strings.ReplaceAll(strings.Trim(alt, "^$()"), `\`, ""); len(name) >= minTitleName {
				names = append(names, name)
			}
		}
	}
	return names
}
