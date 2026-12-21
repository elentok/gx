// Package pathshadow hides commands from a PATH for fixtures and tests.
package pathshadow

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// HidePathNames is path with no command of those names on it. A directory that
// holds one is replaced by a directory under shadowRoot of symlinks to
// everything else in it, which keeps git and the other tools beside it
// reachable.
func HidePathNames(path, shadowRoot string, names ...string) string {
	var out []string
	for i, dir := range filepath.SplitList(path) {
		holds := slices.ContainsFunc(names, func(name string) bool {
			_, err := os.Lstat(filepath.Join(dir, name))
			return err == nil
		})
		if !holds {
			out = append(out, dir)
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		shadow := filepath.Join(shadowRoot, strconv.Itoa(i))
		if os.MkdirAll(shadow, 0o755) != nil {
			continue
		}
		for _, e := range entries {
			if !slices.Contains(names, e.Name()) {
				_ = os.Symlink(filepath.Join(dir, e.Name()), filepath.Join(shadow, e.Name()))
			}
		}
		out = append(out, shadow)
	}
	return strings.Join(out, string(os.PathListSeparator))
}
