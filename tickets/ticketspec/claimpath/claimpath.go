// Package claimpath resolves the file paths a ticket body claims.
package claimpath

import (
	"os"
	"path/filepath"
)

// Resolve joins a claimed path to the repo root. gx check prints Playwright
// specs relative to webui/, so a path missing at the root is tried there. The
// root wins when both exist, and the root path comes back when neither does.
func Resolve(root, claimed string) string {
	path := filepath.FromSlash(claimed)
	if filepath.IsAbs(path) {
		return path
	}
	atRoot := filepath.Join(root, path)
	if exists(atRoot) {
		return atRoot
	}
	if atWebui := filepath.Join(root, "webui", path); exists(atWebui) {
		return atWebui
	}
	return atRoot
}

// HasModule reports whether claimed names a TypeScript module the way an import
// writes it, without the extension. The case must match, which a stat on macOS
// ignores.
func HasModule(root, claimed string) bool {
	for _, ext := range []string{".ts", ".tsx"} {
		if path := Resolve(root, claimed+ext); exists(path) && HasExactName(path) {
			return true
		}
	}
	return false
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
