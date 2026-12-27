package server_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil"
)

// docsDir is where a server started with the returned option keeps its docs.
func docsDir(t *testing.T) (string, func(*server.Config)) {
	t.Helper()
	data := t.TempDir()
	return filepath.Join(data, "gx", "docs"), servertest.WithEnv("XDG_DATA_HOME=" + data)
}

// pollOnly leaves the poll as the only thing that tells a commit loop about a
// change. The docs folder has no watch anyway, and under load a watch that is
// slow to arm holds the first poll back.
func pollOnly(c *server.Config) {
	c.DisableWatch = true
	c.PollInterval = 20 * time.Millisecond
}

// repoLog is the commit subjects of dir's repo, newest first; empty when it has
// no commit yet.
func repoLog(dir string) []string {
	entries, _ := git.LogEntries(dir, "HEAD", 10)
	var subjects []string
	for _, e := range entries {
		subjects = append(subjects, e.Subject)
	}
	return subjects
}

func writeDoc(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func awaitCommits(t *testing.T, dir string, n int) []string {
	t.Helper()
	var subjects []string
	if !servertest.Poll(5*time.Second, func() bool {
		subjects = repoLog(dir)
		return len(subjects) >= n
	}) {
		t.Fatalf("waited for %d commits in %s, got %q", n, dir, subjects)
	}
	return subjects
}

func TestDocsStore_CommitsFilesWrittenWhileDownAndWhileRunning(t *testing.T) {
	t.Parallel()
	docs, env := docsDir(t)
	writeDoc(t, docs, "down.json")
	servertest.StartWithStore(t, t.TempDir(), env, pollOnly, func(c *server.Config) {
		c.StoreCommitDebounce = 100 * time.Millisecond
	})
	if got := awaitCommits(t, docs, 1)[0]; !strings.HasPrefix(got, "sync: ") {
		t.Errorf("log = %q, want a sync commit of the down-time file", got)
	}

	writeDoc(t, docs, "running.json")

	awaitCommits(t, docs, 2)
}

func TestDocsStore_CommitsTheLastFilesAtStop(t *testing.T) {
	t.Parallel()
	docs, env := docsDir(t)
	writeDoc(t, docs, "down.json")
	h := servertest.StartWithStore(t, t.TempDir(), env, func(c *server.Config) {
		c.StoreCommitDebounce = time.Hour
	})
	// The start's commit is over, so only the stop can commit the next file.
	awaitCommits(t, docs, 1)
	writeDoc(t, docs, "last.json")

	if err := h.Stop(); err != nil {
		t.Fatal(err)
	}

	if got := repoLog(docs); len(got) != 2 || !strings.HasPrefix(got[0], "sync: ") {
		t.Errorf("log = %q, want a second sync commit made by the stop", got)
	}
}

func TestDocsStore_ThePresentationsPingCommitsAtOnce(t *testing.T) {
	t.Parallel()
	docs, env := docsDir(t)
	writeDoc(t, docs, "down.json")
	h := servertest.StartWithStore(t, t.TempDir(), env, func(c *server.Config) {
		c.StoreCommitDebounce = time.Hour
	})
	awaitCommits(t, docs, 1)
	writeDoc(t, docs, "written.json")

	if err := h.Client.Presentations.Changed(context.Background()); err != nil {
		t.Fatal(err)
	}

	if got := repoLog(docs); len(got) != 2 || !strings.HasPrefix(got[0], "sync: ") {
		t.Errorf("log = %q, want a second sync commit made by the ping", got)
	}
}

func TestDocsStore_AReloadedDebounceAppliesToDocs(t *testing.T) {
	t.Parallel()
	docs, env := docsDir(t)
	store := t.TempDir()
	path := filepath.Join(t.TempDir(), "config.json")
	writeDoc(t, docs, "down.json")
	h := servertest.StartWithStore(t, store, env, pollOnly, servertest.WithConfigFile(path), func(c *server.Config) {
		c.StoreCommitDebounce = time.Hour
	})
	awaitCommits(t, docs, 1)

	servertest.WriteConfig(t, path, store, map[string]any{
		"ticket-store": map[string]any{"path": store, "commit-debounce": 1},
	})
	res, err := h.Client.Admin.ReloadConfig(context.Background())
	if err != nil || res.Refused {
		t.Fatalf("reload = %+v, %v", res, err)
	}
	writeDoc(t, docs, "running.json")

	awaitCommits(t, docs, 2)
}

// emptyBareRepo writes the least git takes for a bare repo, with no process.
func emptyBareRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	testutil.Mkdir(t, filepath.Join(dir, "objects"))
	testutil.Mkdir(t, filepath.Join(dir, "refs"))
	testutil.WriteFile(t, dir, "HEAD", "ref: refs/heads/main\n")
	return dir
}

// awaitPushed waits for n commits on any branch of the bare repo: its HEAD need
// not name the branch the docs repo pushes.
func awaitPushed(t *testing.T, remote string, n int) {
	t.Helper()
	var got int
	if !servertest.Poll(5*time.Second, func() bool {
		entries, _ := git.LogEntries(remote, "--branches", 10)
		got = len(entries)
		return got >= n
	}) {
		t.Fatalf("waited for %d pushed commits in %s, got %d", n, remote, got)
	}
}

func TestDocsStore_PushesEachCommitToThePushRemote(t *testing.T) {
	t.Parallel()
	docs, env := docsDir(t)
	remote := emptyBareRepo(t)
	writeDoc(t, docs, "down.json")

	servertest.StartWithStore(t, t.TempDir(), env, func(c *server.Config) {
		c.StoreCommitDebounce = time.Hour
		c.DocsPushRemote = remote
	})

	awaitPushed(t, remote, 1)
}

func TestDocsStore_AReloadedPushRemoteAppliesToTheNextCommit(t *testing.T) {
	t.Parallel()
	docs, env := docsDir(t)
	remote := emptyBareRepo(t)
	store := t.TempDir()
	path := filepath.Join(t.TempDir(), "config.json")
	writeDoc(t, docs, "down.json")
	h := servertest.StartWithStore(t, store, env, servertest.WithConfigFile(path), func(c *server.Config) {
		c.StoreCommitDebounce = time.Hour
	})
	awaitCommits(t, docs, 1)

	servertest.WriteConfig(t, path, store, map[string]any{
		"docs-store": map[string]any{"push-remote": remote},
	})
	res, err := h.Client.Admin.ReloadConfig(context.Background())
	if err != nil || res.Refused {
		t.Fatalf("reload = %+v, %v", res, err)
	}
	writeDoc(t, docs, "running.json")
	if err := h.Client.Presentations.Changed(context.Background()); err != nil {
		t.Fatal(err)
	}

	awaitPushed(t, remote, 2)
}

func TestDocsStore_AMissingPushRemoteKeepsTheLocalCommit(t *testing.T) {
	t.Parallel()
	docs, env := docsDir(t)
	writeDoc(t, docs, "down.json")
	h := servertest.StartWithStore(t, t.TempDir(), env, func(c *server.Config) {
		c.StoreCommitDebounce = time.Hour
		c.DocsPushRemote = filepath.Join(docs, "missing")
	})
	awaitCommits(t, docs, 1)
	writeDoc(t, docs, "written.json")

	if err := h.Client.Presentations.Changed(context.Background()); err != nil {
		t.Fatal(err)
	}

	if got := repoLog(docs); len(got) != 2 {
		t.Errorf("log = %q, want the commit despite the failed push", got)
	}
	var dir string
	logged := func() bool {
		data, _ := os.ReadFile(server.LogPath(h.StateDir))
		for line := range strings.Lines(string(data)) {
			var entry struct{ Msg, Dir string }
			if json.Unmarshal([]byte(line), &entry) == nil && entry.Msg == "store push failed" {
				dir = entry.Dir
				return true
			}
		}
		return false
	}
	if !servertest.Poll(5*time.Second, logged) {
		t.Fatal("the server log has no failed push")
	}
	if dir != docs {
		t.Errorf("dir = %q, want %q", dir, docs)
	}
}

func TestDocsStore_ATicketEditIsNotCommittedInDocs(t *testing.T) {
	t.Parallel()
	docs, env := docsDir(t)
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "epic", "01", "first", "")
	servertest.StartWithStore(t, store, env, pollOnly, func(c *server.Config) {
		c.StoreCommitDebounce = 100 * time.Millisecond
	})
	awaitCommits(t, store, 1)

	writeDoc(t, filepath.Join(store, "proj"), "edit.json")

	awaitCommits(t, store, 2)
	if _, err := os.Stat(filepath.Join(docs, ".git")); err != nil {
		t.Errorf("no docs repo: %v", err)
	}
	if got := repoLog(docs); len(got) != 0 {
		t.Errorf("docs log = %q, want no commit", got)
	}
}
