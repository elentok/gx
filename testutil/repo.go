package testutil

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// evalDir resolves symlinks in a directory path. On macOS, t.TempDir() returns
// /var/... which is a symlink to /private/var/..., while git resolves the real path.
func evalDir(t *testing.T, dir string) string {
	t.Helper()
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatalf("EvalSymlinks(%s): %v", dir, err)
	}
	return real
}

// RetryRemoveAll registers a cleanup that removes dir, retrying on failure.
// Register it right after creating dir so it runs before t.TempDir()'s own
// cleanup (t.Cleanup is LIFO). Retrying absorbs lingering background git
// processes (e.g. a status/refresh command still writing under .git) or
// macOS APFS races that cause os.RemoveAll to return ENOTEMPTY.
func RetryRemoveAll(t *testing.T, dir string) {
	t.Helper()
	t.Cleanup(func() {
		for range 40 {
			if os.RemoveAll(dir) == nil {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
	})
}

// TempRepo creates a regular git repo with one initial commit on "main".
func TempRepo(t *testing.T) string {
	t.Helper()
	dir := evalDir(t, t.TempDir())
	RetryRemoveAll(t, dir)
	if err := os.CopyFS(dir, os.DirFS(repoTemplate(t))); err != nil {
		t.Fatalf("copy repo template: %v", err)
	}
	return dir
}

// repoTemplateName is the shared template repo under os.TempDir(); bump the
// version whenever TempRepo's content changes.
const repoTemplateName = "gx-testutil-repo-template-v2"

// repoTemplate returns a repo TempRepo copies instead of running its seven
// git commands per test. Every test binary shares one template across runs:
// the first to need it builds it aside and renames it into place.
func repoTemplate(t *testing.T) string {
	t.Helper()
	return installRepoTemplate(t, filepath.Join(os.TempDir(), repoTemplateName))
}

// installTemplateMu serialises installs within a process. Across processes the
// rename is the arbiter, and nobody deletes a template another may be copying.
var installTemplateMu sync.Mutex

func templateReady(path string) bool {
	_, err := os.Stat(filepath.Join(path, ".git", "HEAD"))
	return err == nil
}

func installRepoTemplate(t *testing.T, path string) string {
	t.Helper()
	installTemplateMu.Lock()
	defer installTemplateMu.Unlock()
	if templateReady(path) {
		return path
	}
	tmp, err := os.MkdirTemp("", repoTemplateName+"-build-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmp) // a no-op once renamed into place
	mustGit(t, tmp, "init", "--initial-branch=main")
	configUser(t, tmp)
	WriteFile(t, tmp, "README.md", "# test")
	mustGit(t, tmp, "add", ".")
	mustGit(t, tmp, "commit", "-m", "initial")
	// A rename fails when another process installed first (its template is the
	// same) or when path is a stale directory without a HEAD, which macOS
	// leaves behind when it purges the temp dir one file at a time. Move a
	// stale one aside rather than deleting it, so a template that another
	// process finished meanwhile is never removed under its readers.
	err = os.Rename(tmp, path)
	if err != nil && !templateReady(path) {
		stale, merr := os.MkdirTemp("", repoTemplateName+"-stale-")
		if merr != nil {
			t.Fatal(merr)
		}
		defer os.RemoveAll(stale)
		_ = os.Remove(stale)
		_ = os.Rename(path, stale)
		err = os.Rename(tmp, path)
	}
	if err != nil && !templateReady(path) {
		t.Fatalf("install repo template: %v", err)
	}
	return path
}

// TempBareRepo creates a bare git repo by cloning a regular repo.
// The bare repo has one commit on "main", with remote tracking refs populated
// and main configured to track origin/main.
func TempBareRepo(t *testing.T) string {
	t.Helper()
	src := TempRepo(t)
	bare := evalDir(t, t.TempDir())
	// Remove the empty TempDir so git clone can create it cleanly
	os.RemoveAll(bare)
	RetryRemoveAll(t, bare)
	cloneBare(t, src, bare)
	// Configure origin to populate refs/remotes/origin/* on fetch (bare clones
	// use refs/heads/* by default), then fetch so remote tracking refs exist.
	mustGit(t, bare, "config", "remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*")
	mustGit(t, bare, "fetch", "origin")
	mustGit(t, bare, "branch", "--set-upstream-to=origin/main", "main")
	return bare
}

// TempBareRepoWithMainWorktreeAhead creates a bare repo where local main is one
// commit behind origin/main. The repo contains a linked worktree for main
// (at the old tip) plus a linked worktree for each name in featureNames.
//
// This lets tests verify that the view refreshes after pulling main: before the
// pull feature branches show base-status ✓ (rebased on old main); after the
// pull, main advances and they show ✗.
func TempBareRepoWithMainWorktreeAhead(t *testing.T, featureNames ...string) string {
	t.Helper()
	src := TempRepo(t)

	// Add a second commit to src so origin/main is ahead of the first commit.
	WriteFile(t, src, "v2.txt", "second commit")
	mustGit(t, src, "add", ".")
	mustGit(t, src, "commit", "-m", "second commit on main")

	// Clone src as a bare repo (acquires both commits; local main = C2 = origin/main).
	bare := evalDir(t, t.TempDir())
	os.RemoveAll(bare)
	RetryRemoveAll(t, bare)
	cloneBare(t, src, bare)
	mustGit(t, bare, "config", "remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*")
	mustGit(t, bare, "fetch", "origin")
	mustGit(t, bare, "branch", "--set-upstream-to=origin/main", "main")

	// Reset local main back to C1 so the repo has something to pull.
	mustGit(t, bare, "update-ref", "refs/heads/main", "HEAD~1")

	// Add a linked worktree for main (at C1).
	mainWt := filepath.Join(bare, "main")
	mustGit(t, bare, "worktree", "add", mainWt, "main")
	configUser(t, mainWt)

	// Add feature worktrees branched from C1.
	for _, name := range featureNames {
		wtDir := filepath.Join(bare, name)
		mustGit(t, bare, "worktree", "add", "-b", name, wtDir)
		configUser(t, wtDir)
		WriteFile(t, wtDir, "file.txt", name)
		mustGit(t, wtDir, "add", ".")
		mustGit(t, wtDir, "commit", "-m", "add "+name)
	}
	return bare
}

// TempBareRepoWithWorktrees creates a bare repo with linked worktrees.
// Each name results in a branch and a worktree directory under the bare repo.
func TempBareRepoWithWorktrees(t *testing.T, names ...string) string {
	t.Helper()
	repoDir := TempBareRepo(t)
	for _, name := range names {
		wtDir := filepath.Join(repoDir, name)
		mustGit(t, repoDir, "worktree", "add", "-b", name, wtDir)
		configUser(t, wtDir)
		WriteFile(t, wtDir, "file.txt", name)
		mustGit(t, wtDir, "add", ".")
		mustGit(t, wtDir, "commit", "-m", "add "+name)
	}
	return repoDir
}

// TempRepoWithLinkedWorktree creates a regular (non-bare) git repo with a
// linked worktree under <repo>/.worktrees/<name>, matching the layout gx
// creates for linked worktrees of a regular repo. Returns the repo root and
// the worktree directory.
func TempRepoWithLinkedWorktree(t *testing.T, name string) (repoDir, wtDir string) {
	t.Helper()
	repoDir = TempRepo(t)
	wtDir = filepath.Join(repoDir, ".worktrees", name)
	mustGit(t, repoDir, "worktree", "add", "-b", name, wtDir)
	configUser(t, wtDir)
	return repoDir, wtDir
}

// TempDotBareRepoWithWorktrees creates a .bare-style repo layout:
//
//	outer/
//	  .bare/   ← actual bare git repo
//	  .git      ← "gitdir: ./.bare"
//	  <name>/  ← linked worktrees
//
// Returns the outer directory path.
func TempDotBareRepoWithWorktrees(t *testing.T, names ...string) string {
	t.Helper()
	src := TempRepo(t)
	outer := evalDir(t, t.TempDir())
	RetryRemoveAll(t, outer)

	bareDir := filepath.Join(outer, ".bare")
	cloneBare(t, src, bareDir)
	mustGit(t, bareDir, "config", "remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*")
	mustGit(t, bareDir, "fetch", "origin")
	mustGit(t, bareDir, "branch", "--set-upstream-to=origin/main", "main")

	// Write the .git pointer file so git recognises outer as the repo root.
	if err := os.WriteFile(filepath.Join(outer, ".git"), []byte("gitdir: ./.bare\n"), 0644); err != nil {
		t.Fatalf("write .git file: %v", err)
	}

	for _, name := range names {
		wtDir := filepath.Join(outer, name)
		mustGit(t, bareDir, "worktree", "add", "-b", name, wtDir)
		configUser(t, wtDir)
		WriteFile(t, wtDir, "file.txt", name)
		mustGit(t, wtDir, "add", ".")
		mustGit(t, wtDir, "commit", "-m", "add "+name)
	}
	return outer
}

// WriteFile writes content to a file inside dir, creating it and its parent
// directories if needed.
func WriteFile(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("WriteFile %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("WriteFile %s: %v", path, err)
	}
}

// EnsureEpicTicketMD creates epicDir and gives it a minimal open ticket.md
// unless it already has one, so a test can still write its own before or after.
func EnsureEpicTicketMD(t *testing.T, epicDir string) {
	t.Helper()
	Mkdir(t, epicDir)
	path := filepath.Join(epicDir, "ticket.md")
	if _, err := os.Stat(path); err == nil {
		return
	}
	WriteFile(t, epicDir, "ticket.md", "---\nstatus: open\n---\n")
}

// cloneBare clones src as a bare repo at dest. A clone does not copy repo
// config, so the maintenance setting is written into the new repo.
func cloneBare(t *testing.T, src, dest string) {
	t.Helper()
	mustGit(t, ".", "clone", "--bare", src, dest)
	mustGit(t, dest, "config", "maintenance.auto", "false")
}

// configUser also turns off auto maintenance in the repo's own config: a commit
// otherwise starts a detached `git maintenance run --auto` that can outlive
// the test, and its lock file under .git/objects makes t.TempDir's cleanup fail
// with "directory not empty". Repo config reaches git calls that product code
// makes on the repo too, which a process env setting would reach only by
// changing the whole test process.
func configUser(t *testing.T, dir string) {
	t.Helper()
	mustGit(t, dir, "config", "user.email", "test@test.com")
	mustGit(t, dir, "config", "user.name", "Test")
	mustGit(t, dir, "config", "gc.auto", "0")
	mustGit(t, dir, "config", "gc.autoDetach", "false")
	mustGit(t, dir, "config", "maintenance.auto", "false")
}

// Mkdir creates a directory, failing the test if it can't.
func Mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0755); err != nil {
		t.Fatalf("Mkdir %s: %v", path, err)
	}
}

// CommitAll stages all changes in dir and creates a commit with the given message.
func CommitAll(t *testing.T, dir, message string) {
	t.Helper()
	mustGit(t, dir, "add", ".")
	mustGit(t, dir, "commit", "-m", message)
}

// AppendEmptyCommits adds count commits to an existing branch in one Git process.
// Each commit keeps its parent's tree, so the index and worktree stay in sync.
func AppendEmptyCommits(t *testing.T, dir, branch string, count int) {
	t.Helper()
	ref := "refs/heads/" + branch
	var input strings.Builder
	timestamp := time.Now().Unix()
	for i := range count {
		message := fmt.Sprintf("empty %d\n", i)
		fmt.Fprintf(&input, "commit %s\ncommitter Test <test@test.com> %d +0000\ndata %d\n%s\n", ref, timestamp, len(message), message)
		if i == 0 {
			// ^0 resolves the existing branch tip before fast-import updates it.
			fmt.Fprintf(&input, "from %s^0\n", ref)
		}
		input.WriteByte('\n')
	}
	input.WriteString("done\n")
	cmd := exec.Command("git", "fast-import", "--quiet", "--done")
	cmd.Dir = dir
	cmd.Env = os.Environ()
	cmd.Stdin = strings.NewReader(input.String())
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git fast-import in %s: %v\n%s", dir, err, output)
	}
}

// SetBranchUpstream sets the upstream tracking reference for a local branch.
func SetBranchUpstream(t *testing.T, dir, branch, upstream string) {
	t.Helper()
	mustGit(t, dir, "branch", "--set-upstream-to="+upstream, branch)
}

// PushBranchWithUpstream pushes branch to remote and sets the upstream tracking ref.
func PushBranchWithUpstream(t *testing.T, dir, remote, branch string) {
	t.Helper()
	mustGit(t, dir, "push", "--set-upstream", remote, branch)
}

// TempRepoWithThreeCommits creates a regular git repo with three commits:
//   - "initial": README.md
//   - "middle":  a.txt ("a original\n"), b.txt ("b original\n")
//   - "tip":     c.txt ("c original\n")
func TempRepoWithThreeCommits(t *testing.T) string {
	t.Helper()
	dir := TempRepo(t)
	WriteFile(t, dir, "a.txt", "a original\n")
	WriteFile(t, dir, "b.txt", "b original\n")
	CommitAll(t, dir, "middle")
	WriteFile(t, dir, "c.txt", "c original\n")
	CommitAll(t, dir, "tip")
	return dir
}

// TempRepoWithConflictSetup creates a regular git repo where amending "middle"
// with any change to a.txt will conflict with "tip":
//   - "initial": README.md
//   - "middle":  a.txt ("line from middle\n")
//   - "tip":     a.txt ("line from tip\n") — same file, different content
func TempRepoWithConflictSetup(t *testing.T) string {
	t.Helper()
	dir := TempRepo(t)
	WriteFile(t, dir, "a.txt", "line from middle\n")
	CommitAll(t, dir, "middle")
	WriteFile(t, dir, "a.txt", "line from tip\n")
	CommitAll(t, dir, "tip")
	return dir
}

// AmendLastCommit adds a marker file and amends the last commit, changing its hash.
func AmendLastCommit(t *testing.T, dir string) {
	t.Helper()
	WriteFile(t, dir, ".amend-marker", "amended")
	mustGit(t, dir, "add", ".")
	mustGit(t, dir, "commit", "--amend", "--no-edit")
}

// mustGit turns auto maintenance off per command for the commands that run
// before the repo config exists.
func mustGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	mustRun(t, dir, "git", append([]string{"-c", "maintenance.auto=false"}, args...)...)
}

// MustGitExported runs a git command in dir, failing the test on error.
// It is the exported equivalent of mustGit for use in other packages.
func MustGitExported(t *testing.T, dir string, args ...string) {
	t.Helper()
	mustGit(t, dir, args...)
}

func mustRun(t *testing.T, dir, name string, args ...string) {
	t.Helper()
	runOutput(t, dir, name, args...)
}

// runOutput runs a command and returns its combined output, failing the test on error.
func runOutput(t *testing.T, dir, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = os.Environ()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("run %s %v in %s: %v\n%s", name, args, dir, err, out)
	}
	return string(out)
}
