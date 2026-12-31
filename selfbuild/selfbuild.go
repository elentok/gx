// Package selfbuild lets `gx check`, `gx brief`, `gx tickets mock check|repair`
// and the server's mock review run a gx built from the checkout they work on:
// the installed binary is often older than the checkout's .gx/config.json,
// brief features and mock runner.
package selfbuild

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/brief/childproc"
	"github.com/elentok/gx/gocachegate"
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

// cancelledBuildWait bounds the wait for a cancelled build to let go of its output.
const cancelledBuildWait = 5 * time.Second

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
	binary, release, err := resolve(root, executable, stateDir, filepath.Join(stateDir, "checkout-bin"), build)
	release()
	if err != nil {
		notice = buildNotice(root, err)
	}
	return binary, notice
}

func checkoutBinary(root, binDir string) string {
	sum := sha256.Sum256([]byte(root))
	return filepath.Join(binDir, hex.EncodeToString(sum[:8]), "gx")
}

// resolve builds into binDir. The binary stays safe from pruning until release,
// which is never nil.
func resolve(root, executable, stateDir, binDir string, build Build) (binary string, release func(), err error) {
	binary = checkoutBinary(root, binDir)
	// Nested gx calls keep running the delegated binary.
	if sameBinary(executable, binary) {
		return "", func() {}, nil
	}
	release, err = holdEntry(filepath.Dir(binary))
	if err != nil {
		return "", func() {}, err
	}
	// Before the build, which may need the space.
	prune(binDir, executable, unusedEntryAge)
	if err := gatedBuild(root, binary, stateDir, build); err != nil {
		return "", release, err
	}
	return binary, release, nil
}

const lostCacheTwice = "the Go build cache was lost twice (deleted while the build ran). This is not a code error"

// gatedBuild holds the cache gate shared while it builds, so a cache cleaner
// never deletes the cache underneath it, and releases it before the built
// binary runs (a delegated `gx brief go-clean-cache` would wait on its parent).
// A build that lost a cache entry runs once more.
func gatedBuild(root, out, stateDir string, build Build) error {
	release := func() {}
	if stateDir != "" {
		if err := os.MkdirAll(stateDir, 0o700); err != nil {
			log.Printf("gocachegate: build runs unregistered: %v", err)
		} else {
			release = gocachegate.Register(stateDir)
		}
	}
	defer release()
	err := build(root, out)
	if err == nil || !brief.LostCache([]byte(err.Error())) {
		return err
	}
	if err = build(root, out); err != nil && brief.LostCache([]byte(err.Error())) {
		return errors.New(lostCacheTwice)
	}
	return err
}

func buildNotice(root string, err error) string {
	return fmt.Sprintf("gx: checkout build failed in %s, this gx may be stale: %s", root, OneLine(err.Error()))
}

// OneLine folds a message into one line.
func OneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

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

// GoBuild builds with the go found on env's PATH. A failure reports a lost
// cache line if there is one, else the first line of the compiler output that
// is not a package header.
func GoBuild(env []string) Build { return GoBuildContext(context.Background(), env) }

// GoBuildContext is GoBuild, ended with its compile processes when ctx ends.
func GoBuildContext(ctx context.Context, env []string) Build {
	return func(root, out string) error {
		goExe, err := brief.LookPath(env, "go")
		if err != nil {
			return err
		}
		cmd := exec.CommandContext(ctx, goExe, "build", "-buildvcs=false", "-ldflags", checkoutLDFlags, "-o", out, ".")
		// A group of its own would hide the build from a terminal's interrupt,
		// so only a build that ctx can end gets one.
		if ctx.Done() != nil {
			cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
			cmd.WaitDelay = cancelledBuildWait
		}
		cmd.Dir = root
		cmd.Env = append([]string{}, env...)
		output, err := cmd.CombinedOutput()
		if err == nil {
			return nil
		}
		first := ""
		for line := range bytes.Lines(output) {
			l := strings.TrimSpace(string(line))
			if brief.LostCache([]byte(l)) {
				return errors.New(l)
			}
			if first == "" && l != "" && !strings.HasPrefix(l, "#") {
				first = l
			}
		}
		if first != "" {
			return errors.New(first)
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

// Prepared is the build of a gx checkout, ready to be started.
type Prepared struct {
	// InCheckout is false outside a gx checkout, where nothing else is set.
	InCheckout bool
	// Binary is the checkout's build, or "" to stay in the running executable:
	// because it already is that build, or because Err stopped the build.
	Binary string
	// Env is the environment Binary runs under.
	Env  []string
	Err  error
	root string
	// private is the run's own bin directory, which Close removes.
	private string
	// release lets prune take Binary again; nil when nothing was built.
	release func()
}

// Close removes what only this run uses; Binary must not be started after it.
func (p Prepared) Close() {
	if p.release != nil {
		p.release()
	}
	if p.private != "" {
		_ = os.RemoveAll(p.private)
	}
}

// Prepare builds gx from the checkout holding dir, when there is one to build.
func (d *Delegation) Prepare(dir, stateDir string, env []string) Prepared {
	root, ok := checkoutRoot(dir)
	if !ok {
		return Prepared{}
	}
	p := Prepared{InCheckout: true, root: root}
	binDir := filepath.Join(stateDir, "checkout-bin")
	if private := privateBinDir(env); private != "" {
		if sameBinary(d.Executable, checkoutBinary(root, private)) {
			return p
		}
		// Isolate overlapping checks and reclaim their binaries on normal exit.
		binDir, p.Err = os.MkdirTemp(private, "run-")
		if p.Err != nil {
			return p
		}
		p.private = binDir
		env = append(slices.Clone(env), CheckoutBinDirEnv+"="+binDir)
	}
	build := d.Build
	if build == nil {
		build = GoBuild(env)
	}
	p.Binary, p.release, p.Err = resolve(root, d.Executable, stateDir, binDir, build)
	if p.Binary != "" {
		p.Env = withPathPrefix(env, filepath.Dir(p.Binary))
	}
	return p
}

// Run re-runs gx from the checkout holding dir. done false means the caller
// carries on in the running binary; otherwise code is the child's exit code.
func (d *Delegation) Run(dir, stateDir string, env []string, s Streams) (done bool, code int, err error) {
	if d == nil {
		return false, 0, nil
	}
	p := d.Prepare(dir, stateDir, env)
	defer p.Close()
	if p.Err != nil {
		fmt.Fprintln(s.Err, buildNotice(p.root, p.Err))
	}
	if p.Binary == "" {
		return false, 0, nil
	}
	cmd := exec.Command(p.Binary, d.Args...)
	cmd.Dir = dir
	cmd.Env = p.Env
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
// of .gx/config.json run the same build.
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
