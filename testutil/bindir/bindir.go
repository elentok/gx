// Package bindir checks a prebuilt test-binary directory.
package bindir

import (
	"fmt"
	"os"
	"path/filepath"
)

// CheckBinDir checks that dir (from GX_TEST_FIXTURE_BIN_DIR) is absolute and
// holds each named executable regular file.
func CheckBinDir(dir string, names ...string) error {
	if !filepath.IsAbs(dir) {
		return fmt.Errorf("GX_TEST_FIXTURE_BIN_DIR must be an absolute path: %q", dir)
	}
	for _, name := range names {
		path := filepath.Join(dir, name)
		info, err := os.Stat(path)
		if err != nil {
			return fmt.Errorf("GX_TEST_FIXTURE_BIN_DIR: %w", err)
		}
		if !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
			return fmt.Errorf("GX_TEST_FIXTURE_BIN_DIR: %q is not an executable file", path)
		}
	}
	return nil
}
