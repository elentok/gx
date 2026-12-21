package mockcapture

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReadStamp(t *testing.T) {
	src := []byte("<head><title>Mock</title>\n<!-- gx-mock-stamp: commit=abc web-src=def saved=2026-12-21T10:00:00Z -->\n</head>")
	if got, want := readStamp(src), "commit=abc web-src=def saved=2026-12-21T10:00:00Z"; got != want {
		t.Errorf("readStamp = %q, want %q", got, want)
	}
	if got := readStamp([]byte("<head></head>")); got != "" {
		t.Errorf("readStamp of an unstamped mock = %q, want empty", got)
	}
}

func TestSaveStamp(t *testing.T) {
	git := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(path string, at time.Time) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()

	t.Run("not a repository: no stamp, no error", func(t *testing.T) {
		got, err := saveStamp(t.TempDir(), now)
		if got != "" || err != nil {
			t.Errorf("saveStamp = %q, %v; want empty and no error", got, err)
		}
	})

	root := t.TempDir()
	git(root, "init", "-q")
	write(filepath.Join(root, "webui/src/a.ts"), now.Add(-time.Hour))
	git(root, "add", ".")
	git(root, "commit", "-q", "-m", "one")

	t.Run("fresh build is stamped", func(t *testing.T) {
		write(filepath.Join(root, "webui/dist/index.html"), now)
		got, err := saveStamp(root, now)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(got, "<!-- gx-mock-stamp: commit=") || !strings.Contains(got, " web-src=") || !strings.Contains(got, "saved=") {
			t.Errorf("stamp = %q", got)
		}
		if readStamp([]byte(got)) == "" {
			t.Errorf("readStamp cannot read %q", got)
		}
	})

	t.Run("stale build is refused", func(t *testing.T) {
		write(filepath.Join(root, "webui/src/a.ts"), now.Add(time.Hour))
		got, err := saveStamp(root, now)
		if err == nil || got != "" {
			t.Fatalf("saveStamp = %q, %v; want a refusal", got, err)
		}
		for _, want := range []string{"stale web build", "older than", "gx brief web-build"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error %q does not mention %q", err, want)
			}
		}
	})
}
