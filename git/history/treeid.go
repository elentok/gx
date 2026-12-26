package history

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/internal/run"
)

// TreeID writes a tree of dir's whole working tree (tracked and untracked
// files, minus ignored ones) and returns its id. The tree is built in a
// temporary index, so the real index and every ref stay untouched, and the id
// is the same for the same content however it is staged or committed.
func TreeID(dir string) (string, error) {
	tmp, err := os.MkdirTemp("", "gx-treeid-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	env := append(run.NonInteractiveEnv(), "GIT_INDEX_FILE="+filepath.Join(tmp, "index"))
	if _, err := git.RevParse(dir, "HEAD"); err == nil {
		if _, _, err := run.WithEnv(dir, env, []string{"read-tree", "HEAD"}); err != nil {
			return "", err
		}
	}
	if _, _, err := run.WithEnv(dir, env, []string{"add", "-A"}); err != nil {
		return "", err
	}
	tree, _, err := run.WithEnv(dir, env, []string{"write-tree"})
	return tree, err
}

// TreeIDWithout returns the id of tree with the files that leaveOut accepts
// removed; leaveOut gets paths relative to tree. It uses a temporary index, as
// TreeID does.
func TreeIDWithout(dir, tree string, leaveOut func(path string) bool) (string, error) {
	tmp, err := os.MkdirTemp("", "gx-treeid-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	env := append(run.NonInteractiveEnv(), "GIT_INDEX_FILE="+filepath.Join(tmp, "index"))
	if _, _, err := run.WithEnv(dir, env, []string{"read-tree", tree}); err != nil {
		return "", err
	}
	files, _, err := run.WithEnv(dir, env, []string{"ls-files", "-z"})
	if err != nil {
		return "", err
	}
	remove := []string{"update-index", "--force-remove", "--"}
	for path := range strings.SplitSeq(files, "\x00") {
		if path != "" && leaveOut(path) {
			remove = append(remove, path)
		}
	}
	if _, _, err := run.WithEnv(dir, env, remove); err != nil {
		return "", err
	}
	id, _, err := run.WithEnv(dir, env, []string{"write-tree"})
	return id, err
}
