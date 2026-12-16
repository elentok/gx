package chat

import (
	"strings"

	"github.com/elentok/gx/server/wire"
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
// sent. Text is derived from them; a lone send carries no Parts.
func NewNext(old *wire.NextPrompt, sent string, images []string) *wire.NextPrompt {
	parts := []string{strings.TrimSpace(sent)}
	if old != nil {
		prev := old.Parts
		if prev == nil {
			prev = []string{old.Text}
		}
		parts = append(append([]string{}, prev...), parts...)
	}
	n := &wire.NextPrompt{Text: strings.Join(parts, "\n\n"), Images: images}
	if len(parts) > 1 {
		n.Parts = parts
	}
	return n
}
