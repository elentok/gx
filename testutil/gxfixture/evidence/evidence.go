// Package evidence copies a fixture's server log and store files out of its
// temp root, so a failed test can still read them after the root is removed.
package evidence

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// Cap is how much of one file the evidence keeps: its last bytes.
const Cap = 5 << 20

// sources are the parts of the root worth reading after a failed test.
var sources = []string{"server.out", "state", "data", filepath.Join("home", ".claude"), filepath.Join("home", ".codex")}

// Save copies the sources of root into dst, keeping relative paths. It never
// fails the caller: errors go to stderr, so the root is still removed.
func Save(root, dst string) {
	if dst == "" {
		return
	}
	for _, src := range sources {
		if err := Copy(filepath.Join(root, src), filepath.Join(dst, src)); err != nil {
			fmt.Fprintln(os.Stderr, "gxfixture: evidence:", err)
		}
	}
}

// Copy copies regular files and directories only: a FIFO would block the open
// forever, and a socket or symlink is no evidence. A missing src is skipped.
func Copy(src, dst string) error {
	var first error
	keep := func(err error) {
		if first == nil {
			first = err
		}
	}
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if !os.IsNotExist(err) {
				keep(err)
			}
			return nil
		}
		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dst, rel)
		switch {
		case d.IsDir():
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			keep(os.MkdirAll(target, 0o755))
		case d.Type().IsRegular():
			keep(copyTail(path, target))
		}
		return nil
	})
	keep(err)
	return first
}

// copyTail copies the last Cap bytes of src to dst.
func copyTail(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if st, err := in.Stat(); err == nil && st.Size() > Cap {
		if _, err := in.Seek(st.Size()-Cap, io.SeekStart); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}
