package cleanupscan

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// StateToken names one state of something that can be removed: it changes when
// any of facts does.
func StateToken(facts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(facts, "\x00")))
	return hex.EncodeToString(sum[:16])
}

// filesToken is a StateToken over the path, size and change time of paths, which
// are relative to root.
func filesToken(root string, paths []string) string {
	facts := make([]string, 0, len(paths))
	for _, p := range paths {
		info, err := os.Lstat(filepath.Join(root, p))
		if err != nil {
			// A deleted file has only its path left.
			facts = append(facts, p)
			continue
		}
		facts = append(facts, fmt.Sprintf("%s %d %d", p, info.Size(), info.ModTime().UnixNano()))
	}
	return StateToken(facts...)
}

// allFiles lists every file under root, relative to it. What cannot be read is
// listed by its own path.
func allFiles(root string) []string {
	paths := []string{}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			if rel, relErr := filepath.Rel(root, p); relErr == nil {
				paths = append(paths, rel)
			}
		}
		return nil
	})
	return paths
}
