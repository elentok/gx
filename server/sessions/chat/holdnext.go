package chat

import (
	"slices"
	"strings"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/transcript/slidecontext"
)

// HoldNext marks a Next prompt held and reports whether that changed it. Nil
// stays nil. Interrupt and Restore use it: nothing sends at the Idle that
// follows either, and Send now releases it.
func HoldNext(n *wire.NextPrompt) bool {
	if n == nil || n.Held {
		return false
	}
	n.Held = true
	return true
}

// NewNext is the one writer of a Next prompt's text. The parts are the sends
// folded into it: those of old (its whole text when it was never joined), then
// sent. Text is derived from them; a lone send carries no Parts. Slides stays
// nil while no send has one.
func NewNext(old *wire.NextPrompt, sent string, slide *wire.SlideContext, images []string) *wire.NextPrompt {
	parts := []string{strings.TrimSpace(sent)}
	slides := []*wire.SlideContext{slide}
	if old != nil {
		prev := sendsOf(old)
		prevSlides := make([]*wire.SlideContext, len(prev))
		copy(prevSlides, old.Slides)
		parts = append(append([]string{}, prev...), parts...)
		slides = append(prevSlides, slides...)
	}
	n := &wire.NextPrompt{Text: strings.Join(parts, "\n\n"), Images: images}
	if len(parts) > 1 {
		n.Parts = parts
	}
	if slices.ContainsFunc(slides, func(s *wire.SlideContext) bool { return s != nil }) {
		n.Slides = slides
	}
	return n
}

func sendsOf(n *wire.NextPrompt) []string {
	if n.Parts == nil {
		return []string{n.Text}
	}
	return n.Parts
}

// TypedNext is what gx types for a Next prompt: each send followed by its own
// slide block. Everything shown to a person uses Text.
func TypedNext(n *wire.NextPrompt) string {
	if n.Slides == nil {
		return n.Text
	}
	var typed []string
	for i, part := range sendsOf(n) {
		var slide *wire.SlideContext
		if i < len(n.Slides) {
			slide = n.Slides[i]
		}
		if t := WithSlide(part, slide); t != "" {
			typed = append(typed, t)
		}
	}
	return strings.Join(typed, "\n\n")
}

// WithSlide is text as gx types it for a send from slide. A slash command takes
// no block: the harness would read it as the command's argument.
func WithSlide(text string, slide *wire.SlideContext) string {
	if slide == nil || strings.HasPrefix(text, "/") {
		return text
	}
	return slidecontext.Append(text, slidecontext.Slide(*slide))
}
