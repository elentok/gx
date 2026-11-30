package basetree

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/git"
)

// mirrorTests makes tree's Go test files match those of top's working tree, for
// every one that differs from commit, and returns their paths. A file deleted in
// top is deleted in tree too, or a moved test would be declared twice.
func mirrorTests(top, tree, commit string) ([]string, error) {
	changed, err := git.ChangedSince(top, commit)
	if err != nil {
		return nil, err
	}
	var tests []string
	for _, path := range changed {
		if !isGoTestPath(path) {
			continue
		}
		if err := mirrorFile(filepath.Join(top, path), filepath.Join(tree, path)); err != nil {
			return nil, err
		}
		tests = append(tests, path)
	}
	return tests, nil
}

// isGoTestPath reports whether a slash-separated path is a Go test file or test
// data.
func isGoTestPath(path string) bool {
	return strings.HasSuffix(path, "_test.go") || slices.Contains(strings.Split(path, "/"), "testdata")
}

// mirrorFile makes to a copy of from, a file or a symlink, and removes to when
// from is gone.
func mirrorFile(from, to string) error {
	info, err := os.Lstat(from)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	// Writing through a symlink of the base could leave the checkout.
	if removeErr := os.Remove(to); removeErr != nil && !errors.Is(removeErr, fs.ErrNotExist) {
		return removeErr
	}
	// A directory here is a submodule, which the checkout has no content for.
	if err != nil || info.IsDir() {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		target, err := os.Readlink(from)
		if err != nil {
			return err
		}
		return os.Symlink(target, to)
	}
	data, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return os.WriteFile(to, data, info.Mode().Perm())
}
