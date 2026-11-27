package selfbuild_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdtest"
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
