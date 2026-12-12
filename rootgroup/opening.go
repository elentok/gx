package rootgroup

import (
	"bufio"
	"encoding/json"
	"os"
	"regexp"
	"strings"
)

// housekeeping are the slash commands that only reset or tune the harness. A
// root that starts with them is classified by what follows.
var housekeeping = map[string]bool{
	"clear": true, "new": true, "compact": true, "resume": true, "exit": true,
	"model": true, "effort": true, "help": true, "status": true, "config": true,
	"context": true, "cost": true, "login": true, "logout": true,
}

var (
	commandNameRE = regexp.MustCompile(`(?s)^(?:<command-message>.*?</command-message>\s*)?<command-name>\s*/?([^<\s]*)\s*</command-name>`)
	// noticeRE matches the harness's own blocks, which are never an opening.
	noticeRE = regexp.MustCompile(`^<(command-message|command-args|local-command-caveat|local-command-stdout|local-command-stderr|bash-input|bash-stdout|bash-stderr|system-reminder|task-notification)>`)
	slashRE  = regexp.MustCompile(`^/([A-Za-z0-9][A-Za-z0-9:_-]*)(\s|$)`)
)

type openingRecord struct {
	Type             string `json:"type"`
	IsMeta           bool   `json:"isMeta"`
	IsSidechain      bool   `json:"isSidechain"`
	IsCompactSummary bool   `json:"isCompactSummary"`
	Cwd              string `json:"cwd"`
	Entrypoint       string `json:"entrypoint"`
	Message          struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

// ReadOpening reads the first meaningful user opening of the root transcript
// at path. Cwd is the first recorded directory, even when no opening follows.
func ReadOpening(path string) (Opening, error) {
	f, err := os.Open(path)
	if err != nil {
		return Opening{}, err
	}
	defer f.Close()

	var out Opening
	r := bufio.NewReaderSize(f, 1<<20)
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 {
			var rec openingRecord
			if json.Unmarshal(line, &rec) == nil {
				if out.Cwd == "" {
					out.Cwd = rec.Cwd
				}
				if out.Entrypoint == "" {
					out.Entrypoint = rec.Entrypoint
				}
				if op, ok := recordOpening(rec); ok {
					op.Cwd = out.Cwd
					op.Entrypoint = out.Entrypoint
					return op, nil
				}
			}
		}
		if err != nil {
			return out, nil
		}
	}
}

// recordOpening is the opening a record carries, if it carries one.
func recordOpening(rec openingRecord) (Opening, bool) {
	if rec.Type != "user" || rec.IsMeta || rec.IsSidechain || rec.IsCompactSummary {
		return Opening{}, false
	}
	text := strings.TrimSpace(userText(rec.Message.Content))
	if text == "" {
		return Opening{}, false
	}
	if m := commandNameRE.FindStringSubmatch(text); m != nil {
		if housekeeping[m[1]] {
			return Opening{}, false
		}
		return Opening{Found: true, Command: m[1], Text: text}, true
	}
	if noticeRE.MatchString(text) || strings.HasPrefix(text, "[Request interrupted") {
		return Opening{}, false
	}
	if m := slashRE.FindStringSubmatch(text); m != nil {
		if housekeeping[m[1]] {
			return Opening{}, false
		}
		return Opening{Found: true, Command: m[1], Text: text}, true
	}
	return Opening{Found: true, Text: text}, true
}

// userText is the text of a message's content: a string, or its text blocks. A
// content of only tool results has none.
func userText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &blocks) != nil {
		return ""
	}
	var parts []string
	for _, b := range blocks {
		if b.Type == "text" {
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, "\n")
}
