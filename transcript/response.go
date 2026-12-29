package transcript

import (
	"bytes"
	"encoding/json"
	"io"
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
	read, ok, err := ReadClaudeResponseObservationsFrom(path, 0)
	return read.Observations, ok, err
}

// ClaudeResponseRead is what one read of a transcript saw.
type ClaudeResponseRead struct {
	Observations []ClaudeResponseObservation
	// From is the byte offset the read started at, To the one after the last
	// complete line: where the next read goes on. An unterminated last line is
	// in Observations and before To, so it is read again.
	From, To int64
}

// ReadClaudeResponseObservationsFrom is ReadClaudeResponseObservations of the
// lines from offset on. It reads the whole file when no line ends right before
// offset, as in a file that was truncated or rewritten.
func ReadClaudeResponseObservationsFrom(path string, offset int64) (read ClaudeResponseRead, ok bool, err error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return read, false, nil
		}
		return read, false, err
	}
	defer f.Close()

	if offset > 0 {
		last := []byte{0}
		if _, err := f.ReadAt(last, offset-1); err != nil && err != io.EOF {
			return read, false, err
		}
		if last[0] != '\n' {
			offset = 0
		}
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return read, false, err
	}
	read.From, read.To = offset, offset

	err = ForEachLine(f, func(raw []byte) {
		if raw[len(raw)-1] == '\n' {
			read.To += int64(len(raw))
		}
		var entry transcriptLine
		if json.Unmarshal(bytes.TrimSpace(raw), &entry) != nil || entry.Type != "assistant" {
			return
		}
		usage := usageFromLine(entry)
		if usage == (Usage{Model: usage.Model, At: usage.At}) {
			return
		}
		read.Observations = append(read.Observations, ClaudeResponseObservation{
			RequestID: entry.RequestID,
			MessageID: entry.Message.ID,
			SessionID: entry.SessionID,
			Usage:     usage,
		})
	})
	if err != nil {
		return ClaudeResponseRead{}, false, err
	}
	return read, true, nil
}
