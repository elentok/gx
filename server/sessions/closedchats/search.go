package closedchats

import (
	"log/slog"
	"strings"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/chatreader"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/transcript"
)

// find reports whether a chat matches query, which is lower-cased: by its title,
// or else by a message of its conversations, whose matching line it returns.
func (i fileIndex) find(query, title string, held []conversations.Record, log *slog.Logger) (line string, ok bool) {
	if strings.Contains(strings.ToLower(title), query) {
		return "", true
	}
	for _, r := range held {
		path := i.path(r.Harness, r.ID)
		if path == "" {
			continue
		}
		messages, err := readMessages(agentrunner.Kind(r.Harness), path)
		if err != nil {
			log.Warn("search conversation", "path", path, "err", err)
			continue
		}
		for _, m := range messages {
			if !written(m) {
				continue
			}
			for line := range strings.Lines(m.Text) {
				if strings.Contains(strings.ToLower(line), query) {
					return strings.TrimSpace(line), true
				}
			}
		}
	}
	return "", false
}

func readMessages(kind agentrunner.Kind, path string) ([]transcript.ChatMessage, error) {
	if strings.HasSuffix(path, ".zst") {
		res, err := chatreader.ReadZstdFile(kind, path, transcript.Images{})
		return res.Messages, err
	}
	res, _, err := chatreader.ReadFile(kind, path, transcript.Images{})
	return res.Messages, err
}

// written reports whether a message is text the Person or the agent wrote. The
// kind matters: a command's output also has the agent's role.
func written(m transcript.ChatMessage) bool {
	if m.Role != transcript.ChatRolePerson && m.Role != transcript.ChatRoleAgent {
		return false
	}
	switch m.Kind {
	case transcript.ChatKindText, transcript.ChatKindPrompt, transcript.ChatKindCommand:
		return true
	}
	return false
}
