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

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
