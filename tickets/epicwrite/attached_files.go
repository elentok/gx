package epicwrite

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/elentok/gx/fsutil"
)

// AttachedFilesDir is the folder of an epic's files that git must not hold.
const AttachedFilesDir = ".attached-files"

const ignoreLine = AttachedFilesDir + "/"

// AttachedFile is a file to copy into an epic as <AttachedFilesDir>/<ID>/<name>.
// A folder per id lets two files with one name both arrive.
type AttachedFile struct{ ID, Src string }

// NewAttachedFileID is an id for a file that has none yet.
func NewAttachedFileID() (string, error) {
	var raw [4]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}

// AttachedPath is where CopyAttachedFiles puts f under epicDir.
func AttachedPath(epicDir string, f AttachedFile) string {
	return filepath.Join(epicDir, AttachedFilesDir, f.ID, filepath.Base(f.Src))
}

// ListAttachedFiles lists the attached files that epicDir holds.
func ListAttachedFiles(epicDir string) ([]AttachedFile, error) {
	root := filepath.Join(epicDir, AttachedFilesDir)
	ids, err := os.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var files []AttachedFile
	for _, id := range ids {
		if !id.IsDir() {
			continue
		}
		entries, err := os.ReadDir(filepath.Join(root, id.Name()))
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if e.Type().IsRegular() {
				files = append(files, AttachedFile{ID: id.Name(), Src: filepath.Join(root, id.Name(), e.Name())})
			}
		}
	}
	return files, nil
}

// FilesList is the "Files:" block of a map's initial prompt, naming where
// CopyAttachedFiles puts each file. It has no trailing newline.
func FilesList(files []AttachedFile, epicDir string) string {
	var b strings.Builder
	b.WriteString("Files:")
	for _, f := range files {
		b.WriteByte('\n')
		b.WriteString(AttachedPath(epicDir, f))
	}
	return b.String()
}

// CopyAttachedFiles copies each file into its id folder under epicDir. The
// caller runs IgnoreAttachedFiles first.
func CopyAttachedFiles(files []AttachedFile, epicDir string) error {
	for _, f := range files {
		if err := fsutil.CopyFiles([]string{f.Src}, filepath.Dir(AttachedPath(epicDir, f))); err != nil {
			return err
		}
	}
	return nil
}

var ignoreMu sync.Mutex

// IgnoreAttachedFiles makes sure the .gitignore of the ticket store at root
// keeps the attached files out of git. The lines already there stay.
func IgnoreAttachedFiles(root string) error {
	ignoreMu.Lock()
	defer ignoreMu.Unlock()
	path := filepath.Join(root, ".gitignore")
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if slices.Contains(strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n"), ignoreLine) {
		return nil
	}
	if len(data) > 0 && data[len(data)-1] != '\n' {
		data = append(data, '\n')
	}
	return os.WriteFile(path, append(data, ignoreLine+"\n"...), 0o644)
}
