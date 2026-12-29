package brief

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestBaseRunner_ImplementedByGoTestVitestAndPlaywright(t *testing.T) {
	t.Parallel()
	var got []string
	for _, name := range ToolNames() {
		tool, _ := ToolByName(name)
		if _, ok := tool.(BaseRunner); ok {
			got = append(got, name)
		}
	}

	if want := []string{"go-test", "playwright", "vitest"}; !slices.Equal(got, want) {
		t.Errorf("tools with --base support = %v, want %v", got, want)
	}
}

func TestBaseRunner_ArgNames(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		tool BaseRunner
		args []string
		want []string
	}{
		{GoTest{}, []string{"./pkg", "-run", "^(TestA|TestB)$/sub"}, []string{"TestA", "TestB"}},
		{GoTest{}, []string{"./pkg"}, nil},
		{Vitest{}, []string{"src/a.test.ts:3", "b.spec.tsx", "filter", "-t", `^(does x|2\.)$`}, []string{"a.test.ts", "b.spec.tsx", "does x"}},
		{Vitest{}, []string{"--testNamePattern=does y"}, []string{"does y"}},
		{Playwright{}, []string{"e2e/disk.e2e.ts", "a.test.ts", "--grep=shows disk"}, []string{"disk.e2e.ts", "shows disk"}},
		{Playwright{}, []string{"disk.e2e.ts", "69", "--workers", "4", "--headed", "70"}, []string{"disk.e2e.ts", "69", "70"}},
	} {
		if got := tc.tool.ArgNames(tc.args); !slices.Equal(got, tc.want) {
			t.Errorf("%s.ArgNames(%q) = %q, want %q", tc.tool.Name(), tc.args, got, tc.want)
		}
	}
}

func TestBaseRunner_FailedNames(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		tool     BaseRunner
		failures []Unit
		want     []string
	}{
		{GoTest{}, []Unit{
			{Location: "example.com/pkg", Name: "TestA/sub"},
			{Location: "example.com/broken", Kind: KindBuildFailed},
		}, []string{"TestA"}},
		{Vitest{}, []Unit{
			{Location: "src/a.test.ts", Name: "does x"},
			{Location: "src/b.test.ts", Name: "src/b.test.ts", Kind: KindFileFailed},
		}, []string{"a.test.ts", "does x", "b.test.ts"}},
		{Playwright{}, []Unit{{Location: "e2e/disk.e2e.ts", Name: "shows disk"}}, []string{"disk.e2e.ts", "shows disk"}},
	} {
		if got := tc.tool.FailedNames(tc.failures); !slices.Equal(got, tc.want) {
			t.Errorf("%s.FailedNames = %q, want %q", tc.tool.Name(), got, tc.want)
		}
	}
}

func TestBaseRunner_MissingOnBase(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name         string
		tool         BaseRunner
		caller, base []string
		args         []string
		want         []string
		all          bool
	}{
		{"vitest, all missing", Vitest{}, []string{"new.test.ts"}, nil, []string{"new.test.ts:3", "filter"}, []string{"new.test.ts"}, true},
		{"vitest, some missing", Vitest{}, []string{"new.spec.ts", "old.test.ts"}, []string{"old.test.ts"}, []string{"new.spec.ts", "old.test.ts"}, []string{"new.spec.ts"}, false},
		{"playwright, in the e2e subdirectory", Playwright{},
			[]string{"webui/e2e/playwright.config.ts", "webui/e2e/new.e2e.ts", "webui/e2e/old.e2e.ts"},
			[]string{"webui/e2e/playwright.config.ts", "webui/e2e/old.e2e.ts"},
			[]string{"new.e2e.ts", "old.e2e.ts"}, []string{"new.e2e.ts"}, false},
		{"go-test names no files", GoTest{}, []string{"new_test.go"}, nil, []string{"new_test.go"}, nil, false},
		{"go-test, relative path, some missing", GoTest{}, []string{"new/a_test.go", "old/a.go"}, []string{"old/a.go"}, []string{"./new", "./old"}, []string{"./new"}, false},
		{"go-test, all missing", GoTest{}, []string{"new/a.go"}, nil, []string{"-v", "./new/"}, []string{"./new/"}, true},
		{"go-test, ... pattern", GoTest{}, []string{"new/deep/b.go", "old/deep/a.go"}, []string{"old/deep/a.go"}, []string{"./new/...", "./old/..."}, []string{"./new/..."}, false},
		{"go-test, import path", GoTest{}, []string{"go.mod", "new/a.go", "old/a.go"}, []string{"go.mod", "old/a.go"},
			[]string{"example.com/tiny/new", "example.com/tiny/old", "example.com/other/new"}, []string{"example.com/tiny/new"}, false},
		{"go-test, base directory with no Go source", GoTest{}, []string{"new/a.go"}, []string{"new/README.md"}, []string{"./new"}, []string{"./new"}, true},
		{"go-test, a flag value is no package", GoTest{}, []string{"new/a.go", "old/a.go"}, []string{"old/a.go"}, []string{"-run", "./new", "./old", "-args", "./new"}, nil, false},
	} {
		write := func(files []string) string {
			dir := t.TempDir()
			for _, f := range files {
				path := filepath.Join(dir, f)
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				var content []byte
				if f == "go.mod" {
					content = []byte("module example.com/tiny\n")
				}
				if err := os.WriteFile(path, content, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			return dir
		}

		got := tc.tool.MissingOnBase(write(tc.caller), write(tc.base), tc.args)

		if !slices.Equal(got.Names, tc.want) || got.All != tc.all {
			t.Errorf("%s: missing = %q (all: %v), want %q (all: %v)", tc.name, got.Names, got.All, tc.want, tc.all)
		}
	}
}

// Not parallel: it swaps buildWeb.
func TestPrepareBase_PlaywrightInstallsThenBuildsTheBaseCheckout(t *testing.T) {
	dir := playwrightDir(t, true)
	root := filepath.Dir(dir)
	bin := t.TempDir()
	for path, content := range map[string]string{
		filepath.Join(dir, "pnpm-lock.yaml"): "",
		filepath.Join(bin, "pnpm"):           "#!/bin/sh\necho \"$PWD $*\" >installed\n",
	} {
		if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var builtAt []string
	installedFirst := false
	buildWeb = func(_ []string, at string, _ <-chan struct{}) error {
		builtAt = append(builtAt, at)
		_, err := os.Stat(filepath.Join(dir, "installed"))
		installedFirst = err == nil
		return nil
	}

	// From the root, the lockfile is found under webui/.
	err := PrepareBase(Playwright{}, Options{Dir: root, Args: []string{"a.e2e.ts"}, Env: []string{"PATH=" + bin}})

	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(builtAt, []string{root}) || !installedFirst {
		t.Errorf("built at %v (installed first: %v), want one build at %s after the install", builtAt, installedFirst, root)
	}
}
