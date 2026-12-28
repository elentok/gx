package presentations

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"time"

	wirelist "github.com/elentok/gx/server/wire/presentationlist"
)

// Shown is a presentation as a person is shown it.
type Shown struct {
	// Title is the folder name when the file has none or cannot be shown.
	Title  string
	Slides []wirelist.PresentationSlide
	// Reason says why the file cannot be shown at all. See View.
	Reason    string
	UpdatedAt time.Time
}

// ReadShown reads the presentation named name whose slides.json is at path. It
// returns ErrNoPresentation when there is no file. With any other error, Title
// is set, and so is UpdatedAt if the file could be examined.
func ReadShown(path, name string) (Shown, error) {
	s := Shown{Title: name}
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, ErrNoPresentation
	} else if err != nil {
		return s, err
	}
	s.UpdatedAt = info.ModTime()
	data, err := Read(path)
	if err != nil {
		return s, err
	}
	var title string
	title, s.Slides, s.Reason = View(data, func(src string) bool {
		_, ok := ImageFile(path, src)
		return ok
	})
	s.Title = cmp.Or(title, name)
	return s, nil
}
