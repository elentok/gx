// Package repowalk reads the file tree of a checkout for the claim lint.
package repowalk

import (
	"io/fs"
	"path/filepath"
)

// Files calls fn for every file under root, outside the folders named in
// skipDirs. An unreadable path is left out.
func Files(root string, skipDirs map[string]bool, fn func(path string, d fs.DirEntry)) {
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
		case !d.IsDir():
			fn(p, d)
		case skipDirs[d.Name()] && p != root:
			return filepath.SkipDir
		}
		return nil
	})
}
