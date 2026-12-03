// Package selfbuild lets `gx check` and `gx brief` run a gx built from the
// checkout they start in: the installed binary is often older than the
// checkout's .gx/checks.json and misses its newest brief features.
package selfbuild

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/brief/childproc"
)

// Module is the go.mod module path that marks a gx checkout.
const Module = "github.com/elentok/gx"

// CheckoutBinDirEnv overrides the shared checkout build directory. A sandboxed
// session can use its own directory without writing binaries other sessions run.
const CheckoutBinDirEnv = "GX_CHECKOUT_BIN_DIR"

// checkoutLDFlags sets config.checkoutBuild, which stops the build from
// changing the person's files on load. config imports this package, so the
// symbol is spelled out here.
const checkoutLDFlags = "-X " + Module + "/config.checkoutBuild=1"

// Help is the paragraph the help of a delegating command carries.
const Help = `Inside a gx checkout (go.mod declares ` + Module + `) this command first
builds gx from that checkout and runs that build instead. If the build fails it
says so on stderr and carries on in this gx. The build never migrates your
config file.`

// Build compiles the checkout at root into the binary out.
type Build func(root, out string) error

// Resolve answers which binary to re-run for a command started in startDir:
// the checkout's build, or "" to stay in the running executable. A non-empty
// notice is one line saying the checkout build failed.
func Resolve(startDir, executable, stateDir string, build Build) (binary, notice string) {
	root, ok := checkoutRoot(startDir)
	if !ok {
		return "", ""
	}
	binary, notice, release := resolve(root, executable, filepath.Join(stateDir, "checkout-bin"), build)
	release()
	return binary, notice
}

func checkoutBinary(root, binDir string) string {
	sum := sha256.Sum256([]byte(root))
	return filepath.Join(binDir, hex.EncodeToString(sum[:8]), "gx")
}

// resolve builds into binDir. The binary stays safe from pruning until release,
// which is never nil.
func resolve(root, executable, binDir string, build Build) (binary, notice string, release func()) {
	binary = checkoutBinary(root, binDir)
	// Nested gx calls keep running the delegated binary.
	if sameBinary(executable, binary) {
		return "", "", func() {}
	}
	release, err := holdEntry(filepath.Dir(binary))
	if err != nil {
		return "", buildNotice(root, err), func() {}
	}
	// Before the build, which may need the space.
	prune(binDir, executable)
	if err := build(root, binary); err != nil {
		return "", buildNotice(root, err), release
	}
	return binary, "", release
}

func buildNotice(root string, err error) string {
	return fmt.Sprintf("gx: checkout build failed in %s, this gx may be stale: %s",
		root, strings.Join(strings.Fields(err.Error()), " "))
}

// checkoutRoot is the git root above dir, when its go.mod declares Module.
func checkoutRoot(dir string) (string, bool) {
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
	mod, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return "", false
	}
	for line := range strings.Lines(string(mod)) {
		if f := strings.Fields(line); len(f) >= 2 && f[0] == "module" {
			return dir, strings.Trim(f[1], `"`) == Module
		}
	}
	return "", false
}

func sameBinary(a, b string) bool {
	ai, aerr := os.Stat(a)
	bi, berr := os.Stat(b)
	return aerr == nil && berr == nil && os.SameFile(ai, bi)
}

// GoBuild builds with the go found on env's PATH. A failure reports the first
// line of the compiler output that is not a package header.
func GoBuild(env []string) Build {
	return func(root, out string) error {
		goExe, err := brief.LookPath(env, "go")
		if err != nil {
			return err
		}
		cmd := exec.Command(goExe, "build", "-buildvcs=false", "-ldflags", checkoutLDFlags, "-o", out, ".")
		cmd.Dir = root
		cmd.Env = append([]string{}, env...)
		output, err := cmd.CombinedOutput()
		if err == nil {
			return nil
		}
		for line := range bytes.Lines(output) {
			if l := strings.TrimSpace(string(line)); l != "" && !strings.HasPrefix(l, "#") {
				return errors.New(l)
			}
		}
		return err
	}
}

// Delegation re-runs gx with the checkout's build. A nil Delegation never
// does.
type Delegation struct {
	// Args are gx's arguments, passed to the build unchanged.
	Args []string
	// Executable is the path of the running binary.
	Executable string
	// Build replaces GoBuild when set.
	Build Build
}

// Production delegates the running process; nil when its path is unknown.
func Production(args []string) *Delegation {
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	return &Delegation{Args: args, Executable: exe}
}

// Streams are the standard streams the re-run inherits.
type Streams struct {
	In       io.Reader
	Out, Err io.Writer
}

// Run re-runs gx from the checkout holding dir. done false means the caller
// carries on in the running binary; otherwise code is the child's exit code.
func (d *Delegation) Run(dir, stateDir string, env []string, s Streams) (done bool, code int, err error) {
	if d == nil {
		return false, 0, nil
	}
	root, ok := checkoutRoot(dir)
	if !ok {
		return false, 0, nil
	}
	binDir := filepath.Join(stateDir, "checkout-bin")
	if private := privateBinDir(env); private != "" {
		if sameBinary(d.Executable, checkoutBinary(root, private)) {
			return false, 0, nil
		}
		// Isolate overlapping checks and reclaim their binaries on normal exit.
		binDir, err = os.MkdirTemp(private, "run-")
		if err != nil {
			fmt.Fprintln(s.Err, buildNotice(root, err))
			return false, 0, nil
		}
		defer os.RemoveAll(binDir)
		env = append(slices.Clone(env), CheckoutBinDirEnv+"="+binDir)
	}
	build := d.Build
	if build == nil {
		build = GoBuild(env)
	}
	binary, notice, release := resolve(root, d.Executable, binDir, build)
	defer release()
	if notice != "" {
		fmt.Fprintln(s.Err, notice)
	}
	if binary == "" {
		return false, 0, nil
	}
	cmd := exec.Command(binary, d.Args...)
	cmd.Dir = dir
	cmd.Env = withPathPrefix(env, filepath.Dir(binary))
	cmd.Stdin, cmd.Stdout, cmd.Stderr = s.In, s.Out, s.Err
	err = childproc.RunForwardingSignals(cmd, nil)
	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		return true, 0, err
	}
	if st, ok := ee.Sys().(syscall.WaitStatus); ok && st.Signaled() {
		return true, 128 + int(st.Signal()), nil
	}
	return true, ee.ExitCode(), nil
}

func privateBinDir(env []string) string {
	for _, entry := range slices.Backward(env) {
		if dir, ok := strings.CutPrefix(entry, CheckoutBinDirEnv+"="); ok {
			// An absolute path also works when a check invokes gx in a subdirectory.
			if filepath.IsAbs(dir) {
				return dir
			}
			break
		}
	}
	return ""
}

// withPathPrefix returns env with dir first on PATH, so the nested `gx` calls
// of .gx/checks.json run the same build.
func withPathPrefix(env []string, dir string) []string {
	path := dir
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			path = dir + string(os.PathListSeparator) + v
			continue
		}
		out = append(out, kv)
	}
	return append(out, "PATH="+path)
}
