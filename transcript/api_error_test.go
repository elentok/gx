package transcript

import (
	"path/filepath"
	"testing"
	"time"
)

// Recorded from claude transcripts, trimmed to the fields gx reads.
const (
	replyLine     = `{"type":"assistant","timestamp":"2026-10-11T07:00:00.000Z","message":{"role":"assistant","content":[{"type":"text","text":"Done."}]}}`
	userLine      = `{"type":"user","timestamp":"2026-10-11T07:01:00.000Z","message":{"role":"user","content":"go on"}}`
	sessionLimit  = `{"type":"assistant","timestamp":"2026-10-11T07:02:00.000Z","isApiErrorMessage":true,"error":"rate_limit","apiErrorStatus":429,"message":{"role":"assistant","content":[{"type":"text","text":"You've hit your session limit · resets 11pm (Asia/Jerusalem)"}]}}`
	bare429       = `{"type":"assistant","timestamp":"2026-10-11T07:02:00.000Z","isApiErrorMessage":true,"error":"unknown","apiErrorStatus":429,"message":{"content":"API Error: 429"}}`
	serverError   = `{"type":"assistant","timestamp":"2026-10-11T07:02:00.000Z","isApiErrorMessage":true,"error":"server_error","apiErrorStatus":null,"message":{"content":[{"type":"text","text":"API Error: Your computer went to sleep mid-response."}]}}`
	retryInFlight = `{"type":"system","subtype":"api_error","level":"error","timestamp":"2026-10-11T07:03:00.000Z","error":{"status":529},"retryInMs":531,"retryAttempt":1}`

	refreshRefused = `{"type":"assistant","uuid":"e7","timestamp":"2026-10-11T07:02:00.000Z","isApiErrorMessage":true,"error":"invalid_request","apiError":"oauth_refresh_store_refused"}`
	sidechainError = `{"type":"assistant","isSidechain":true,"timestamp":"2026-10-11T07:02:00.000Z","isApiErrorMessage":true,"error":"authentication_failed"}`
	sidechainReply = `{"type":"assistant","isSidechain":true,"timestamp":"2026-10-11T07:03:00.000Z","message":{"content":"looked"}}`
)

func TestLastAPIError(t *testing.T) {
	at := time.Date(2026, 10, 11, 7, 2, 0, 0, time.UTC)
	cases := []struct {
		name        string
		lines       []string
		want        APIError
		wantOK      bool
		rateLimited bool
	}{
		{"rate_limit with a 429", []string{replyLine, userLine, sessionLimit}, APIError{Error: "rate_limit", Status: 429, Message: "You've hit your session limit · resets 11pm (Asia/Jerusalem)", Timestamp: at}, true, true},
		{"a bare 429", []string{bare429}, APIError{Error: "unknown", Status: 429, Message: "API Error: 429", Timestamp: at}, true, true},
		{"other API error", []string{serverError}, APIError{Error: "server_error", Message: "API Error: Your computer went to sleep mid-response.", Timestamp: at}, true, false},
		{"a retry after the error is not a reply", []string{sessionLimit, userLine, retryInFlight}, APIError{Error: "rate_limit", Status: 429, Message: "You've hit your session limit · resets 11pm (Asia/Jerusalem)", Timestamp: at}, true, true},
		{"a later successful turn", []string{sessionLimit, userLine, replyLine}, APIError{}, false, false},
		{"no assistant line", []string{userLine}, APIError{}, false, false},
		{"the line's uuid and code", []string{refreshRefused}, APIError{Error: "invalid_request", Code: "oauth_refresh_store_refused", UUID: "e7", Timestamp: at}, true, false},
		{"a subagent's error does not count", []string{replyLine, sidechainError}, APIError{}, false, false},
		{"a subagent's reply does not end the error", []string{serverError, sidechainReply}, APIError{Error: "server_error", Message: "API Error: Your computer went to sleep mid-response.", Timestamp: at}, true, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok, err := LastAPIError(writeTranscript(t, c.lines...))
			if err != nil {
				t.Fatal(err)
			}
			if ok != c.wantOK || got != c.want {
				t.Fatalf("LastAPIError = %+v, %v; want %+v, %v", got, ok, c.want, c.wantOK)
			}
			if got.RateLimited() != c.rateLimited {
				t.Fatalf("RateLimited = %v, want %v", got.RateLimited(), c.rateLimited)
			}
		})
	}
}

func TestLastLimit(t *testing.T) {
	const (
		reached = `{"type":"system","subtype":"informational","level":"notice","isMeta":false,"timestamp":"2026-10-11T07:01:30.000Z","content":"Usage limit reached · set to continue automatically at 3am"}`
		reset   = `{"type":"system","subtype":"informational","timestamp":"2026-10-11T07:01:40.000Z","content":"Usage limit reset · Continuing automatically"}`
		other   = `{"type":"system","subtype":"turn_duration","timestamp":"2026-10-11T07:01:31.000Z"}`

		meta       = `{"type":"user","isMeta":true,"timestamp":"2026-10-11T07:02:01.000Z","message":{"content":"[Earlier usage-limit notes no longer apply.]"}}`
		sidechain  = `{"type":"user","isSidechain":true,"timestamp":"2026-10-11T07:02:01.000Z","message":{"content":"look around"}}`
		toolResult = `{"type":"user","timestamp":"2026-10-11T07:02:01.000Z","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"ok"}]}}`
		image      = `{"type":"user","timestamp":"2026-10-11T07:02:01.000Z","message":{"content":[{"type":"text","text":"see"},{"type":"image"}]}}`
	)
	line := APIError{Error: "rate_limit", Message: "Usage limit reached · set to continue automatically at 3am", Timestamp: time.Date(2026, 10, 11, 7, 1, 30, 0, time.UTC)}
	api := APIError{Error: "rate_limit", Status: 429, Message: "You've hit your session limit · resets 11pm (Asia/Jerusalem)", Timestamp: time.Date(2026, 10, 11, 7, 2, 0, 0, time.UTC)}
	cases := []struct {
		name  string
		lines []string
		want  APIError
	}{
		{"the informational line", []string{userLine, reached, other}, line},
		{"then a normal prompt", []string{sessionLimit, userLine}, APIError{}},
		{"then a prompt with an image", []string{sessionLimit, image}, APIError{}},
		{"a meta line is not a prompt", []string{sessionLimit, meta}, api},
		{"a sidechain line is not a prompt", []string{sessionLimit, sidechain}, api},
		{"a tool result is not a prompt", []string{sessionLimit, toolResult}, api},
		{"prompt, meta, informational, 429", []string{userLine, meta, reached, sessionLimit}, api},
		{"then the reset line", []string{reached, reset}, APIError{}},
		{"then a normal reply", []string{reached, userLine, replyLine}, APIError{}},
		{"an older reply before it", []string{replyLine, reached}, line},
		{"a 429 after it", []string{reached, userLine, sessionLimit}, api},
		{"a 429 then the reset line", []string{sessionLimit, reset}, APIError{}},
		{"another API error is not a reply", []string{reached, serverError}, line},
		{"no signal", []string{userLine, serverError}, APIError{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok, err := LastLimit(writeTranscript(t, c.lines...))
			if err != nil {
				t.Fatal(err)
			}
			if ok != (c.want != APIError{}) || got != c.want {
				t.Fatalf("LastLimit = %+v, %v; want %+v", got, ok, c.want)
			}
		})
	}
}

func TestLastAPIError_MissingFile(t *testing.T) {
	if _, ok, err := LastAPIError(filepath.Join(t.TempDir(), "none.jsonl")); ok || err != nil {
		t.Fatalf("missing file: ok=%v err=%v", ok, err)
	}
}
