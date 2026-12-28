// Package keyinput checks the shape of the keys and text a request sends to a
// session, and plans the keys that answer a Codex question.
package keyinput

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/prompttext"
)

// SessionKeyBytes maps the named keys to the terminal sequences both
// harnesses read. Names are matched without case.
var SessionKeyBytes = map[string]string{
	"esc":       "\x1b",
	"enter":     "\r",
	"tab":       "\t",
	"shift+tab": "\x1b[Z",
	"backspace": "\x7f",
	"up":        "\x1b[A",
	"down":      "\x1b[B",
	"right":     "\x1b[C",
	"left":      "\x1b[D",
	"ctrl+c":    "\x03",
}

func init() {
	// Digits pick a numbered dialog option.
	for d := '0'; d <= '9'; d++ {
		SessionKeyBytes[string(d)] = string(d)
	}
}

// KeyInput is a request whose shape was checked: the bytes to send and how many
// keys or bytes the event counts.
type KeyInput struct {
	wire.SessionKeysRequest
	Seq string
	N   int
}

// ValidateSessionKeys checks the request's shape.
func ValidateSessionKeys(req wire.SessionKeysRequest) (KeyInput, wire.SessionResult) {
	ok := func(seq string, n int) (KeyInput, wire.SessionResult) {
		return KeyInput{SessionKeysRequest: req, Seq: seq, N: n}, wire.SessionResult{}
	}
	bad := func(reason, msg string) (KeyInput, wire.SessionResult) {
		return KeyInput{}, sessions.Refusal(reason, msg)
	}
	inputs := 0
	for _, set := range []bool{req.Key != "", req.Text != "", req.Permission != ""} {
		if set {
			inputs++
		}
	}
	switch {
	case inputs != 1:
		return bad(wire.ReasonSessionBadRequest, "want exactly one of key, text or permission")
	case req.Permission != "":
		if req.Permission != string(agentrunner.DecisionAllow) && req.Permission != string(agentrunner.DecisionDeny) {
			return bad(wire.ReasonSessionBadRequest, fmt.Sprintf("permission is %q, want allow or deny", req.Permission))
		}
		return ok("", 1)
	case req.Key != "":
		seq, known := SessionKeyBytes[strings.ToLower(req.Key)]
		if !known {
			return bad(wire.ReasonSessionBadRequest, fmt.Sprintf("unknown key %q", req.Key))
		}
		return ok(seq, 1)
	case strings.IndexFunc(req.Text, func(r rune) bool { return r < ' ' || r == 0x7f }) >= 0:
		return bad(wire.ReasonSessionBadRequest, "text may not hold a control character")
	case strings.HasPrefix(req.Text, "!"):
		return bad(wire.ReasonPromptPrefixNotAllowed, "text may not start with !")
	case len(req.Text) > prompttext.MaxSessionPromptBytes:
		return bad(wire.ReasonPromptTextTooLong, fmt.Sprintf("text is over %d bytes", prompttext.MaxSessionPromptBytes))
	case !utf8.ValidString(req.Text):
		return bad(wire.ReasonSessionBadRequest, "text is not valid UTF-8")
	}
	return ok(req.Text, len(req.Text))
}
