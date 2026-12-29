package transcript

import (
	"bytes"
	"encoding/json"
	"iter"
	"maps"
	"slices"
	"time"
)

// MessageLines collects parsed transcript lines one raw line at a time, keeping
// only the last line of each message id. Claude Code writes one assistant line
// per content block of a response, each carrying that response's usage, so
// summing or counting every line counts it again.
type MessageLines struct {
	lines []Line
	// last is the position in lines of each message id's newest line.
	last map[string]int
}

// Add parses raw by ReadAll's line rules.
func (m *MessageLines) Add(raw []byte) {
	var entry transcriptLine
	if err := json.Unmarshal(bytes.TrimSpace(raw), &entry); err != nil {
		return
	}
	line := Line{
		Type:           entry.Type,
		Subtype:        entry.Subtype,
		CompactTrigger: entry.CompactMetadata.Trigger,
		Usage:          usageFromLine(entry),
	}
	ts, tsErr := time.Parse(time.RFC3339Nano, entry.Timestamp)
	if tsErr != nil && !line.IsCompactBoundary() {
		return
	}
	line.Timestamp = ts
	if line.Type == "assistant" {
		line.messageID, line.requestID = entry.Message.ID, entry.RequestID
	}
	if line.messageID != "" {
		m.drop(line.messageID)
		if m.last == nil {
			m.last = map[string]int{}
		}
		m.last[line.messageID] = len(m.lines)
	}
	m.lines = append(m.lines, line)
}

// drop removes the kept line of a message id. A response's lines are written
// close together, so few lines after it move.
func (m *MessageLines) drop(messageID string) {
	i, ok := m.last[messageID]
	if !ok {
		return
	}
	m.lines = slices.Delete(m.lines, i, i+1)
	for ; i < len(m.lines); i++ {
		if id := m.lines[i].messageID; id != "" {
			m.last[id] = i
		}
	}
}

// Clone is a copy that later lines added to either do not change.
func (m *MessageLines) Clone() MessageLines {
	return MessageLines{lines: slices.Clone(m.lines), last: maps.Clone(m.last)}
}

// All yields the kept lines in the order they were added.
func (m *MessageLines) All() iter.Seq[Line] {
	return slices.Values(m.lines)
}
