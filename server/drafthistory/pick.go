package drafthistory

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/elentok/gx/server/imagestore"
	"github.com/elentok/gx/server/wire"
)

// Picked is an entry loaded for a restore, with the paths of its attachments.
type Picked struct {
	Entry Entry
	Paths []string
}

// Load reads one entry for a restore. A missing entry is os.ErrNotExist.
func (s *Store) Load(l List, id string) (Picked, error) {
	unlock := s.lock(l)
	defer unlock()
	es, err := s.read(l)
	if err != nil {
		return Picked{}, err
	}
	for _, e := range es {
		if e.ID == id {
			return Picked{Entry: e, Paths: s.paths(l, e)}, nil
		}
	}
	return Picked{}, os.ErrNotExist
}

// MissingNotice is the notice for a restore of e that skipped n attachments.
// It goes by the entry's names, so it holds when the file itself is gone.
func MissingNotice(e Entry, n int) string {
	noun := "images"
	if hasFile(e) {
		noun = "files"
	}
	return fmt.Sprintf("%d %s missing", n, noun)
}

// Restored says what Restore did to the page's attachments.
type Restored struct {
	// Changed is false when the page already equals the entry: nothing was touched.
	Changed bool
	// Images are the draft's new image and file ids, in the entry's order.
	Images []string
	// Missing counts the entry's attachments that could not be restored.
	Missing int
}

// compared keeps the fields a pick compares and clears the rest, so a pick
// keeps the page's other settings. Draft lists compare text, slug and name;
// Sent messages compare text only. Images are compared by sameAsNewest.
func compared(l List, e Entry) Entry {
	out := Entry{ID: e.ID, Images: e.Images, Text: e.Text}
	if l != Sent {
		out.Slug, out.Name = e.Slug, e.Name
	}
	return out
}

// Restore swaps a page's images and files for the entry's. The page is the draft's
// current text and settings (only what a pick changes matters) and pageImages
// are the ids under dir. The caller holds the draft's lock, so the page
// cannot change in between. In order: saveCurrent saves the page to its own
// list (the list's empty and repeat rules apply there), the entry's files are
// read into memory (saving the page can evict the entry from a full list),
// the page's images are removed and the entry's are saved as the draft's own.
// A page equal to the entry changes nothing.
func (s *Store) Restore(l List, p Picked, page Entry, dir string, pageImages []string, saveCurrent func() error) (Restored, error) {
	pagePaths := ImageFiles(dir, pageImages)
	if s.sameAsNewest(l, compared(l, p.Entry), compared(l, page), pagePaths) {
		return Restored{Images: pageImages}, nil
	}
	// Read before saving: the save can evict this entry from a full list.
	type attachment struct {
		fileName string
		data     []byte
	}
	var held []attachment
	missing := 0
	for _, path := range p.Paths {
		b, err := os.ReadFile(path)
		if err != nil {
			missing++
			continue
		}
		held = append(held, attachment{fileName(path), b})
	}
	if err := saveCurrent(); err != nil {
		return Restored{}, fmt.Errorf("save page to history: %w", err)
	}
	for _, id := range pageImages {
		if _, _, err := imagestore.RemoveAttachment(dir, id); err != nil {
			return Restored{}, err
		}
	}
	imagesDir := filepath.Join(dir, imagestore.ImagesDir)
	filesDir := filepath.Join(dir, imagestore.FilesDir)
	ids := []string{}
	for _, a := range held {
		var res wire.SessionImageResult
		var err error
		if a.fileName != "" {
			res, err = imagestore.SaveFile(filesDir, a.fileName, a.data)
		} else {
			res, err = imagestore.Save(imagesDir, a.data)
		}
		if err != nil {
			return Restored{}, err
		}
		if res.Refused {
			missing++
			continue
		}
		ids = append(ids, res.ID)
	}
	return Restored{Changed: true, Images: ids, Missing: missing}, nil
}
