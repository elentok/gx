// Package presentations owns the presentation file: its format, the checks a
// write runs and where it lives in the docs folder.
package presentations

import (
	"bytes"
	"encoding/json"
	"fmt"
	"iter"
)

// Presentation is the content of one slides.json.
type Presentation struct {
	Version int     `json:"version"`
	Title   string  `json:"title"`
	Slides  []Slide `json:"slides"`
}

// Slide is an "opening" or a "content" slide.
type Slide struct {
	ID       string        `json:"id"`
	Layout   string        `json:"layout"`
	Title    string        `json:"title"`
	Subtitle string        `json:"subtitle,omitempty"`
	Columns  [][]Component `json:"columns,omitempty"`
}

// Component is one block of a content slide's column; Type says which of the
// other fields it uses.
type Component struct {
	ID      string     `json:"id"`
	Type    string     `json:"type"`
	Lead    string     `json:"lead,omitempty"`
	Text    string     `json:"text,omitempty"`
	Items   []string   `json:"items,omitempty"`
	Ordered bool       `json:"ordered,omitempty"`
	Cards   []Card     `json:"cards,omitempty"`
	Head    []string   `json:"head,omitempty"`
	Rows    [][]string `json:"rows,omitempty"`
	Source  string     `json:"source,omitempty"`
	Src     string     `json:"src,omitempty"`
	Alt     string     `json:"alt,omitempty"`
	Caption string     `json:"caption,omitempty"`
}

// components yields every component in reading order, with the place a message
// names it by.
func (p *Presentation) components() iter.Seq2[string, Component] {
	return func(yield func(string, Component) bool) {
		for i, s := range p.Slides {
			for j, column := range s.Columns {
				for k, c := range column {
					where := fmt.Sprintf("slide %d, column %d, component %d", i+1, j+1, k+1)
					if !yield(where, c) {
						return
					}
				}
			}
		}
	}
}

// Card is one card of a cards component.
type Card struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

// Encode is the form a presentation is written in: indented, with <, > and &
// kept as they are so a diagram stays readable.
func (p *Presentation) Encode() ([]byte, error) {
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(p); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
