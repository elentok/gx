// Package prompttext checks the text gx types into a session.
package prompttext

import (
	"fmt"
	"strings"

	"github.com/elentok/gx/agentrunner/deliver"
	"github.com/elentok/gx/server/wire"
)

// MaxSessionPromptBytes caps the text one send types.
const MaxSessionPromptBytes = 32 * 1024

// NormalizeAnswer turns every line ending into \n so a CR cannot submit the
// prompt early.
func NormalizeAnswer(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

// ValidatePromptText normalizes text typed into a session and refuses a
// bang prefix and an oversized text. Empty text passes: each route
// decides whether that is allowed. what names the text in refusal messages.
func ValidatePromptText(text, what string) (string, *wire.SessionResult) {
	text = strings.TrimSpace(NormalizeAnswer(text))
	// Deliver strips hidden characters before typing, so a "!" behind one is
	// still a bang.
	stripped, _ := deliver.Strip(text)
	switch {
	case strings.HasPrefix(stripped, "!"):
		res := wire.SessionResult{Refused: true, Reason: wire.ReasonPromptPrefixNotAllowed, Message: what + " may not start with !"}
		return text, &res
	case len(text) > MaxSessionPromptBytes:
		res := wire.SessionResult{Refused: true, Reason: wire.ReasonPromptTextTooLong, Message: fmt.Sprintf("%s is over %d bytes", what, MaxSessionPromptBytes)}
		return text, &res
	}
	return text, nil
}
