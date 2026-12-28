package presentations

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	wirelist "github.com/elentok/gx/server/wire/presentationlist"
	"github.com/elentok/gx/transcript"
)

// View reads a slides.json as loosely as a person is shown it: no save check
// runs. A reason means that the file cannot be shown at all, and it then has no
// slides. A part that cannot be shown is marked and the rest is kept.
// hasImage says whether the image named src exists.
func View(data []byte, hasImage func(src string) bool) (title string, slides []wirelist.PresentationSlide, reason string) {
	slides = []wirelist.PresentationSlide{}
	if !json.Valid(data) {
		return "", slides, "The file is not valid JSON."
	}
	file, _ := decodeObject(data, "")
	var version int
	if file.decode("version", "", &version) != nil || version != 1 {
		return "", slides, "The file has a version gx does not know."
	}
	var raws []json.RawMessage
	if file.decode("slides", "", &raws) != nil || len(raws) == 0 {
		return "", slides, "The file has no slides."
	}
	for i, raw := range raws {
		s, problem := viewSlide(raw, hasImage)
		if problem != "" {
			return "", []wirelist.PresentationSlide{}, fmt.Sprintf("Slide %d %s.", i+1, problem)
		}
		slides = append(slides, s)
	}
	title, _ = file.optional("title")
	return title, slides, ""
}

func viewSlide(raw json.RawMessage, hasImage func(string) bool) (s wirelist.PresentationSlide, problem string) {
	o, _ := decodeObject(raw, "")
	var err error
	if s.Title, err = o.required("title"); err != nil {
		return s, "has no title"
	}
	layout, _ := o.optional("layout")
	s.ID, _ = o.optional("id")
	switch s.Layout = wirelist.PresentationLayout(layout); s.Layout {
	case wirelist.PresentationLayoutOpening:
		s.Subtitle, _ = o.optional("subtitle")
	case wirelist.PresentationLayoutContent:
		var columns [][]json.RawMessage
		if o.decode("columns", "", &columns) != nil || len(columns) < 1 || len(columns) > 2 {
			return s, "needs 1 or 2 columns"
		}
		s.Columns = make([][]wirelist.PresentationPart, len(columns))
		for i, column := range columns {
			s.Columns[i] = []wirelist.PresentationPart{}
			for _, part := range column {
				s.Columns[i] = append(s.Columns[i], viewPart(part, hasImage))
			}
		}
	default:
		return s, "has an unknown layout"
	}
	return s, ""
}

// viewPart reads one component. Unlike the checks of a write, it holds no part
// to a limit: it refuses only what there is nothing to draw from.
func viewPart(raw json.RawMessage, hasImage func(string) bool) wirelist.PresentationPart {
	o, _ := decodeObject(raw, "")
	var p wirelist.PresentationPart
	p.ID, _ = o.optional("id")
	kind, _ := o.optional("type")
	p.Type = wirelist.PresentationPartType(kind)
	var comp Component
	var err error
	switch p.Type {
	case wirelist.PresentationPartTypeText:
		if p.Text, err = o.required("text"); err == nil {
			p.Lead, err = o.optional("lead")
		}
	case wirelist.PresentationPartTypeList:
		if err = o.filled("items", &p.Items, func() int { return len(p.Items) }); err == nil {
			err = o.decode("ordered", "", &p.Ordered)
		}
	case wirelist.PresentationPartTypeCards:
		p.Cards, err = viewCards(o)
	case wirelist.PresentationPartTypeTable:
		if err = o.filled("head", &p.Head, func() int { return len(p.Head) }); err == nil {
			err = o.filled("rows", &p.Rows, func() int { return len(p.Rows) })
		}
		// A null row would reach the browser as null, not as a row.
		for i := range p.Rows {
			p.Rows[i] = slices.Concat([]string{}, p.Rows[i])
		}
	case wirelist.PresentationPartTypeDiagram:
		err = diagram(o, &comp)
		p.Source = comp.Source
	case wirelist.PresentationPartTypeImage:
		err = image(o, &comp)
		p.Src, p.Alt, p.Caption = comp.Src, comp.Alt, comp.Caption
		if err == nil && !hasImage(p.Src) {
			p.Problem = wirelist.PresentationPartProblemMissingImage
		}
	default:
		err = o.errorf("unknown type")
	}
	if err != nil {
		return wirelist.PresentationPart{ID: p.ID, Problem: wirelist.PresentationPartProblemUnknown}
	}
	return p
}

// filled decodes a list that must have something in it.
func (o object) filled(key string, dst any, size func() int) error {
	if err := o.decode(key, "a list", dst); err != nil {
		return err
	}
	if size() == 0 {
		return o.errorf("%s: missing or empty", key)
	}
	return nil
}

func viewCards(o object) ([]wirelist.PresentationCard, error) {
	var raws []json.RawMessage
	if err := o.filled("cards", &raws, func() int { return len(raws) }); err != nil {
		return nil, err
	}
	cards := make([]wirelist.PresentationCard, len(raws))
	for i, raw := range raws {
		card, err := decodeObject(raw, "")
		if err != nil {
			return nil, err
		}
		if cards[i].Title, err = card.required("title"); err != nil {
			return nil, err
		}
		if cards[i].Text, err = card.required("text"); err != nil {
			return nil, err
		}
	}
	return cards, nil
}

// ImageFile is the path of the image name of the presentation at path. It is
// false for a name gx did not give, and for anything but a plain file in a
// plain images folder, so no symlink leads out of the presentation.
func ImageFile(path, name string) (file string, ok bool) {
	if _, _, ok := transcript.ParseSavedImageName(strings.TrimSpace(name)); !ok {
		return "", false
	}
	dir := imagesDir(path)
	file = filepath.Join(dir, name)
	return file, isMode(dir, fs.ModeDir) && isMode(file, 0)
}

// isMode reports whether path itself, not what it links to, is of this type.
func isMode(path string, mode fs.FileMode) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().Type() == mode
}
