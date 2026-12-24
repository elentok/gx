package mockcapture

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/testutil"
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

func TestCheckBehindTrunk(t *testing.T) {
	// repo is on proto, which lacks the web commit on main. It returns the hashes
	// of both, and sets refs by writing their files, to spawn no git.
	repo := func(t *testing.T) (root, old, web string) {
		t.Helper()
		root = testutil.TempRepo(t)
		head := func() string {
			t.Helper()
			hash, err := git.RevParse(root, "refs/heads/main")
			if err != nil {
				t.Fatal(err)
			}
			return strings.TrimSpace(hash) + "\n"
		}
		old = head()
		testutil.WriteFile(t, root, "webui/src/a.ts", "x")
		testutil.CommitAll(t, root, "web")
		testutil.WriteFile(t, root, ".git/refs/heads/proto", old)
		testutil.WriteFile(t, root, ".git/HEAD", "ref: refs/heads/proto\n")
		return root, old, head()
	}
	refused := func(t *testing.T, root string) {
		t.Helper()
		if err := checkBehindTrunk(root); err == nil || !strings.Contains(err.Error(), "stale branch") {
			t.Errorf("error = %v, want a refusal", err)
		}
	}

	t.Run("a local main commit that origin lacks is refused", func(t *testing.T) {
		root, old, _ := repo(t)
		testutil.WriteFile(t, root, ".git/refs/remotes/origin/main", old)
		refused(t, root)
	})

	t.Run("an origin main commit that local main lacks is refused", func(t *testing.T) {
		root, old, web := repo(t)
		testutil.WriteFile(t, root, ".git/refs/remotes/origin/main", web)
		testutil.WriteFile(t, root, ".git/refs/heads/main", old)
		refused(t, root)
	})

	t.Run("no trunk to compare with is an error", func(t *testing.T) {
		root, _, _ := repo(t)
		if err := os.Remove(filepath.Join(root, ".git/refs/heads/main")); err != nil {
			t.Fatal(err)
		}
		if err := checkBehindTrunk(root); err == nil || !strings.Contains(err.Error(), `no "main" branch`) {
			t.Errorf("error = %v, want no main branch", err)
		}
	})
}

func TestSaveStamp(t *testing.T) {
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

	root := testutil.TempRepo(t)
	write(filepath.Join(root, "webui/src/a.ts"), now.Add(-time.Hour))
	testutil.CommitAll(t, root, "one")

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
