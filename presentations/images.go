package presentations

import (
	"errors"
	"fmt"

	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/elentok/gx/server/imagestore"
	"github.com/elentok/gx/transcript"
)

// imagesDir is the folder of the images of the presentation at path.
func imagesDir(path string) string {
	return filepath.Join(filepath.Dir(path), "images")
}

// AddImage copies the image at source into the presentation at path and returns
// the name gx gave the copy.
func AddImage(path, source string) (name string, err error) {
	if _, err := os.Stat(path); err != nil {
		return "", noPresentation(err)
	}
	data, err := readImage(source)
	if err != nil {
		return "", err
	}
	res, err := imagestore.Save(imagesDir(path), data)
	if err != nil {
		return "", err
	}
	if res.Refused {
		return "", fmt.Errorf("%s: %s", source, res.Message)
	}
	return res.Name, nil
}

// readImage reads at most one byte past the limit, which is enough to refuse a
// larger file.
func readImage(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(io.LimitReader(f, imagestore.MaxBytes+1))
}

// checkImages refuses a src that cannot be shown from the folder of path.
func (p *Presentation) checkImages(path string) error {
	for where, c := range p.components() {
		if c.Type != "image" {
			continue
		}
		if err := checkImage(imagesDir(path), c.Src); err != nil {
			return fmt.Errorf("%s: src: %w", where, err)
		}
	}
	return nil
}

func checkImage(dir, src string) error {
	// The pattern is of a bare file name, so no src becomes a path out of dir.
	if _, _, ok := transcript.ParseSavedImageName(src); !ok {
		return fmt.Errorf("%q is not a name that `add-image` printed", src)
	}
	file := filepath.Join(dir, src)
	info, err := os.Lstat(file)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && !info.Mode().IsRegular()) {
		return fmt.Errorf("no image %s in this presentation", src)
	} else if err != nil {
		return err
	}
	data, err := readImage(file)
	if err != nil {
		return err
	}
	if _, refusal := imagestore.Check(data); refusal.Refused {
		return fmt.Errorf("%s: %s", src, refusal.Message)
	}
	return nil
}
