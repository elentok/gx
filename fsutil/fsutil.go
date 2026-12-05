// Package fsutil holds small filesystem helpers shared across packages. It is
// a leaf package so any package can import it without an import cycle.
package fsutil

import (
	"os"
	"path/filepath"
)

// StillAt reports whether path still names the open file f. Whoever locks a file
// that others unlink must check it after the flock: a lock on an unlinked file
// excludes nobody.
func StillAt(f *os.File, path string) bool {
	held, heldErr := f.Stat()
	named, namedErr := os.Stat(path)
	return heldErr == nil && namedErr == nil && os.SameFile(held, named)
}

// WriteFileAtomic replaces path's content via a same-directory temp file plus
// rename, so a concurrent reader always sees either the old or the new content
// in full, never a torn/truncated write from an in-place os.WriteFile.
func WriteFileAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpPath)
		return err
	}
	if err := os.Chmod(tmpPath, 0o644); err != nil {
		os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		os.Remove(tmpPath)
		return err
	}
	return nil
}

// WriteFilePrivateAtomic is WriteFileAtomic for files only the owner may read:
// the temp file is created 0600 and keeps that mode.
func WriteFilePrivateAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
