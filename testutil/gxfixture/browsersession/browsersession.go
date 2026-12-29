// Package browsersession names a worktree's playwright-cli browser session and
// the folder that lists it, the same way for every command of one caller.
package browsersession

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
)

// DirEnv names the folder where playwright-cli keeps its session list.
const DirEnv = "PWTEST_DAEMON_SESSION_DIR"

// DefaultDir is the folder playwright-cli uses without DirEnv (`baseDaemonDir`
// in playwright-core).
func DefaultDir(goos, home, xdgCacheHome string) string {
	cache := filepath.Join(home, "Library", "Caches")
	if goos != "darwin" {
		cache = xdgCacheHome
		if cache == "" {
			cache = filepath.Join(home, ".cache")
		}
	}
	return filepath.Join(cache, "ms-playwright", "daemon")
}

// Name is the session name of worktree for the session list in dir ("" is the
// default one). Another list gets another name, so that the browsers of two
// lists are told apart.
func Name(worktree, dir, defaultDir string) string {
	name := filepath.Base(worktree)
	if dir == "" || filepath.Clean(dir) == filepath.Clean(defaultDir) {
		return name
	}
	sum := sha256.Sum256([]byte(filepath.Clean(dir)))
	return name + "-" + hex.EncodeToString(sum[:3])
}

// Dir is the caller's session list folder, else the default one.
func Dir() (string, error) {
	if dir := os.Getenv(DirEnv); dir != "" {
		return dir, nil
	}
	return realDefaultDir()
}

// Current is this process's session name and folder for worktree.
func Current(worktree string) (name, dir string, err error) {
	def, err := realDefaultDir()
	if err != nil {
		return "", "", err
	}
	if dir, err = Dir(); err != nil {
		return "", "", err
	}
	return Name(worktree, dir, def), dir, nil
}

// realDefaultDir takes the home from the user account: the fixture env replaces
// HOME, and a command that sourced it must still agree with one that did not.
func realDefaultDir() (string, error) {
	account, err := user.Current()
	if err != nil {
		return "", err
	}
	return DefaultDir(runtime.GOOS, account.HomeDir, os.Getenv("XDG_CACHE_HOME")), nil
}
