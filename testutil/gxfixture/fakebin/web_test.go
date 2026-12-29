package fakebin

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestBuildWeb(t *testing.T) {
	t.Setenv("MAKEFLAGS", "")
	t.Setenv("MAKELEVEL", "0")
	t.Run("success is quiet", func(t *testing.T) {
		dir := t.TempDir()
		marker := filepath.Join(dir, "built")
		writeMakefile(t, dir, "\t@printf 'build output\\n'\n\t@touch built\n")
		var status bytes.Buffer
		if err := BuildWeb(dir, &status, make(chan struct{})); err != nil {
			t.Fatal(err)
		}
		if got := status.String(); got != "web UI built\n" {
			t.Errorf("status = %q, want one summary line", got)
		}
		if _, err := os.Stat(marker); err != nil {
			t.Errorf("build did not run in the supplied directory: %v", err)
		}
	})

	t.Run("failure reports only the output tail", func(t *testing.T) {
		dir := t.TempDir()
		var recipe strings.Builder
		for i := 1; i <= 14; i++ {
			fmt.Fprintf(&recipe, "\t@printf 'build line %02d\\n'\n", i)
		}
		recipe.WriteString("\t@false\n") // make prints the final line.
		writeMakefile(t, dir, recipe.String())
		var status bytes.Buffer
		err := BuildWeb(dir, &status, make(chan struct{}))
		if err == nil {
			t.Fatal("BuildWeb succeeded for a failing target")
		}
		lines := strings.Split(err.Error(), "\n")
		if len(lines) != 11 || lines[1] != "build line 06" || lines[9] != "build line 14" {
			t.Errorf("error = %q, want the failure header and the last ten build lines", err)
		}
		if status.Len() != 0 {
			t.Errorf("status = %q for a failed build", status.String())
		}
	})
}

func writeMakefile(t *testing.T, dir, recipe string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "Makefile"), []byte("web-build:\n"+recipe), 0o600); err != nil {
		t.Fatal(err)
	}
}

var builtAt = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

// builtWebUI makes a web UI folder whose build is newer than all its inputs.
func builtWebUI(t *testing.T, dir string) {
	t.Helper()
	for _, name := range []string{
		"src/a/b/deep.ts", "public/a/icon.svg", "index.html", "gallery.html", "package.json",
		"pnpm-lock.yaml", "vite.config.ts", "tsconfig.json", "dist/index.html",
	} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	err := filepath.WalkDir(dir, func(path string, _ os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return os.Chtimes(path, builtAt.Add(-time.Hour), builtAt.Add(-time.Hour))
	})
	if err != nil {
		t.Fatal(err)
	}
	touch(t, filepath.Join(dir, "dist", "index.html"), builtAt)
}

func touch(t *testing.T, path string, at time.Time) {
	t.Helper()
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

func TestWebIsCurrent(t *testing.T) {
	t.Parallel()
	newer := func(name string) func(*testing.T, string) {
		return func(t *testing.T, dir string) { touch(t, filepath.Join(dir, name), builtAt.Add(time.Hour)) }
	}
	// A removal sets the parent directory's time to now, which is after builtAt.
	remove := func(name string) func(*testing.T, string) {
		return func(t *testing.T, dir string) {
			if err := os.Remove(filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
		}
	}
	cases := []struct {
		name   string
		change func(*testing.T, string)
		want   bool
	}{
		{"all inputs older", func(*testing.T, string) {}, true},
		{"no built index.html", remove("dist/index.html"), false},
		{"newer src", newer("src"), false},
		{"newer public", newer("public"), false},
		{"newer index.html", newer("index.html"), false},
		{"newer gallery.html", newer("gallery.html"), false},
		{"newer package.json", newer("package.json"), false},
		{"newer pnpm-lock.yaml", newer("pnpm-lock.yaml"), false},
		{"newer vite.config.ts", newer("vite.config.ts"), false},
		{"newer tsconfig.json", newer("tsconfig.json"), false},
		{"newer file deep under src", newer("src/a/b/deep.ts"), false},
		{"newer file deep under public", newer("public/a/icon.svg"), false},
		{"file removed under src", remove("src/a/b/deep.ts"), false},
		{"missing input", remove("gallery.html"), true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			builtWebUI(t, dir)
			c.change(t, dir)
			if got := webIsCurrent(dir); got != c.want {
				t.Errorf("webIsCurrent = %v, want %v", got, c.want)
			}
		})
	}
}

func TestBuildWebIfStale(t *testing.T) {
	t.Setenv("MAKEFLAGS", "")
	t.Setenv("MAKELEVEL", "0")
	cases := []struct {
		name         string
		stale, force bool
		built        bool
		status       string
	}{
		{name: "stale builds", stale: true, built: true, status: "web UI built\n"},
		{name: "current does not build", status: "web UI build is current\n"},
		{name: "forced builds when current", force: true, built: true, status: "web UI built\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			builtWebUI(t, filepath.Join(dir, "webui"))
			if c.stale {
				touch(t, filepath.Join(dir, "webui", "index.html"), builtAt.Add(time.Hour))
			}
			writeMakefile(t, dir, "\t@touch built\n")
			var status bytes.Buffer
			if err := BuildWebIfStale(dir, c.force, &status, make(chan struct{})); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(dir, "built")); (err == nil) != c.built {
				t.Errorf("built = %v, want %v", err == nil, c.built)
			}
			if got := status.String(); got != c.status {
				t.Errorf("status = %q, want %q", got, c.status)
			}
		})
	}
	t.Run("failing target carries its output", func(t *testing.T) {
		dir := t.TempDir()
		writeMakefile(t, dir, "\t@printf 'no such module\\n'\n\t@false\n")
		err := BuildWebIfStale(dir, false, &bytes.Buffer{}, make(chan struct{}))
		if err == nil || !strings.Contains(err.Error(), "no such module") {
			t.Errorf("error = %v, want the target's output", err)
		}
	})
}

func TestBuildInputsMatchTheE2eGlobalSetup(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile("../../../webui/e2e/global-setup.ts")
	if err != nil {
		t.Fatal(err)
	}
	array := regexp.MustCompile(`const buildInputs = \[([^\]]*)\]`).FindSubmatch(src)
	if array == nil {
		t.Fatal("no buildInputs array in global-setup.ts")
	}
	var want []string
	for _, m := range regexp.MustCompile(`"([^"]*)"`).FindAllSubmatch(array[1], -1) {
		want = append(want, string(m[1]))
	}
	if !slices.Equal(buildInputs, want) {
		t.Errorf("buildInputs = %q, global-setup.ts has %q", buildInputs, want)
	}
}
