package transcript

import (
	"bytes"
	"encoding/json"
	"os"
)

// ClaudeResponseObservation is one usage-bearing assistant line, kept with
// both identity components. Either ID is empty when the line records none.
type ClaudeResponseObservation struct {
	RequestID string
	MessageID string
	// SessionID is the recorded session identity; "" when the line has none.
	SessionID string
	// Usage carries the recorded model, timestamp and token counts.
	Usage Usage
}

// ReadClaudeResponseObservations returns every usage-bearing assistant line of
// the transcript at path in file order, before ReadAll collapses copies of one
// message ID. Malformed lines (such as a torn final line) and assistant lines
// without usage contribute nothing. ok is false if the file doesn't exist.
func ReadClaudeResponseObservations(path string) (observations []ClaudeResponseObservation, ok bool, err error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	defer f.Close()

	err = ForEachLine(f, func(raw []byte) {
		var entry transcriptLine
		if json.Unmarshal(bytes.TrimSpace(raw), &entry) != nil || entry.Type != "assistant" {
			return
		}
		usage := usageFromLine(entry)
		if usage == (Usage{Model: usage.Model, At: usage.At}) {
			return
		}
		observations = append(observations, ClaudeResponseObservation{
			RequestID: entry.RequestID,
			MessageID: entry.Message.ID,
			SessionID: entry.SessionID,
			Usage:     usage,
		})
	})
	if err != nil {
		return nil, false, err
	}
	return observations, true, nil
}
