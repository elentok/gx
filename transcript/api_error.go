package transcript

import (
	"encoding/json"
	"slices"
	"strings"
	"time"
)

// APIError is an assistant line claude writes in place of a reply when the
// API call failed for good; retries in flight are system lines, not these.
type APIError struct {
	// Error is claude's error kind, e.g. "rate_limit" or "server_error".
	Error string
	// Status is the HTTP status, 0 when claude recorded none.
	Status    int
	Message   string
	Timestamp time.Time
}

// ModelNotFound is the error kind of a reply from a model that does not exist
// or is not available to the account. Neither Claude nor Codex exits on it.
const ModelNotFound = "model_not_found"

// RateLimited reports whether e is a rate or usage limit.
func (e APIError) RateLimited() bool {
	return e.Error == "rate_limit" || e.Status == 429
}

type apiErrorLine struct {
	Type       string `json:"type"`
	Timestamp  string `json:"timestamp"`
	IsAPIError bool   `json:"isApiErrorMessage"`
	Error      string `json:"error"`
	Status     int    `json:"apiErrorStatus"`
	Message    struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
	// Subtype and Content are a system line's own.
	Subtype string          `json:"subtype"`
	Content json.RawMessage `json:"content"`
}

// LastAPIError returns the transcript's last assistant line when it is an API
// error; ok is false when that line is a reply, so a later successful turn
// ends the error.
func LastAPIError(path string) (e APIError, ok bool, err error) {
	err = tailScan(path, func(lines []string) bool {
		for _, raw := range slices.Backward(lines) {
			var line apiErrorLine
			if json.Unmarshal([]byte(raw), &line) != nil || line.Type != "assistant" {
				continue
			}
			if line.IsAPIError {
				ts, _ := time.Parse(time.RFC3339Nano, line.Timestamp)
				e, ok = APIError{Error: line.Error, Status: line.Status, Message: contentText(line.Message.Content), Timestamp: ts}, true
			}
			return true
		}
		return false
	})
	if err != nil {
		return APIError{}, false, err
	}
	return e, ok, nil
}

type limitLine struct {
	apiErrorLine
	IsMeta      bool `json:"isMeta"`
	IsSidechain bool `json:"isSidechain"`
}

// isPrompt reports a prompt that starts a turn. Its content may be a string or,
// with an image, a block list, so only a tool result block rules it out.
func (l limitLine) isPrompt() bool {
	return l.Type == "user" && !l.IsMeta && !l.IsSidechain &&
		!slices.ContainsFunc(decodeContentBlocks(l.Message.Content), func(b contentBlock) bool { return b.Type == "tool_result" })
}

// LastLimit returns the transcript's newest rate limit that nothing later
// ended. Besides a limit API error, that is claude's informational "Usage limit
// reached" line: a grace turn ends normally and writes nothing else. A later
// reset line, normal reply or normal prompt ends either one.
func LastLimit(path string) (e APIError, ok bool, err error) {
	err = tailScan(path, func(lines []string) bool {
		for _, raw := range slices.Backward(lines) {
			var line limitLine
			if json.Unmarshal([]byte(raw), &line) != nil {
				continue
			}
			var found APIError
			switch {
			case line.Type == "system" && line.Subtype == "informational":
				text := contentText(line.Content)
				if strings.HasPrefix(text, "Usage limit reset") {
					return true
				}
				if !strings.HasPrefix(text, "Usage limit reached") {
					continue
				}
				found = APIError{Error: "rate_limit", Message: text}
			case line.isPrompt(), line.Type == "assistant" && !line.IsAPIError:
				return true
			case line.Type == "assistant":
				found = APIError{Error: line.Error, Status: line.Status, Message: contentText(line.Message.Content)}
				if !found.RateLimited() {
					continue
				}
			default:
				continue
			}
			found.Timestamp, _ = time.Parse(time.RFC3339Nano, line.Timestamp)
			e, ok = found, true
			return true
		}
		return false
	})
	if err != nil {
		return APIError{}, false, err
	}
	return e, ok, nil
}

// FirstAssistantAfter returns the first assistant line stamped after at. found
// is false when there is none yet; isError says that line is an API error, and
// e then carries its code. Lines with no parsable time never count.
func FirstAssistantAfter(path string, at time.Time) (e APIError, isError, found bool, err error) {
	err = tailScan(path, func(lines []string) bool {
		found, isError, e = false, false, APIError{}
		for _, raw := range slices.Backward(lines) {
			var line apiErrorLine
			if json.Unmarshal([]byte(raw), &line) != nil || line.Type != "assistant" {
				continue
			}
			ts, perr := time.Parse(time.RFC3339Nano, line.Timestamp)
			if perr != nil {
				continue
			}
			if !ts.After(at) {
				return true
			}
			found, isError = true, line.IsAPIError
			e = APIError{Error: line.Error, Status: line.Status, Message: contentText(line.Message.Content), Timestamp: ts}
		}
		return false
	})
	if err != nil {
		return APIError{}, false, false, err
	}
	return e, isError, found, nil
}

// contentText is a message's text: content is a string or a list of blocks.
func contentText(content json.RawMessage) string {
	var s string
	if json.Unmarshal(content, &s) == nil {
		return s
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	_ = json.Unmarshal(content, &blocks)
	for _, b := range blocks {
		if b.Type == "text" {
			return b.Text
		}
	}
	return ""
}
