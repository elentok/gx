package designs

import (
	"errors"
	"io"
	"os"

	"github.com/elentok/gx/server/imagestore"
	"github.com/elentok/gx/tickets/epicwrite"
)

// newFile is a source of a New Design's map. id is the draft's id, or "" for a
// source that has none yet.
type newFile struct{ path, id string }

// isImageFile reports whether the bytes of path are an accepted image. The name
// and the size do not count.
func isImageFile(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	// The type detection reads no more than this.
	head := make([]byte, 512)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return false, err
	}
	return imagestore.IsImage(head[:n]), nil
}

// sortNewFiles splits sources into the map's images and its attached files.
func sortNewFiles(sources []newFile) (images []string, files []epicwrite.AttachedFile, err error) {
	for _, src := range sources {
		image, err := isImageFile(src.path)
		if err != nil {
			return nil, nil, err
		}
		if image {
			images = append(images, src.path)
			continue
		}
		if src.id == "" {
			if src.id, err = epicwrite.NewAttachedFileID(); err != nil {
				return nil, nil, err
			}
		}
		files = append(files, epicwrite.AttachedFile{ID: src.id, Src: src.path})
	}
	return images, files, nil
}
