package imagestore

import (
	"os"
	"path/filepath"

	"github.com/elentok/gx/server/wire"
)

// ImagesDir is the folder of the saved images, inside a session's or a draft's
// own folder.
const ImagesDir = "images"

// SaveAttachment stores one upload under dir. The bytes decide whether it is an
// image; only a named upload may be anything else.
func SaveAttachment(dir string, named bool, name string, data []byte) (wire.SessionImageResult, error) {
	if named && !IsImage(data) {
		return SaveFile(filepath.Join(dir, FilesDir), name, data)
	}
	return Save(filepath.Join(dir, ImagesDir), data)
}

// RemoveAttachment deletes the image or file id under dir and reports its file
// name. found is false when dir holds neither.
func RemoveAttachment(dir, id string) (name string, found bool, err error) {
	name, found, err = Remove(filepath.Join(dir, ImagesDir), id)
	if found || err != nil {
		return name, found, err
	}
	return RemoveFile(filepath.Join(dir, FilesDir), id)
}

// FindAttachment is the path of the image or file id under dir. isFile is true
// for a file.
func FindAttachment(dir, id string) (path string, isFile, ok bool) {
	if path, ok = Find(filepath.Join(dir, ImagesDir), id); ok {
		return path, false, true
	}
	path, ok = FindFile(filepath.Join(dir, FilesDir), id)
	return path, ok, ok
}

// PromptFiles describes the ids that name a saved file under dir, in order. It
// is never nil, so an answer lists [] and not null.
func PromptFiles(dir string, ids []string) []wire.PromptFile {
	files := []wire.PromptFile{}
	for _, id := range ids {
		path, ok := FindFile(filepath.Join(dir, FilesDir), id)
		if !ok {
			continue
		}
		f := wire.PromptFile{ID: id, Name: filepath.Base(path)}
		if info, err := os.Stat(path); err == nil {
			size := info.Size()
			f.Size = &size
		}
		files = append(files, f)
	}
	return files
}
