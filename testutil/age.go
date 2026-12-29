package testutil

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// AgedDate is the date AgeRepo gives a repo's refs; commit with it too.
const AgedDate = "2020-01-01T00:00:00Z"

// AmendAged redates the commit checked out in dir to AgedDate.
func AmendAged(t *testing.T, dir string) {
	t.Helper()
	cmd := exec.Command("git", "-c", "maintenance.auto=false", "commit", "--amend", "--no-edit", "--allow-empty", "--date", AgedDate)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_COMMITTER_DATE="+AgedDate)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("amend %s: %v\n%s", dir, err, out)
	}
}

// AgeRepo makes every branch of repo look untouched since AgedDate, apart from
// its commit date: it drops the branch reflogs and backdates the loose refs and
// files, which are the uncommitted ones a scan reads the time of.
func AgeRepo(repo string, files ...string) error {
	old, err := time.Parse(time.RFC3339, AgedDate)
	if err != nil {
		return err
	}
	gitDir := filepath.Join(repo, ".git")
	if err := os.RemoveAll(filepath.Join(gitDir, "logs", "refs", "heads")); err != nil {
		return err
	}
	err = filepath.WalkDir(filepath.Join(gitDir, "refs", "heads"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		return os.Chtimes(path, old, old)
	})
	if err != nil {
		return err
	}
	for _, file := range files {
		if err := os.Chtimes(file, old, old); err != nil {
			return err
		}
	}
	return nil
}
