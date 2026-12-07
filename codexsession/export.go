package codexsession

import (
	"encoding/json"
	"strings"
)

// ExportMarkdownIn renders the rollout of sessionID under the Codex home as
// Markdown holding the user and assistant message text only; tool calls and
// their output are left out. ok is false when no rollout exists.
func ExportMarkdownIn(home, sessionID string) (md string, ok bool, err error) {
	return exportIn(home, sessionID, nil)
}

// exportIn renders a digest when d is set.
func exportIn(home, sessionID string, d *digest) (md string, ok bool, err error) {
	if sessionID == "" {
		return "", false, nil
	}
	err = walkSessionFiles(home, sessionID, func(path string) error {
		if ok {
			return nil
		}
		md, err = exportRollout(path, d)
		ok = err == nil
		return err
	})
	if err != nil {
		return "", false, err
	}
	return md, ok, nil
}

// LastAssistantTextIn returns the text of the last assistant message in the
// rollout of sessionID under the Codex home. ok is false when no rollout
// exists or it holds no assistant text.
func LastAssistantTextIn(home, sessionID string) (text string, ok bool, err error) {
	if sessionID == "" {
		return "", false, nil
	}
	err = walkSessionFiles(home, sessionID, func(path string) error {
		if ok {
			return nil
		}
		text, ok, err = lastAssistantInRollout(path)
		return err
	})
	if err != nil {
		return "", false, err
	}
	return text, ok, nil
}

func lastAssistantInRollout(path string) (text string, ok bool, err error) {
	err = scanLines(path, func(line rolloutLine) {
		if line.Type != "response_item" || line.Payload.Type != "message" || line.Payload.Role != "assistant" {
			return
		}
		if t := line.text(); t != "" {
			text, ok = t, true
		}
	})
	return text, ok, err
}

type rolloutLine struct {
	Type    string `json:"type"`
	Payload struct {
		Type    string `json:"type"`
		Role    string `json:"role"`
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
		// The tool call fields are raw: other item types reuse the names with
		// other JSON types, and a decode error would drop the whole line.
		Name      string          `json:"name"`
		Input     json.RawMessage `json:"input"`
		Arguments json.RawMessage `json:"arguments"`
		Output    json.RawMessage `json:"output"`
	} `json:"payload"`
}

// text joins the line's non-blank content parts.
func (l rolloutLine) text() string {
	var texts []string
	for _, c := range l.Payload.Content {
		if t := strings.TrimSpace(c.Text); t != "" {
			texts = append(texts, t)
		}
	}
	return strings.Join(texts, "\n\n")
}

func exportRollout(path string, d *digest) (string, error) {
	var parts []string
	err := scanLines(path, func(line rolloutLine) {
		if line.Type != "response_item" {
			return
		}
		if d != nil {
			if part, handled := d.item(line); handled {
				parts = append(parts, part)
				return
			}
		}
		if line.Payload.Type != "message" {
			return
		}
		var heading string
		switch line.Payload.Role {
		case "user":
			heading = "## User"
		case "assistant":
			heading = "## Assistant"
		default:
			return
		}
		if t := line.text(); t != "" {
			parts = append(parts, heading+"\n\n"+t)
		}
	})
	if err != nil {
		return "", err
	}
	if len(parts) == 0 {
		return "", nil
	}
	return strings.Join(parts, "\n\n---\n\n") + "\n", nil
}
