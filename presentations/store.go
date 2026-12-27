package presentations

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/projectlock"
)

// File is the slides.json of a presentation, in the docs folder under gx's data
// dir. projectFolder is the project's folder name in the ticket store.
func File(dataDir, projectFolder, name string) string {
	return filepath.Join(projectDocs(dataDir, projectFolder), name, "slides.json")
}

// projectDocs is the folder that holds a project's presentations.
func projectDocs(dataDir, projectFolder string) string {
	return filepath.Join(config.DocsDir(dataDir), projectFolder)
}

// CheckName refuses a name that is not one plain, visible folder name. Every
// name passes it before it becomes a path.
func CheckName(name string) error {
	if name == "" || strings.HasPrefix(name, ".") || strings.ContainsAny(name, "/:\\") {
		return fmt.Errorf("invalid presentation name %q", name)
	}
	return nil
}

// ErrStale refuses a save whose base is not the file's revision.
var ErrStale = errors.New("the presentation changed")

// ErrNoPresentation says a presentation does not exist. It is not
// fs.ErrNotExist, which a missing source image gives.
var ErrNoPresentation = errors.New("no such presentation")

// noPresentation turns the error of reaching a presentation's file into
// ErrNoPresentation when the file is missing.
func noPresentation(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return ErrNoPresentation
	}
	return err
}

// Read returns the bytes of the presentation at path.
func Read(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, noPresentation(err)
	}
	return data, nil
}

// Create writes data as a new presentation at path, after every check.
func Create(path string, data []byte) (warnings []string, err error) {
	encoded, warnings, err := prepare(path, data)
	if err != nil {
		return nil, err
	}
	// The folder comes before the lock: the lock resolves symlinks only for a
	// path that exists, so two writers could otherwise take different locks.
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	unlock, err := lock(path)
	if err != nil {
		return nil, err
	}
	defer unlock()
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		if err != nil {
			return nil, err
		}
		return nil, fs.ErrExist
	}
	return warnings, fsutil.WriteFileAtomic(path, encoded)
}

// Save replaces the presentation at path if base is still its revision.
func Save(path string, data []byte, base string) (warnings []string, err error) {
	// Locking needs the folder, and a missing presentation must not get one.
	if _, err := os.Stat(path); err != nil {
		return nil, noPresentation(err)
	}
	encoded, warnings, err := prepare(path, data)
	if err != nil {
		return nil, err
	}
	unlock, err := lock(path)
	if err != nil {
		return nil, err
	}
	defer unlock()
	current, err := Read(path)
	if err != nil {
		return nil, err
	}
	if Revision(current) != base {
		return nil, ErrStale
	}
	return warnings, fsutil.WriteFileAtomic(path, encoded)
}

// writeChecker checks the diagrams of every write. It is a variable so that a
// test can give Create and Save a faulty one.
var writeChecker = diagramChecker{script: peleScript, limit: drawLimit}

// prepare checks data as the presentation at path and returns the bytes to write
// with the warnings.
func prepare(path string, data []byte) (encoded []byte, warnings []string, err error) {
	p, err := Parse(data)
	if err != nil {
		return nil, nil, err
	}
	if err := p.checkImages(path); err != nil {
		return nil, nil, err
	}
	unchecked, err := writeChecker.check(p)
	if err != nil {
		return nil, nil, err
	}
	encoded, err = p.Encode()
	return encoded, append(p.Warnings(), unchecked...), err
}

// lock makes the writes of the presentation at path run one at a time.
func lock(path string) (unlock func(), err error) {
	return projectlock.Exclusive(filepath.Dir(path))
}

// Revision names one state of a presentation's file.
func Revision(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}
