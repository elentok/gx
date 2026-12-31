package chattext

import (
	"strings"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/chatreader"
	"github.com/elentok/gx/transcript"
)

// ReadWritten returns the messages of a conversation file that the Person or the
// agent wrote, in order. kind is the conversation's harness.
func ReadWritten(kind, path string) ([]string, error) {
	messages, err := readMessages(agentrunner.Kind(kind), path)
	if err != nil {
		return nil, err
	}
	var texts []string
	for _, m := range messages {
		if written(m) {
			texts = append(texts, m.Text)
		}
	}
	return texts, nil
}

// MatchingLine returns the first line of texts that holds query, ignoring case,
// trimmed. query is already lower-cased.
func MatchingLine(texts []string, query string) (string, bool) {
	for _, text := range texts {
		for line := range strings.Lines(text) {
			if strings.Contains(strings.ToLower(line), query) {
				return strings.TrimSpace(line), true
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
