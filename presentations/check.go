package presentations

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
)

var (
	idPattern = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)
	blankLine = regexp.MustCompile(`\n[ \t\r]*\n`)
)

// object is one JSON object of the file and where it sits, for the messages.
// Its keys are matched exactly, which decoding into a struct would not do.
type object struct {
	where  string
	fields map[string]json.RawMessage
}

func decodeObject(raw json.RawMessage, where string) (object, error) {
	o := object{where: where}
	if err := json.Unmarshal(raw, &o.fields); err != nil || o.fields == nil {
		return o, o.errorf("must be an object")
	}
	return o, nil
}

func (o object) errorf(format string, args ...any) error {
	msg := fmt.Sprintf(format, args...)
	if o.where == "" {
		return errors.New(msg)
	}
	return fmt.Errorf("%s: %s", o.where, msg)
}

func (o object) only(allowed ...string) error {
	for _, key := range slices.Sorted(maps.Keys(o.fields)) {
		if !slices.Contains(allowed, key) {
			return o.errorf("unknown field %q", key)
		}
	}
	return nil
}

// decode reads an optional field; a missing or null one leaves dst as it is.
func (o object) decode(key, kind string, dst any) error {
	raw, ok := o.fields[key]
	if !ok {
		return nil
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return o.errorf("%s: must be %s", key, kind)
	}
	return nil
}

func (o object) optional(key string) (s string, err error) {
	return s, o.decode(key, "a string", &s)
}

func (o object) required(key string) (string, error) {
	s, err := o.optional(key)
	if err == nil && strings.TrimSpace(s) == "" {
		err = o.errorf("%s: missing or empty", key)
	}
	return s, err
}

// rich reads a field whose links are read.
func (o object) rich(key string, read func(string) (string, error)) (string, error) {
	s, err := read(key)
	if err != nil {
		return "", err
	}
	return s, o.links(key, s)
}

func (o object) links(label, s string) error {
	if url := badLink(s); url != "" {
		return o.errorf("%s: link %q is not http or https", label, url)
	}
	return nil
}

type checker struct {
	ids map[string]bool
}

// Parse decodes and checks the bytes of a slides.json, and fills the ids that
// are missing.
func Parse(data []byte) (*Presentation, error) {
	var raw json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("not valid JSON: %w", err)
	}
	o, err := decodeObject(raw, "")
	if err != nil {
		return nil, fmt.Errorf("the file %w", err)
	}
	var version int
	if err := o.decode("version", "1", &version); err != nil {
		return nil, err
	}
	if version != 1 {
		return nil, errors.New("version: must be 1")
	}
	if err := o.only("version", "title", "slides"); err != nil {
		return nil, err
	}
	p := &Presentation{Version: version}
	if p.Title, err = o.required("title"); err != nil {
		return nil, err
	}
	var slides []json.RawMessage
	if err := o.decode("slides", "a list", &slides); err != nil {
		return nil, err
	}
	if len(slides) == 0 {
		return nil, errors.New("slides: there are no slides")
	}
	c := checker{ids: map[string]bool{}}
	for i, raw := range slides {
		s, err := c.slide(raw, fmt.Sprintf("slide %d", i+1))
		if err != nil {
			return nil, err
		}
		p.Slides = append(p.Slides, s)
	}
	c.fillIDs(p)
	return p, nil
}

func (c checker) slide(raw json.RawMessage, where string) (s Slide, err error) {
	o, err := decodeObject(raw, where)
	if err != nil {
		return s, err
	}
	if s.Layout, err = o.required("layout"); err != nil {
		return s, err
	}
	switch s.Layout {
	case "opening":
		err = o.only("id", "layout", "title", "subtitle")
	case "content":
		err = o.only("id", "layout", "title", "columns")
	default:
		err = o.errorf("unknown layout %q", s.Layout)
	}
	if err != nil {
		return s, err
	}
	if s.ID, err = c.id(o); err != nil {
		return s, err
	}
	if s.Title, err = o.required("title"); err != nil {
		return s, err
	}
	if s.Layout == "opening" {
		s.Subtitle, err = o.optional("subtitle")
		return s, err
	}
	s.Columns, err = c.columns(o)
	return s, err
}

func (c checker) columns(o object) ([][]Component, error) {
	var columns [][]json.RawMessage
	if err := o.decode("columns", "a list of lists", &columns); err != nil {
		return nil, err
	}
	if len(columns) < 1 || len(columns) > 2 {
		return nil, o.errorf("columns: needs 1 or 2 columns")
	}
	out := make([][]Component, len(columns))
	for i, column := range columns {
		where := fmt.Sprintf("%s, column %d", o.where, i+1)
		if len(column) == 0 {
			return nil, fmt.Errorf("%s: the column is empty", where)
		}
		for j, raw := range column {
			comp, err := c.component(raw, fmt.Sprintf("%s, component %d", where, j+1))
			if err != nil {
				return nil, err
			}
			out[i] = append(out[i], comp)
		}
	}
	return out, nil
}

// componentTypes is every component type: its own fields, and what reads them.
var componentTypes = map[string]struct {
	fields []string
	parse  func(o object, comp *Component) error
}{
	"text":    {[]string{"text", "lead"}, text},
	"list":    {[]string{"items", "ordered"}, list},
	"cards":   {[]string{"cards"}, cards},
	"table":   {[]string{"head", "rows"}, table},
	"diagram": {[]string{"source"}, diagram},
	"image":   {[]string{"src", "alt", "caption"}, image},
}

func (c checker) component(raw json.RawMessage, where string) (comp Component, err error) {
	o, err := decodeObject(raw, where)
	if err != nil {
		return comp, err
	}
	if comp.Type, err = o.required("type"); err != nil {
		return comp, err
	}
	kind, ok := componentTypes[comp.Type]
	if !ok {
		return comp, o.errorf("unknown type %q", comp.Type)
	}
	if err := o.only(append([]string{"id", "type"}, kind.fields...)...); err != nil {
		return comp, err
	}
	if comp.ID, err = c.id(o); err != nil {
		return comp, err
	}
	err = kind.parse(o, &comp)
	return comp, err
}

func text(o object, comp *Component) (err error) {
	if comp.Text, err = o.rich("text", o.required); err != nil {
		return err
	}
	if comp.Lead, err = o.rich("lead", o.optional); err != nil {
		return err
	}
	for _, f := range [][2]string{{"text", comp.Text}, {"lead", comp.Lead}} {
		if blankLine.MatchString(strings.TrimSpace(f[1])) {
			return o.errorf("%s: must be one paragraph, without a blank line", f[0])
		}
	}
	return nil
}

func list(o object, comp *Component) error {
	if err := o.decode("items", "a list of strings", &comp.Items); err != nil {
		return err
	}
	if len(comp.Items) == 0 {
		return o.errorf("items: missing or empty")
	}
	for i, item := range comp.Items {
		label := fmt.Sprintf("items: item %d", i+1)
		if strings.TrimSpace(item) == "" {
			return o.errorf("%s is empty", label)
		}
		if err := o.links(label, item); err != nil {
			return err
		}
	}
	return o.decode("ordered", "true or false", &comp.Ordered)
}

func cards(o object, comp *Component) error {
	var raws []json.RawMessage
	if err := o.decode("cards", "a list", &raws); err != nil {
		return err
	}
	if len(raws) < 1 || len(raws) > 3 {
		return o.errorf("cards: needs 1 to 3 cards")
	}
	comp.Cards = make([]Card, len(raws))
	for i, raw := range raws {
		card, err := decodeObject(raw, fmt.Sprintf("%s, card %d", o.where, i+1))
		if err != nil {
			return err
		}
		if err := card.only("title", "text"); err != nil {
			return err
		}
		if comp.Cards[i].Title, err = card.required("title"); err != nil {
			return err
		}
		if comp.Cards[i].Text, err = card.rich("text", card.required); err != nil {
			return err
		}
	}
	return nil
}

func diagram(o object, comp *Component) (err error) {
	comp.Source, err = o.required("source")
	return err
}

// table lets a cell be empty, as the corner of a comparison table is.
func table(o object, comp *Component) error {
	if err := o.decode("head", "a list of strings", &comp.Head); err != nil {
		return err
	}
	if len(comp.Head) < 2 || len(comp.Head) > 5 {
		return o.errorf("head: needs 2 to 5 columns")
	}
	if err := o.decode("rows", "a list of lists of strings", &comp.Rows); err != nil {
		return err
	}
	if len(comp.Rows) == 0 {
		return o.errorf("rows: missing or empty")
	}
	for _, cell := range comp.Head {
		if err := o.links("head", cell); err != nil {
			return err
		}
	}
	for i, row := range comp.Rows {
		label := fmt.Sprintf("rows: row %d", i+1)
		if len(row) != len(comp.Head) {
			return o.errorf("%s has %d cells; head has %d", label, len(row), len(comp.Head))
		}
		for _, cell := range row {
			if err := o.links(label, cell); err != nil {
				return err
			}
		}
	}
	return nil
}

func image(o object, comp *Component) (err error) {
	if comp.Src, err = o.required("src"); err != nil {
		return err
	}
	if comp.Alt, err = o.required("alt"); err != nil {
		return err
	}
	comp.Caption, err = o.optional("caption")
	return err
}

// id reads a given id; "" means the file gave none.
func (c checker) id(o object) (string, error) {
	var id *string
	if err := o.decode("id", "a string", &id); err != nil || id == nil {
		return "", err
	}
	if !idPattern.MatchString(*id) {
		return "", o.errorf("id %q: must be 1 to 40 characters of a-z, 0-9 and -", *id)
	}
	if c.ids[*id] {
		return "", o.errorf("duplicate id %q", *id)
	}
	c.ids[*id] = true
	return *id, nil
}

// fillIDs runs after every given id is known, so a new one never takes one.
func (c checker) fillIDs(p *Presentation) {
	fill := func(id *string) {
		for *id == "" {
			if next := randomID(); !c.ids[next] {
				*id = next
				c.ids[next] = true
			}
		}
	}
	for i := range p.Slides {
		s := &p.Slides[i]
		fill(&s.ID)
		for _, column := range s.Columns {
			for j := range column {
				fill(&column[j].ID)
			}
		}
	}
}

func randomID() string {
	const chars = "abcdefghijklmnopqrstuvwxyz0123456789"
	id := make([]byte, 6)
	for i := range id {
		id[i] = chars[rand.IntN(len(chars))]
	}
	return string(id)
}
