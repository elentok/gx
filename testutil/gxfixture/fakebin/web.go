package fakebin

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"time"

	"github.com/elentok/gx/brief/childproc"
)

// buildInputs is what a vite build reads, the list of webui/e2e/global-setup.ts.
var buildInputs = []string{
	"src",
	"public",
	"index.html",
	"gallery.html",
	"package.json",
	"pnpm-lock.yaml",
	"vite.config.ts",
	"tsconfig.json",
}

func webIsCurrent(webuiDir string) bool {
	built, err := os.Stat(filepath.Join(webuiDir, "dist", "index.html"))
	if err != nil {
		return false
	}
	for _, input := range buildInputs {
		if changedAfter(filepath.Join(webuiDir, input), built.ModTime()) {
			return false
		}
	}
	return true
}

// changedAfter counts a directory's own time too, so a removed file shows. What
// cannot be read, other than a missing input, counts as changed.
func changedAfter(path string, t time.Time) bool {
	st, err := os.Stat(path)
	if err != nil {
		return !errors.Is(err, fs.ErrNotExist)
	}
	if st.ModTime().After(t) {
		return true
	}
	if !st.IsDir() {
		return false
	}
	entries, err := os.ReadDir(path)
	return err != nil || slices.ContainsFunc(entries, func(e fs.DirEntry) bool {
		return changedAfter(filepath.Join(path, e.Name()), t)
	})
}

// BuildWebIfStale is BuildWeb for a checkout whose bundle may already be current.
// dir is the repo root.
func BuildWebIfStale(dir string, force bool, status io.Writer, stop <-chan struct{}) error {
	if !force && webIsCurrent(filepath.Join(dir, "webui")) {
		_, err := fmt.Fprintln(status, "web UI build is current")
		return err
	}
	return BuildWeb(dir, status, stop)
}

// BuildWeb builds the bundle before gx embeds it.
func BuildWeb(dir string, status io.Writer, stop <-chan struct{}) error {
	// Run the target directly because the installed gx can be stale and brief.Run writes to real state.
	cmd := exec.Command("make", "web-build")
	cmd.Dir = dir
	cmd.Env = cmd.Environ()
	if err := childproc.RunQuiet(cmd, "make web-build", stop); err != nil {
		return err
	}
	_, err := fmt.Fprintln(status, "web UI built")
	return err
}
