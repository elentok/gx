package codexsession

import (
	"encoding/json"
	"os"
	"strings"

	"github.com/elentok/gx/transcript"
)

// FailedPrompt reads the single plain-text input of the last completed turn.
// Its caller verifies that the conversation is still held on a usage error.
// Turns with attachments, steering or no recorded input cannot be replayed.
func FailedPrompt(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	var active bool
	var inputs int
	var text, completed string
	err = transcript.ForEachLine(f, func(raw []byte) {
		var line chatRolloutLine
		if json.Unmarshal(raw, &line) != nil {
			return
		}
		p := line.Payload
		switch {
		case line.Type == "event_msg" && p.Type == "task_started":
			active, inputs, text, completed = true, 0, "", ""
		case active && line.Type == "event_msg" && p.Type == "task_complete":
			active = false
			if inputs == 1 && len(p.Error) != 0 && string(p.Error) != "null" {
				completed = text
			}
		case active && line.Type == "response_item" && p.Type == "message" && p.Role == "user":
			var parts []string
			for _, c := range p.Content {
				switch {
				case c.Type != "input_text" || imageOpenRE.MatchString(c.Text):
					inputs++
				case IsInjected(c.Text), strings.HasPrefix(c.Text, "<skill>\n"):
				default:
					parts = append(parts, c.Text)
				}
			}
			if len(parts) != 0 {
				inputs++
				text = strings.Join(parts, "\n\n")
			}
		}
	})
	return completed, err
}
