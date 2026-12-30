// Package historyseed seeds the draft-history scenario's entries.
package historyseed

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/elentok/gx/server/drafthistory"
	"github.com/elentok/gx/server/imagestore"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

const (
	// tinyImageCap is smaller than one PNG, so an entry saved under it keeps no images.
	tinyImageCap = 1
	// fileCap drops an entry whose files are larger, and still holds the older
	// entries' images, which tinyImageCap would evict.
	fileCap = 64 << 10
)

// Seed stores the entries with the real draft history store, so the server reads
// them as it reads entries a person made. pngBase64 is the image every entry uses.
func Seed(stateDir string, list []spec.HistoryEntry, pngBase64 string) error {
	png, err := base64.StdEncoding.DecodeString(pngBase64)
	if err != nil {
		return err
	}
	src, err := os.MkdirTemp("", "draft-history-images")
	if err != nil {
		return err
	}
	defer os.RemoveAll(src)

	normal := drafthistory.New(stateDir)
	for n, h := range list {
		var paths []string
		for i := 0; i < h.Images; i++ {
			p := filepath.Join(src, fmt.Sprintf("%d-%d.png", n, i))
			if err := os.WriteFile(p, png, 0o644); err != nil {
				return err
			}
			paths = append(paths, p)
		}
		for i, f := range h.Files {
			p := filepath.Join(src, imagestore.FilesDir, fmt.Sprintf("%d-%d", n, i), f.Name)
			if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
				return err
			}
			if err := os.WriteFile(p, make([]byte, f.Bytes), 0o644); err != nil {
				return err
			}
			paths = append(paths, p)
		}
		var capBytes int64
		switch {
		case h.DropImages && len(h.Files) > 0:
			capBytes = fileCap
		case h.DropImages:
			capBytes = tinyImageCap
		}
		savedAt := time.Now().Add(-h.Age)
		store := drafthistory.NewWith(stateDir, capBytes, func() time.Time { return savedAt })
		l := drafthistory.List(h.List)
		e := drafthistory.Entry{
			Text: h.Text, Project: h.Project, Slug: h.Slug, Name: h.Name, Harness: h.Harness,
			Model: h.Model, Effort: h.Effort, Folder: h.Folder, Composer: drafthistory.Composer(h.Composer),
		}
		res, err := store.Save(l, e, paths)
		if err != nil || res != drafthistory.Saved {
			return fmt.Errorf("draft history entry %q: %v (result %v)", h.Text, err, res)
		}
		if !h.DeleteImages && len(h.DeleteFiles) == 0 {
			continue
		}
		// The new entry is the newest of its list.
		items, err := normal.List(l)
		if err != nil {
			return err
		}
		picked, err := normal.Load(l, items[0].ID)
		if err != nil {
			return err
		}
		for _, p := range picked.Paths {
			if !h.DeleteImages && !slices.Contains(h.DeleteFiles, filepath.Base(p)) {
				continue
			}
			if err := os.Remove(p); err != nil {
				return err
			}
		}
	}
	return nil
}
