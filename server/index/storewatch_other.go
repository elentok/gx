//go:build !(darwin && cgo)

package index

import (
	"errors"
	"runtime"

	"github.com/fsnotify/fsnotify"
)

// NewStoreWatch watches every directory under root with fsnotify.
func NewStoreWatch(root string) (*StoreWatch, error) {
	return newFSNotifyStoreWatch(root)
}

// NewDirWatch reports changes to the files in dir. It refuses on macOS, where
// only kqueue is left without cgo: it opens an fd per file and a directory like
// the state dir holds very many.
func NewDirWatch(dir string) (*StoreWatch, error) {
	if runtime.GOOS == "darwin" {
		return nil, errors.New("watching a directory on macOS needs cgo")
	}
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	if err := w.Add(dir); err != nil {
		_ = w.Close()
		return nil, err
	}
	return serveFSNotify(w, func() {}), nil
}
