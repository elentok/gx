package harness

import (
	"os"
	"path/filepath"
)

// VerificationWritableRoots creates the gx check and brief output directories
// so Codex can write those logs without granting the whole gx data directory.
func VerificationWritableRoots(dataDir string) []string {
	var roots []string
	for _, name := range []string{"check", "brief"} {
		dir := filepath.Join(dataDir, name)
		if err := os.MkdirAll(dir, 0o700); err == nil {
			roots = append(roots, dir)
		}
	}
	return roots
}
