package selfbuild_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/gocachegate"
	"github.com/elentok/gx/selfbuild"
	"github.com/elentok/gx/testutil"
)

// checkout is a dir that looks like a checkout of the module, with a subdir.
func checkout(t *testing.T, module string) (root, sub string) {
	t.Helper()
	root = t.TempDir()
	testutil.Mkdir(t, filepath.Join(root, ".git"))
	testutil.WriteFile(t, root, "go.mod", "module "+module+"\n\ngo 1.23\n")
	sub = filepath.Join(root, "a", "b")
	testutil.Mkdir(t, sub)
	return root, sub
}

// writeBuild is a build that only creates the output file.
func writeBuild(_, out string) error {
	return os.WriteFile(out, []byte("bin"), 0o755)
}

func resolve(startDir, executable, stateDir string, build selfbuild.Build) (string, string) {
	return selfbuild.Resolve(startDir, executable, stateDir, build)
}

func TestResolve_StaysOutsideAGxCheckout(t *testing.T) {
	_, other := checkout(t, "github.com/elentok/gxother")
	for name, dir := range map[string]string{"other module": other, "no git root": t.TempDir()} {
		bin, notice := resolve(dir, "/usr/bin/gx", t.TempDir(), func(string, string) error {
			t.Errorf("%s: build ran", name)
			return nil
		})
		if bin != "" || notice != "" {
			t.Errorf("%s: bin = %q, notice = %q, want to stay silently", name, bin, notice)
		}
	}
}

func TestResolve_BuildsTheCheckoutIntoTheStateDir(t *testing.T) {
	root, sub := checkout(t, selfbuild.Module)
	state := t.TempDir()
	var gotRoot, gotOut string
	bin, notice := resolve(sub, "/usr/bin/gx", state, func(r, out string) error {
		gotRoot, gotOut = r, out
		return writeBuild(r, out)
	})
	if notice != "" || bin == "" || bin != gotOut || gotRoot != root {
		t.Fatalf("bin = %q, notice = %q, build(%q, %q), want a build of %q", bin, notice, gotRoot, gotOut, root)
	}
	if !strings.HasPrefix(bin, state+string(os.PathSeparator)) || filepath.Base(bin) != "gx" {
		t.Errorf("bin = %q, want a gx under %q", bin, state)
	}
	_, otherSub := checkout(t, selfbuild.Module)
	if other, _ := resolve(otherSub, "/usr/bin/gx", state, writeBuild); other == bin {
		t.Errorf("two checkouts share %q", bin)
	}
}

func TestResolve_TheBuiltBinaryStays(t *testing.T) {
	_, sub := checkout(t, selfbuild.Module)
	state := t.TempDir()
	bin, _ := resolve(sub, "/usr/bin/gx", state, writeBuild)
	link := filepath.Join(t.TempDir(), "state-link")
	if err := os.Symlink(state, link); err != nil {
		t.Fatal(err)
	}
	for _, exe := range []string{bin, strings.Replace(bin, state, link, 1)} {
		again, notice := resolve(sub, exe, state, func(string, string) error {
			t.Errorf("%s: build ran", exe)
			return nil
		})
		if again != "" || notice != "" {
			t.Errorf("%s: bin = %q, notice = %q, want to stay", exe, again, notice)
		}
	}
}

func TestDelegation_UsesTheSessionCheckoutBinDir(t *testing.T) {
	_, sub := checkout(t, selfbuild.Module)
	state, bins := t.TempDir(), t.TempDir()
	var out, stderr bytes.Buffer
	env := append(cmdtest.TempEnv(t), selfbuild.CheckoutBinDirEnv+"="+bins)
	streams := selfbuild.Streams{In: strings.NewReader(""), Out: &out, Err: &stderr}
	delegation := &selfbuild.Delegation{Executable: "/usr/bin/gx", Args: []string{"check"}}
	var built string
	delegation.Build = func(_, bin string) error {
		built = bin
		if err := os.WriteFile(bin, []byte("#!/bin/sh\nprintf '%s\\n' \"$GX_CHECKOUT_BIN_DIR\"\nexit 7\n"), 0o755); err != nil {
			return err
		}

		// Nested commands use the delegated binary while the private run is active.
		nested := &selfbuild.Delegation{Executable: bin, Build: func(string, string) error {
			t.Fatal("rebuilt inside the delegated binary")
			return nil
		}}
		childEnv := append(append([]string{}, env...), selfbuild.CheckoutBinDirEnv+"="+filepath.Dir(filepath.Dir(bin)))
		if done, code, err := nested.Run(sub, state, childEnv, streams); done || code != 0 || err != nil {
			t.Fatalf("nested delegation: done = %t, code = %d, err = %v", done, code, err)
		}
		return nil
	}

	done, code, err := delegation.Run(sub, state, env, streams)
	if !done || code != 7 || err != nil {
		t.Fatalf("done = %t, code = %d, err = %v, output = %s%s", done, code, err, &out, &stderr)
	}
	runDir := filepath.Dir(filepath.Dir(built))
	if filepath.Dir(runDir) != bins || strings.TrimSpace(out.String()) != runDir {
		t.Fatalf("built %q, child got %q, want a private run under %q", built, &out, bins)
	}
	if _, err := os.Stat(runDir); !os.IsNotExist(err) {
		t.Fatalf("private run dir %q left after delegation: %v", runDir, err)
	}
}

func TestResolve_ABrokenBuildStaysWithOneLine(t *testing.T) {
	root, sub := checkout(t, selfbuild.Module)
	bin, notice := resolve(sub, "/usr/bin/gx", t.TempDir(), func(string, string) error {
		return errors.New("x.go:1: boom\nx.go:2: bang")
	})
	if bin != "" {
		t.Errorf("bin = %q, want to stay", bin)
	}
	for _, want := range []string{"checkout build failed", root, "may be stale", "boom"} {
		if !strings.Contains(notice, want) {
			t.Errorf("notice = %q, want %q", notice, want)
		}
	}
	if strings.Contains(notice, "\n") {
		t.Errorf("notice = %q, want one line", notice)
	}
}

const lostLine = "x.go:3:8: could not import slices (open /c/go-build/ab/ab-d: no such file or directory)"

func TestResolve_ALostCacheBuildRunsOnceMore(t *testing.T) {
	_, sub := checkout(t, selfbuild.Module)
	calls := 0
	bin, notice := resolve(sub, "/usr/bin/gx", t.TempDir(), func(r, out string) error {
		calls++
		if calls == 1 {
			return errors.New(lostLine)
		}
		return writeBuild(r, out)
	})
	if bin == "" || notice != "" || calls != 2 {
		t.Errorf("bin = %q, notice = %q, calls = %d, want a binary, no notice, 2 calls", bin, notice, calls)
	}
}

func TestResolve_TwoLostCachesGiveOneLineAfterTwoBuilds(t *testing.T) {
	_, sub := checkout(t, selfbuild.Module)
	calls := 0
	bin, notice := resolve(sub, "/usr/bin/gx", t.TempDir(), func(string, string) error {
		calls++
		return errors.New(lostLine)
	})
	if bin != "" || calls != 2 || strings.Contains(notice, "\n") || !strings.Contains(notice, "lost twice") || !strings.Contains(notice, "not a code error") {
		t.Errorf("bin = %q, calls = %d, notice = %q", bin, calls, notice)
	}
}

func TestResolve_ACompileErrorBuildsOnce(t *testing.T) {
	_, sub := checkout(t, selfbuild.Module)
	calls := 0
	resolve(sub, "/usr/bin/gx", t.TempDir(), func(string, string) error {
		calls++
		return errors.New("x.go:1: boom")
	})
	if calls != 1 {
		t.Errorf("calls = %d, want 1", calls)
	}
}

func TestDelegation_HoldsTheCacheGateOnlyWhileBuilding(t *testing.T) {
	_, sub := checkout(t, selfbuild.Module)
	state := t.TempDir()
	cleaner := func() bool {
		d := gocachegate.Deps{Cap: time.Millisecond, Poll: time.Millisecond, Scan: func() (bool, error) { return false, nil }}
		release, capPassed, err := d.WaitExclusive(context.Background(), state)
		if err != nil {
			t.Fatal(err)
		}
		release()
		return capPassed
	}
	delegation := &selfbuild.Delegation{Executable: "/usr/bin/gx", Build: func(r, out string) error {
		if !cleaner() {
			t.Error("a cleaner got the cache during the build")
		}
		return writeBuild(r, out)
	}}
	p := delegation.Prepare(sub, state, cmdtest.TempEnv(t))
	defer p.Close()
	if p.Err != nil || p.Binary == "" {
		t.Fatalf("err = %v, binary = %q", p.Err, p.Binary)
	}
	if cleaner() {
		t.Error("the cache gate is still held after Prepare")
	}
}

func TestGoBuild_ReportsTheLostCacheLine(t *testing.T) {
	root, _ := checkout(t, selfbuild.Module)
	bin := t.TempDir()
	testutil.WriteFile(t, bin, "go", "#!/bin/sh\nprintf '# gx\\nx.go:1: first\\n%s\\n' '"+lostLine+"'\nexit 1\n")
	if err := os.Chmod(filepath.Join(bin, "go"), 0o755); err != nil {
		t.Fatal(err)
	}
	env := append(cmdtest.TempEnv(t), "PATH="+bin)
	if err := selfbuild.GoBuild(env)(root, filepath.Join(t.TempDir(), "gx")); err == nil || err.Error() != lostLine {
		t.Errorf("err = %v, want %q", err, lostLine)
	}
}

// The fake go's child holds the alive pipe, so its end says the compile
// processes are gone too.
func TestGoBuildContext_ACancelEndsTheBuildsProcessGroup(t *testing.T) {
	root, _ := checkout(t, selfbuild.Module)
	bin := t.TempDir()
	alive, block := filepath.Join(bin, "alive"), filepath.Join(bin, "block")
	for _, path := range []string{alive, block} {
		if err := syscall.Mkfifo(path, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// The inner shell says ready, so both processes are up before the cancel.
	testutil.WriteFile(t, bin, "go", "#!/bin/sh\nexec 3>'"+alive+"'; /bin/sh -c \"echo ready >&3; exec /bin/cat '"+block+"'\"\n")
	// Lets a cat that outlived a failed test go.
	t.Cleanup(func() {
		if f, err := os.OpenFile(block, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			f.Close()
		}
	})
	if err := os.Chmod(filepath.Join(bin, "go"), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	build := selfbuild.GoBuildContext(ctx, append(cmdtest.TempEnv(t), "PATH="+bin))
	done := make(chan error, 1)
	go func() { done <- build(root, filepath.Join(bin, "gx")) }()

	ended := make(chan error, 1)
	go func() {
		f, err := os.Open(alive)
		if err != nil {
			ended <- err
			return
		}
		defer f.Close()
		if _, err := f.Read(make([]byte, 16)); err != nil {
			ended <- err
			return
		}
		cancel()
		_, err = io.ReadAll(f)
		ended <- err
	}()

	select {
	case err := <-ended:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("timed out waiting for the process group to end")
	}
	if err := <-done; err == nil {
		t.Error("a cancelled build reported success")
	}
}

func TestGoBuild_MarksTheBinaryAsACheckoutBuild(t *testing.T) {
	root, _ := checkout(t, selfbuild.Module)
	testutil.WriteFile(t, root, "config/config.go",
		"package config\n\nvar checkoutBuild string\n\nfunc Mark() string { return checkoutBuild }\n")
	testutil.WriteFile(t, root, "main.go", "package main\n\nimport \""+selfbuild.Module+
		"/config\"\n\nfunc main() { print(config.Mark()) }\n")
	env := cmdtest.TempEnv(t)
	out := filepath.Join(t.TempDir(), "gx")
	if err := selfbuild.GoBuild(env)(root, out); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(out)
	cmd.Env = env
	mark, err := cmd.CombinedOutput()
	if err != nil || string(mark) != "1" {
		t.Errorf("mark = %q, %v, want 1", mark, err)
	}
}

func TestGoBuild_BuildsTheRootPackageOrNamesTheError(t *testing.T) {
	root, _ := checkout(t, selfbuild.Module)
	build := selfbuild.GoBuild(cmdtest.TempEnv(t))
	out := filepath.Join(t.TempDir(), "gx")
	testutil.WriteFile(t, root, "main.go", "package main\n\nfunc main() {}\n")
	if err := build(root, out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, root, "main.go", "package main\n\nfunc main() { missing() }\n")
	if err := build(root, out); err == nil || !strings.Contains(err.Error(), "undefined: missing") {
		t.Errorf("err = %v, want the compile error", err)
	}
}
