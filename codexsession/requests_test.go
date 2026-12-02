package codexsession

import (
	"slices"
	"testing"
)

func TestReadStatsIn_Requests(t *testing.T) {
	// A total without input_tokens, a repeated total and a dropped total add no
	// request. The model is the one of the newest turn_context.
	home := writeCodexHome(t, "rollout-2026-08-01T10-00-00-session-1.jsonl", `{"timestamp":"2026-08-01T10:00:00Z","type":"session_meta","payload":{"id":"session-1","cwd":"/repo/iter-01"}}
{"type":"turn_context","payload":{"model":"gpt-6.1-sol"}}
{"type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":100},"total_token_usage":{"input_tokens":100,"cached_input_tokens":40,"cache_write_input_tokens":10,"output_tokens":5,"total_tokens":105}}}}
{"type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"total_tokens":105}}}}
{"type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":0},"total_token_usage":{"input_tokens":100,"cached_input_tokens":40,"cache_write_input_tokens":10,"output_tokens":5,"total_tokens":105}}}}
{"type":"turn_context","payload":{"model":"gpt-6-astra"}}
{"type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":200},"total_token_usage":{"input_tokens":300,"cached_input_tokens":30,"cache_write_input_tokens":10,"output_tokens":25,"total_tokens":325}}}}
`)

	got, _, err := ReadStatsIn(home, "/repo/iter-01", "session-1")
	if err != nil {
		t.Fatal(err)
	}
	want := []Request{
		{Model: "gpt-6.1-sol", Prompt: 100, Input: 100, Cached: 40, Written: 10, Output: 5},
		// Cached dropped, so its difference is clamped at 0.
		{Model: "gpt-6-astra", Prompt: 200, Input: 200, Output: 20},
	}
	if !slices.Equal(got.Requests, want) {
		t.Errorf("Requests = %+v, want %+v", got.Requests, want)
	}
}
