package presentations

import (
	"fmt"
	"strings"
)

// maxWords is how many words a slide holds before it is crowded.
const maxWords = 100

// Warnings lists what is allowed but crowds a slide, each naming its slide.
func (p *Presentation) Warnings() []string {
	var out []string
	for i, s := range p.Slides {
		warn := func(format string, args ...any) {
			out = append(out, fmt.Sprintf("slide %d: ", i+1)+fmt.Sprintf(format, args...))
		}
		if n := s.words(); n > maxWords {
			warn("%d words, more than %d", n, maxWords)
		}
		if len(s.Columns) < 2 {
			continue
		}
		for _, column := range s.Columns {
			for _, c := range column {
				switch c.Type {
				case "cards":
					warn("cards on a slide with two columns")
				case "table":
					warn("a table on a slide with two columns")
				}
			}
		}
	}
	return out
}

// words counts the words of the text a slide shows; a diagram's source and an
// image's alt are not shown as text.
func (s Slide) words() int {
	texts := []string{s.Title, s.Subtitle}
	for _, column := range s.Columns {
		for _, c := range column {
			texts = append(texts, c.Lead, c.Text, c.Caption)
			texts = append(texts, c.Items...)
			texts = append(texts, c.Head...)
			for _, row := range c.Rows {
				texts = append(texts, row...)
			}
			for _, card := range c.Cards {
				texts = append(texts, card.Title, card.Text)
			}
		}
	}
	return len(strings.Fields(strings.Join(texts, " ")))
}
