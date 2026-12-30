// Package slidecontext owns the block that tells the Agent which slide the
// Person is looking at. It is appended to a sent message and taken out again
// wherever the message is shown.
package slidecontext

import (
	"strconv"
	"strings"
)

// Slide is the slide a message was sent from.
type Slide struct {
	Presentation string `json:"presentation"`
	Number       int    `json:"number"`
	ID           string `json:"id"`
	Title        string `json:"title"`
}

// The tags hold their own line, so a one-line title cannot close a block.
const (
	openTag  = "<gx-presentation-context>\n"
	closeTag = "\n</gx-presentation-context>"

	presentationField = "Presentation: "
	numberField       = "Slide number: "
	idField           = "Slide id: "
	titleField        = "Slide title: "
)

// Append returns text, a blank line and slide's block; the block alone when
// text is empty.
func Append(text string, slide Slide) string {
	lines := []string{
		"The Person is looking at this slide.",
		presentationField + slide.Presentation,
		numberField + strconv.Itoa(slide.Number),
		idField + slide.ID,
	}
	if title := strings.Join(strings.Fields(slide.Title), " "); title != "" {
		lines = append(lines, titleField+title)
	}
	block := openTag + strings.Join(lines, "\n") + closeTag
	if text == "" {
		return block
	}
	return text + "\n\n" + block
}

// Strip takes every complete block out of text, leaves the rest one blank line
// apart and returns the slides in order. Text without a block comes back as it
// is.
func Strip(text string) (string, []Slide) {
	var parts []string
	var slides []Slide
	keep := func(s string) {
		if s = strings.TrimSpace(s); s != "" {
			parts = append(parts, s)
		}
	}
	// kept is where the text not yet taken starts, from where to look next.
	kept, from := 0, 0
	for {
		i := strings.Index(text[from:], closeTag)
		if i < 0 {
			break
		}
		end := from + i
		from = end + len(closeTag)
		// The last opening tag: an earlier one that never closed stays as text.
		// So does a closing tag with none.
		start := strings.LastIndex(text[kept:end], openTag)
		if start < 0 {
			continue
		}
		start += kept
		keep(text[kept:start])
		slides = append(slides, parse(text[start+len(openTag):end]))
		kept = from
	}
	if slides == nil {
		return text, nil
	}
	keep(text[kept:])
	return strings.Join(parts, "\n\n"), slides
}

func parse(body string) Slide {
	var s Slide
	for line := range strings.SplitSeq(body, "\n") {
		if v, ok := strings.CutPrefix(line, presentationField); ok {
			s.Presentation = v
		} else if v, ok := strings.CutPrefix(line, numberField); ok {
			s.Number, _ = strconv.Atoi(v)
		} else if v, ok := strings.CutPrefix(line, idField); ok {
			s.ID = v
		} else if v, ok := strings.CutPrefix(line, titleField); ok {
			s.Title = v
		}
	}
	return s
}
