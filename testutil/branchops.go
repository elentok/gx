package testutil

import "testing"

// Checkout runs `git checkout` with args, such as "-b", "feat".
func Checkout(t *testing.T, dir string, args ...string) {
	t.Helper()
	mustGit(t, dir, append([]string{"checkout"}, args...)...)
}

// CherryPick applies rev onto the checked-out branch.
func CherryPick(t *testing.T, dir, rev string) {
	t.Helper()
	mustGit(t, dir, "cherry-pick", rev)
}

// CommitEmpty makes a commit that changes no file.
func CommitEmpty(t *testing.T, dir, message string) {
	t.Helper()
	mustGit(t, dir, "commit", "--allow-empty", "-m", message)
}

// MoveFile renames a tracked file and stages the rename.
func MoveFile(t *testing.T, dir, from, to string) {
	t.Helper()
	mustGit(t, dir, "mv", from, to)
}

// MergeCommit merges rev into the checked-out branch, always with a merge commit.
func MergeCommit(t *testing.T, dir, rev string) {
	t.Helper()
	mustGit(t, dir, "merge", "--no-ff", "-m", "merge "+rev, rev)
}

// MergeNoCommit merges revs into the checked-out branch and leaves the merge
// commit to the caller, so the caller can add changes to it.
func MergeNoCommit(t *testing.T, dir string, revs ...string) {
	t.Helper()
	mustGit(t, dir, append([]string{"merge", "--no-ff", "--no-commit"}, revs...)...)
}

// MergeSquash stages the whole of rev on the checked-out branch.
func MergeSquash(t *testing.T, dir, rev string) {
	t.Helper()
	mustGit(t, dir, "merge", "--squash", rev)
}

// SetConfig sets a key in the repo's git config.
func SetConfig(t *testing.T, dir, key, value string) {
	t.Helper()
	mustGit(t, dir, "config", key, value)
}

// ResetHard moves the checked-out branch and its files to rev.
func ResetHard(t *testing.T, dir, rev string) {
	t.Helper()
	mustGit(t, dir, "reset", "--hard", rev)
}
