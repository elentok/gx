// Package skilltext holds the helpers that tests use to read skill text, and
// the tests that pin the rules written in that text.
package skilltext

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ReadFile returns the file's content.
func ReadFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%s): %v", path, err)
	}
	return string(data)
}

// NormalizeSpace collapses every whitespace run (including line wraps) to one space.
func NormalizeSpace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// MarkdownFiles is every markdown file under the roots. With no root it walks
// the working directory, which must then be the bundle directory.
func MarkdownFiles(t *testing.T, roots ...string) []string {
	t.Helper()
	if len(roots) == 0 {
		roots = []string{"."}
	}
	var found []string
	for _, root := range roots {
		before := len(found)
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() && strings.HasSuffix(path, ".md") {
				found = append(found, path)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walking %s: %v", root, err)
		}
		if len(found) == before {
			t.Fatalf("no markdown files found in %s", root)
		}
	}
	return found
}
