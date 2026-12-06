package transcript

import (
	"encoding/json"
	"slices"
)

// bytesPerToken is the rough size of a token of tool output.
const bytesPerToken = 4

// pendingLine is the part of a transcript line PendingOccupancy reads that
// transcriptLine lacks: the content of a user line.
type pendingLine struct {
	Message struct {
		ID      string          `json:"id"`
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type pendingBlock struct {
	Type      string          `json:"type"`
	ToolUseID string          `json:"tool_use_id"`
	Text      string          `json:"text"`
	Content   json.RawMessage `json:"content"`
}

// resultBytesByID returns the bytes of text the model sees in each tool_result
// block of a user line. Image blocks add nothing.
func resultBytesByID(raw string) map[string]int {
	var line pendingLine
	if json.Unmarshal([]byte(raw), &line) != nil {
		return nil
	}
	var blocks []pendingBlock
	if json.Unmarshal(line.Message.Content, &blocks) != nil {
		return nil
	}
	out := map[string]int{}
	for _, b := range blocks {
		if b.Type == "tool_result" {
			out[b.ToolUseID] += textBytes(b.Content)
		}
	}
	return out
}

// textBytes is the length of a tool_result's content: a string, or text blocks.
func textBytes(content json.RawMessage) int {
	var s string
	if json.Unmarshal(content, &s) == nil {
		return len(s)
	}
	var blocks []pendingBlock
	if json.Unmarshal(content, &blocks) != nil {
		return 0
	}
	n := 0
	for _, b := range blocks {
		if b.Type == "text" {
			n += len(b.Text)
		}
	}
	return n
}

// PendingOccupancy is the context the next model call will hold: the newest
// assistant turn's occupancy and output tokens, plus bytes/4 of the tool
// results written for that response and after it, which no usage counts yet.
// A response can span several assistant lines with one message id, so counting
// starts at the first of them. payloadBytes is the size of the current hook
// call's result; it counts only when the transcript holds no tool_result for
// toolUseID yet. A compact boundary after the turn adds no estimate.
func PendingOccupancy(path, toolUseID string, payloadBytes int) (total int, ok bool, err error) {
	err = tailScan(path, func(lines []string) bool {
		total, ok = 0, false
		newest := -1
		for i, raw := range slices.Backward(lines) {
			if entry, parsed := parseLine(raw); parsed && entry.Type == "assistant" {
				newest = i
				break
			}
		}
		if newest < 0 {
			return false
		}
		newestEntry, _ := parseLine(lines[newest])
		usage := usageFromLine(newestEntry)
		total, ok = usage.Occupancy(), true

		id := newestEntry.Message.ID
		first := newest
		for i := newest - 1; i >= 0; i-- {
			entry, parsed := parseLine(lines[i])
			if parsed && entry.Type == "assistant" {
				if id == "" || entry.Message.ID != id {
					break
				}
				first = i
			}
		}

		bytes, seen := 0, false
		for _, raw := range lines[first:] {
			entry, parsed := parseLine(raw)
			if !parsed {
				continue
			}
			if entry.Type != "user" {
				continue
			}
			for id, n := range resultBytesByID(raw) {
				bytes += n
				seen = seen || (toolUseID != "" && id == toolUseID)
			}
		}
		for _, raw := range lines[newest:] {
			if entry, parsed := parseLine(raw); parsed && entry.Type == "system" && entry.Subtype == compactBoundarySubtype {
				return true
			}
		}
		if !seen {
			bytes += payloadBytes
		}
		total += usage.OutputTokens + bytes/bytesPerToken
		// The turn's first line must be inside the window, else widen it.
		return first > 0
	})
	return total, ok, err
}
